import AppKit
import ServiceManagement
import CoreGraphics
import DuoCore
import UserNotifications
import WebRTC

/// Orquesta la app: señalización, sesión, captura, pairing y el ítem de la barra de menú.
final class HostController: NSObject, NSMenuDelegate {
    let server: URL
    private let store = Store()
    private let hostName = Host.current().localizedName ?? "Mac"
    private let factory: RTCPeerConnectionFactory
    private let source: RTCVideoSource
    private let capturer: RTCVideoCapturer
    private let track: RTCVideoTrack
    private let capture = ScreenCapture()
    private var signaling: SignalingClient!
    private var session: Session?
    private var pairingWindow: PairingWindow?
    private var pairingCode: PairingCode?
    private var capturing = false
    private let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)

    init(server: URL) {
        self.server = server
        RTCInitializeSSL()
        factory = RTCPeerConnectionFactory(encoderFactory: RTCDefaultVideoEncoderFactory(),
                                           decoderFactory: RTCDefaultVideoDecoderFactory())
        source = factory.videoSource(forScreenCast: true)
        capturer = RTCVideoCapturer(delegate: source)
        track = factory.videoTrack(with: source, trackId: "screen")
        super.init()
    }

    func start() {
        let menu = NSMenu()
        menu.delegate = self
        statusItem.menu = menu
        updateIcon()

        capture.onFrame = { [weak self] pb, ns in
            // Solo con una sesión autenticada sale video (seguridad.md). El flag se lee en la cola de captura.
            guard let self, self.capturing else { return }
            let frame = RTCVideoFrame(buffer: RTCCVPixelBuffer(pixelBuffer: pb), rotation: ._0, timeStampNs: ns)
            self.source.capturer(self.capturer, didCapture: frame)
        }

        signaling = SignalingClient(server: server, identity: store.identity)
        signaling.onConnected = { [weak self] _ in self?.updateIcon() }
        signaling.onMessage = { [weak self] msg in self?.handleSignal(msg) }
        signaling.connect()

        if Bundle.main.bundleIdentifier != nil {
            UNUserNotificationCenter.current().requestAuthorization(options: [.alert]) { _, _ in }
        }
        if !CGPreflightScreenCaptureAccess() { CGRequestScreenCaptureAccess() }
        configureLoginItemOnce()
        // Sin dispositivos emparejados, lo único útil es emparejar: se abre la ventana al arrancar.
        if ProcessInfo.processInfo.environment["DUO_DEV_PAIR"] == "1" || store.devices.isEmpty { pair() }
        duoLog("MacBook Duo listo · servidor \(server.absoluteString) · Mac \(store.identity.macId.prefix(8))…")
    }

    // MARK: señalización y sesión

    private func handleSignal(_ msg: SignalMessage) {
        switch msg {
        case .join(let m):
            duoLog("viewer \(m.viewerId.prefix(8))… pide conexión")
            startSession()
        case .bye(let m):
            session?.close("bye: \(m.reason)")
        case .presence(let p):
            if !p.viewer, let s = session, !s.isAuthenticated { s.close("el viewer se fue") }
        default:
            session?.handle(msg)
        }
    }

    private func startSession() {
        session?.close("reemplazada por una conexión nueva")
        let s = Session(factory: factory, track: track, store: store, hostName: hostName)
        s.sendSignal = { [weak self] m in self?.signaling.send(m) }
        s.pairingCode = { [weak self] in self?.pairingCode }
        s.onState = { [weak self, weak s] state in
            guard let self, let s, s === self.session else { return }
            self.sessionChanged(state)
        }
        session = s
        s.start()
    }

    private func sessionChanged(_ state: Session.State) {
        switch state {
        case .authenticated(let name):
            if pairingCode?.used == true { pairingWindow?.close() }
            startCapture()
            notify("\(name) se conectó a este Mac")
        case .closed:
            stopCapture()
        default:
            break
        }
        updateIcon()
    }

    private func startCapture() {
        Task { @MainActor in
            do {
                try await capture.start(fps: 60, scale: 1, showsCursor: false) // el cursor lo dibuja el teléfono
                capturing = true
            } catch {
                duoLog("no se pudo capturar: \(error.localizedDescription)")
                notify("Falta el permiso de Grabación de pantalla para MacBook Duo")
                session?.close("sin permiso de captura")
            }
        }
    }

    private func stopCapture() {
        capturing = false
        Task { await capture.stop() }
    }

    private func notify(_ text: String) {
        guard Bundle.main.bundleIdentifier != nil else { return }
        let c = UNMutableNotificationContent()
        c.title = "MacBook Duo"
        c.body = text
        UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: UUID().uuidString, content: c, trigger: nil))
    }

    // MARK: barra de menú

    private func updateIcon() {
        let connected = session?.isAuthenticated == true
        let name = connected ? "iphone.gen3.radiowaves.left.and.right" : "iphone.gen3"
        let img = NSImage(systemSymbolName: name, accessibilityDescription: "MacBook Duo")
        img?.isTemplate = !connected
        statusItem.button?.image = connected ? img?.withSymbolConfiguration(.init(paletteColors: [.systemGreen])) : img
        statusItem.button?.appearsDisabled = !(signaling?.connected ?? false) && !connected
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        let status: String
        if case .authenticated(let n)? = session?.state { status = "Conectado: \(n)" }
        else if session?.state == .authenticating || session?.state == .negotiating { status = "Conectando…" }
        else { status = signaling.connected ? "Esperando al Duo" : "Sin conexión con el servidor" }
        menu.addItem(disabled(status))

        if session?.isAuthenticated == true {
            menu.addItem(item("Desconectar", #selector(disconnect)))
        }
        menu.addItem(.separator())
        menu.addItem(item("Emparejar dispositivo…", #selector(pair)))

        let devices = NSMenuItem(title: "Dispositivos", action: nil, keyEquivalent: "")
        let sub = NSMenu()
        if store.devices.isEmpty { sub.addItem(disabled("Ninguno emparejado")) }
        for d in store.devices {
            let it = NSMenuItem(title: d.name, action: nil, keyEquivalent: "")
            let m = NSMenu()
            let seen = d.lastSeen.map { RelativeDateTimeFormatter().localizedString(for: $0, relativeTo: Date()) } ?? "nunca"
            m.addItem(disabled("Última conexión: \(seen)"))
            let revoke = item("Revocar", #selector(revoke(_:)))
            revoke.representedObject = d.deviceId
            m.addItem(revoke)
            it.submenu = m
            sub.addItem(it)
        }
        sub.addItem(.separator())
        sub.addItem(item("Regenerar identidad del Mac…", #selector(regenerate)))
        devices.submenu = sub
        menu.addItem(devices)

        let perms = NSMenuItem(title: "Permisos", action: nil, keyEquivalent: "")
        let pm = NSMenu()
        let screen = CGPreflightScreenCaptureAccess()
        let ax = AXIsProcessTrusted()
        pm.addItem(item("Grabación de pantalla: \(screen ? "concedido ✓" : "falta — abrir Ajustes")", #selector(openScreenSettings)))
        pm.addItem(item("Accesibilidad: \(ax ? "concedido ✓" : "falta — abrir Ajustes") (necesario desde E2)", #selector(openAXSettings)))
        perms.submenu = pm
        menu.addItem(perms)

        let login = item("Abrir al iniciar sesión", #selector(toggleLoginItem))
        login.state = SMAppService.mainApp.status == .enabled ? .on : .off
        menu.addItem(login)
        menu.addItem(item("Abrir la app web", #selector(openWeb)))
        menu.addItem(.separator())
        menu.addItem(item("Salir de MacBook Duo", #selector(quit)))
    }

    private func item(_ title: String, _ action: Selector) -> NSMenuItem {
        let i = NSMenuItem(title: title, action: action, keyEquivalent: "")
        i.target = self
        return i
    }

    private func disabled(_ title: String) -> NSMenuItem {
        let i = NSMenuItem(title: title, action: nil, keyEquivalent: "")
        i.isEnabled = false
        return i
    }

    // MARK: Inicio de sesión
    // Como Chrome Remote Desktop: el Mac debe estar disponible tras reiniciar. Se activa sola la primera vez;
    // si el usuario la desactiva desde el menú, se respeta (no se vuelve a activar).

    private func configureLoginItemOnce() {
        let key = "loginItemConfigured"
        guard Bundle.main.bundleIdentifier != nil, !UserDefaults.standard.bool(forKey: key) else { return }
        setLoginItem(true)
        UserDefaults.standard.set(true, forKey: key)
    }

    @objc private func toggleLoginItem() {
        setLoginItem(SMAppService.mainApp.status != .enabled)
    }

    private func setLoginItem(_ on: Bool) {
        do {
            if on { try SMAppService.mainApp.register() } else { try SMAppService.mainApp.unregister() }
            duoLog("abrir al iniciar sesión: \(on ? "activado" : "desactivado")")
        } catch {
            duoLog("no se pudo cambiar el inicio de sesión: \(error.localizedDescription)")
        }
    }

    @objc private func disconnect() { session?.close("desconectado desde el Mac") }

    /// La app se abrió de nuevo estando ya en marcha: sin dispositivos, emparejar; si no, desplegar el menú.
    func reopened() {
        if store.devices.isEmpty { pair(); return }
        NSApp.activate(ignoringOtherApps: true)
        statusItem.button?.performClick(nil)
    }

    @objc private func pair() {
        pairingWindow?.close()
        let code = PairingCode()
        pairingCode = code
        let link = PairingWindow.link(server: server, identity: store.identity, code: code, hostName: hostName)
        // Solo en pruebas automáticas (DUO_STORE_DIR): el enlace lleva roomSecret y nunca va al log en uso normal.
        if ProcessInfo.processInfo.environment["DUO_STORE_DIR"] != nil { duoLog("enlace de pairing (dev): \(link.absoluteString)") }
        let w = PairingWindow(link: link, code: code)
        w.onClose = { [weak self, weak w] in
            guard let self, self.pairingWindow === w else { return }
            self.pairingCode = nil // cerrar la ventana invalida el código
            self.pairingWindow = nil
        }
        pairingWindow = w
        w.show()
    }

    @objc private func revoke(_ sender: NSMenuItem) {
        guard let id = sender.representedObject as? String else { return }
        store.revoke(id)
        session?.close("dispositivo revocado")
    }

    @objc private func regenerate() {
        let a = NSAlert()
        a.messageText = "¿Regenerar la identidad de este Mac?"
        a.informativeText = "Se olvidan todos los dispositivos emparejados y hay que volver a escanear el QR en cada uno."
        a.addButton(withTitle: "Regenerar")
        a.addButton(withTitle: "Cancelar")
        NSApp.activate(ignoringOtherApps: true)
        guard a.runModal() == .alertFirstButtonReturn else { return }
        session?.close("identidad regenerada")
        signaling.stop()
        store.regenerate()
        signaling = SignalingClient(server: server, identity: store.identity)
        signaling.onConnected = { [weak self] _ in self?.updateIcon() }
        signaling.onMessage = { [weak self] msg in self?.handleSignal(msg) }
        signaling.connect()
    }

    @objc private func openScreenSettings() {
        CGRequestScreenCaptureAccess()
        NSWorkspace.shared.open(URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture")!)
    }

    @objc private func openAXSettings() {
        NSWorkspace.shared.open(URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility")!)
    }

    @objc private func openWeb() { NSWorkspace.shared.open(server) }
    @objc private func quit() { NSApp.terminate(nil) }
}
