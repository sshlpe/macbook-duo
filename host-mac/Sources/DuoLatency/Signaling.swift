import Foundation
import DuoCore

/// Cliente de la señalización del Worker: un WebSocket por sala que reenvía JSON al otro par.
final class Signaling: NSObject, URLSessionWebSocketDelegate {
    var onMessage: (([String: Any]) -> Void)?
    var onOpen: (() -> Void)?

    private let url: URL
    private var session: URLSession!
    private var task: URLSessionWebSocketTask?

    init(server: URL, code: String) {
        var comps = URLComponents(url: server, resolvingAgainstBaseURL: false)!
        comps.scheme = server.scheme == "http" ? "ws" : "wss"
        comps.path = "/ws"
        comps.queryItems = [URLQueryItem(name: "room", value: code), URLQueryItem(name: "role", value: "mac")]
        url = comps.url!
        super.init()
        session = URLSession(configuration: .default, delegate: self, delegateQueue: .main)
    }

    func connect() {
        task = session.webSocketTask(with: url)
        task?.resume()
        receive()
    }

    func send(_ msg: [String: Any]) {
        guard let data = try? JSONSerialization.data(withJSONObject: msg),
              let text = String(data: data, encoding: .utf8) else { return }
        task?.send(.string(text)) { err in if let err { log("señalización: error al enviar: \(err.localizedDescription)") } }
    }

    private func receive() {
        task?.receive { [weak self] result in
            guard let self else { return }
            switch result {
            case .success(.string(let text)):
                if let data = text.data(using: .utf8),
                   let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                    DispatchQueue.main.async { self.onMessage?(obj) }
                }
                self.receive()
            case .success:
                self.receive()
            case .failure:
                break // el delegate de cierre se encarga de reconectar
            }
        }
    }

    func urlSession(_ session: URLSession, webSocketTask: URLSessionWebSocketTask, didOpenWithProtocol protocol: String?) {
        log("señalización conectada")
        onOpen?()
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        log("señalización cerrada\(error.map { ": \($0.localizedDescription)" } ?? ""); reintento en 1.5 s")
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { [weak self] in self?.connect() }
    }
}
