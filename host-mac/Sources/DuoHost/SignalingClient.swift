import AppKit
import DuoCore
import Foundation

/// WebSocket firmado hacia el Room del Mac (protocolo.md §1). Reconecta solo, con espera creciente.
final class SignalingClient: NSObject, URLSessionWebSocketDelegate {
    var onMessage: ((SignalMessage) -> Void)?
    var onConnected: ((Bool) -> Void)?

    private let server: URL
    private let identity: HostIdentity
    private var session: URLSession!
    private var task: URLSessionWebSocketTask?
    private var pingTimer: Timer?
    private var retry: DispatchWorkItem?
    private var wakeObserver: NSObjectProtocol?
    private var backoff: TimeInterval = 1
    private var stopped = false
    private(set) var connected = false

    init(server: URL, identity: HostIdentity) {
        self.server = server
        self.identity = identity
        super.init()
        session = URLSession(configuration: .default, delegate: self, delegateQueue: .main)
        // Al despertar, la conexión suele estar muerta sin saberlo, o esperando un reintento largo.
        wakeObserver = NSWorkspace.shared.notificationCenter.addObserver(forName: NSWorkspace.didWakeNotification, object: nil, queue: .main) { [weak self] _ in
            guard let self, !self.stopped else { return }
            if self.connected { self.ping(timeout: 5) } else if self.retry != nil { self.backoff = 1; self.connect() }
        }
    }

    deinit { if let wakeObserver { NSWorkspace.shared.notificationCenter.removeObserver(wakeObserver) } }

    func connect() {
        stopped = false
        retry?.cancel()
        retry = nil
        let ts = Int(Date().timeIntervalSince1970)
        let key = identity.signalKey
        var comps = URLComponents(url: server, resolvingAgainstBaseURL: false)!
        comps.scheme = server.scheme == "http" ? "ws" : "wss"
        comps.path = "/signal"
        comps.queryItems = [
            URLQueryItem(name: "role", value: "host"),
            URLQueryItem(name: "mac", value: identity.macId),
            URLQueryItem(name: "ts", value: String(ts)),
            URLQueryItem(name: "sig", value: DuoCrypto.signalSignature(signalKey: key, macId: identity.macId, role: "host", ts: ts)),
        ]
        var req = URLRequest(url: comps.url!)
        // TOFU: el DO aprende signalKey en el primer registro y después solo lo compara.
        req.setValue(key.base64URL, forHTTPHeaderField: "X-Duo-Signal-Key")
        // Solo cuenta la primera vez que este Mac se registra en el Worker (si el Worker pide invitación).
        let invite = ServerSetting.invite
        if !invite.isEmpty { req.setValue(invite, forHTTPHeaderField: "X-Duo-Invite") }
        task = session.webSocketTask(with: req)
        task?.resume()
        receive()
    }

    func stop() {
        stopped = true
        retry?.cancel()
        retry = nil
        pingTimer?.invalidate()
        task?.cancel(with: .goingAway, reason: nil)
    }

    func send(_ msg: SignalMessage) {
        guard let data = try? JSONEncoder().encode(msg), let text = String(data: data, encoding: .utf8) else { return }
        task?.send(.string(text)) { err in if let err { duoLog("señalización: error al enviar: \(err.localizedDescription)") } }
    }

    private func receive() {
        task?.receive { [weak self] result in
            guard let self else { return }
            if case .success(.string(let text)) = result {
                if let msg = try? JSONDecoder().decode(SignalMessage.self, from: Data(text.utf8)) {
                    DispatchQueue.main.async { self.onMessage?(msg) }
                }
            }
            if case .success = result { self.receive() }
        }
    }

    private func setConnected(_ v: Bool) {
        guard connected != v else { return }
        connected = v
        onConnected?(v)
    }

    func urlSession(_ session: URLSession, webSocketTask: URLSessionWebSocketTask, didOpenWithProtocol protocol: String?) {
        duoLog("señalización conectada")
        backoff = 1
        setConnected(true)
        pingTimer?.invalidate()
        pingTimer = Timer.scheduledTimer(withTimeInterval: 20, repeats: true) { [weak self] _ in
            self?.ping(timeout: 10)
        }
    }

    /// Si el ping no vuelve, la conexión está muerta aunque TCP no lo sepa todavía: se corta y
    /// didCompleteWithError reconecta. Sin esto el Mac se creía conectado y el teléfono no lo encontraba.
    private func ping(timeout: TimeInterval) {
        guard let t = task else { return }
        var answered = false // solo se toca en main
        t.sendPing { err in DispatchQueue.main.async { if err == nil { answered = true } } }
        DispatchQueue.main.asyncAfter(deadline: .now() + timeout) { [weak self] in
            guard let self, !answered, !self.stopped, self.task === t, self.connected else { return }
            duoLog("señalización: sin respuesta al ping")
            t.cancel()
        }
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        guard task === self.task else { return } // una conexión ya reemplazada
        pingTimer?.invalidate()
        setConnected(false)
        guard !stopped else { return }
        let status = (task.response as? HTTPURLResponse)?.statusCode
        let hint = status == 403 ? ": el servidor pide un código de invitación válido (menú → Cambiar servidor…)" : ""
        duoLog("señalización cerrada\(status.map { " (HTTP \($0))" } ?? "")\(hint); reintento en \(Int(backoff)) s")
        let work = DispatchWorkItem { [weak self] in self?.connect() }
        retry = work
        DispatchQueue.main.asyncAfter(deadline: .now() + backoff, execute: work)
        backoff = min(backoff * 2, 30)
    }
}
