import AppKit
import IOKit.pwr_mgt
import ServiceManagement
import CoreGraphics
import ScreenCaptureKit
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
    /// Sonido del Mac: el ADM de WebRTC recibe el audio del sistema en vez del micrófono.
    private let audioDevice = SystemAudioDevice()
    private let audioTrack: RTCAudioTrack
    /// Mientras hay sesión el Mac no se duerme ni apaga la pantalla (si no, el video se corta).
    private var sleepAssertion: IOPMAssertionID = 0
    private let capture = ScreenCapture()
    private var signaling: SignalingClient!
    private var session: Session?
    private var pairingWindow: PairingWindow?
    private var pairingCode: PairingCode?
    private var capturing = false
    /// Zoom nítido: escala de captura normal (a los píxeles del teléfono) y si el teléfono pidió la completa.
    private var normalScale = 1.0
    private var detailFull = false
    private let dockSize = DockSize()
    /// Spike WebCodecs: con esto puesto, los cuadros van al canal `video` y no a la pista de WebRTC.
    /// Se lee en la cola de captura; el candado evita leerlo a medio cambiar.
    private let directLock = NSLock()
    private var _direct: DirectVideo?
    private var direct: DirectVideo? {
        get { directLock.lock(); defer { directLock.unlock() }; return _direct }
        set { directLock.lock(); _direct = newValue; directLock.unlock() }
    }
    // Pantalla transmitida (E4): pedidos serializados, gana el último.
    private let virtualDisplay = VirtualDisplay()
    private enum DisplayTarget { case real, request(DisplayRequest) }
    private var pendingDisplay: DisplayTarget?
    private var displayBusy = false
    private var displayApplied = false
    private var displaySummary = ""
    /// Monitores reales y el último pedido del viewer (para reaplicarlo si se desconecta el monitor transmitido).
    private let displays = Displays()
    private var lastRequest: DisplayRequest?
    private var sentDisplays: [MacDisplay]?
    /// Ventanas de un monitor secundario llevadas a la virtual que lo reemplaza (ver WindowMover).
    private let windowMover = WindowMover()
    /// El monitor secundario cuyas ventanas están ahora en la virtual (nil si la virtual reemplaza a la principal).
    private var carrying: CGDirectDisplayID?
    private let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    private let updater = Updater()
    private var lockWork: DispatchWorkItem?
    private var hadSession = false

    init(server: URL) {
        self.server = server
        RTCInitializeSSL()
        // Cada paquete de video lleva la extensión playout-delay con un máximo: le pide al receptor (Safari) que
        // no retenga cuadros en su jitter buffer más que eso. Sin esto, tras un cambio de escritorio el buffer
        // sube a 150–230 ms y tarda segundos en bajar. Ajustable: defaults write io.github.sshlpe.tinybook playoutMaxMs -int N.
        let maxMs = UserDefaults.standard.object(forKey: "playoutMaxMs") as? Int ?? 40
        RTCInitFieldTrialDictionary(["WebRTC-ForceSendPlayoutDelay": "min_ms:0,max_ms:\(maxMs)",
                                     "WebRTC-Audio-Red-For-Opus": "Enabled"])
        duoLog("playout-delay: 0–\(maxMs) ms")
        factory = RTCPeerConnectionFactory(encoderFactory: LowLatencyEncoderFactory(),
                                           decoderFactory: RTCDefaultVideoDecoderFactory(), audioDevice: audioDevice)
        // Sin el procesamiento de voz (eco, ruido, ganancia): es audio del sistema, no un micrófono.
        let off = ["googEchoCancellation": "false", "googAutoGainControl": "false", "googNoiseSuppression": "false",
                   "googHighpassFilter": "false"]
        audioTrack = factory.audioTrack(with: factory.audioSource(with: RTCMediaConstraints(mandatoryConstraints: off, optionalConstraints: nil)),
                                        trackId: "audio")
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
            if let d = self.direct { d.push(pb, ns: ns); return }
            let frame = RTCVideoFrame(buffer: RTCCVPixelBuffer(pixelBuffer: pb), rotation: ._0, timeStampNs: ns)
            self.source.capturer(self.capturer, didCapture: frame)
        }
        capture.onAudio = { [weak self] sb in
            guard let self, self.capturing else { return }
            self.audioDevice.push(sb)
        }

        displays.onChange = { [weak self] in self?.displaysChanged() }

        signaling = SignalingClient(server: server, identity: store.identity)
        signaling.onConnected = { [weak self] _ in self?.updateIcon() }
        signaling.onMessage = { [weak self] msg in self?.handleSignal(msg) }
        signaling.connect()

        if Bundle.main.bundleIdentifier != nil {
            UNUserNotificationCenter.current().requestAuthorization(options: [.alert]) { _, _ in }
        }
        if !CGPreflightScreenCaptureAccess() { CGRequestScreenCaptureAccess() }
        configureLoginItemOnce()
        updater.activeSession = { [weak self] in
            if case .authenticated(let n)? = self?.session?.state { return n } else { return nil }
        }
        updater.start()
        // Sin dispositivos emparejados, lo único útil es emparejar: se abre la ventana al arrancar.
        if ProcessInfo.processInfo.environment["DUO_DEV_PAIR"] == "1" || store.devices.isEmpty { pair() }
        duoLog("Tinybook listo · servidor \(server.absoluteString) · Mac \(store.identity.macId.prefix(8))…")
    }

    // MARK: señalización y sesión

    private var iceServers: [IceServer] = []

    private func handleSignal(_ msg: SignalMessage) {
        switch msg {
        case .join(let m):
            duoLog("viewer \(m.viewerId.prefix(8))… pide conexión")
            startSession()
        case .bye(let m):
            session?.close("bye: \(m.reason)")
        case .presence(let p):
            if !p.viewer, let s = session, !s.isAuthenticated { s.close("el viewer se fue") }
        case .turn(let m):
            // Llega justo antes del join: la próxima sesión los usa. Sin turn (servidor sin TURN), solo STUN.
            iceServers = m.iceServers
            duoLog(m.relay ? "relevo TURN disponible" : "sin relevo TURN (\(m.reason ?? "?")): solo conexión directa")
        default:
            session?.handle(msg)
        }
    }

    private func startSession() {
        session?.close("reemplazada por una conexión nueva")
        let s = Session(factory: factory, track: track, audioTrack: audioTrack, store: store, hostName: hostName, iceServers: iceServers)
        s.onAudio = { [weak self] on in self?.audioDevice.enabled = on; duoLog("audio del Mac: \(on ? "activado" : "desactivado")") }
        s.sendSignal = { [weak self] m in self?.signaling.send(m) }
        s.capturedFrames = { [weak self] in self?.capture.framesDelivered ?? 0 }
        s.onCaptureDetail = { [weak self, weak s] full in
            guard let self, let s, s === self.session else { return }
            Task { @MainActor in await self.setDetail(full) }
        }
        s.onDirectVideo = { [weak self, weak s] d in
            guard let self, let s, s === self.session else { return }
            self.direct = d
        }
        s.pairingCode = { [weak self] in self?.pairingCode }
        s.hostInfo = { [weak self] in
            guard let self else { return nil }
            return HostInfo(platform: .mac, version: self.updater.current, rev: Proto.protocolRevision, canUpdate: self.updater.canSelfUpdate)
        }
        s.onHostUpdate = { [weak self, weak s] action, device in
            guard let self, let s, s === self.session else { return }
            if action == .install { self.notify("Actualizando Tinybook a pedido de \(device)…") }
            self.updater.remote(action, from: device) { [weak s] st in s?.sendUpdateState(st) }
        }
        s.onThumbsRequest = { [weak self, weak s] in
            guard let self, let s, s === self.session else { return }
            Task { @MainActor in s.sendThumbs(await self.thumbnails()) }
        }
        s.onDisplayRequest = { [weak self, weak s] r in
            guard let self, let s, s === self.session else { return }
            self.lastRequest = r
            self.requestDisplay(.request(r))
        }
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
            if pairingCode?.used == true { pairingWindow?.finish(device: name) }
            lockWork?.cancel()
            lockWork = nil
            hadSession = true
            startCapture()
            notify("\(name) se conectó a este Mac")
        case .closed:
            direct = nil
            detailFull = false
            dockSize.sessionEnded()
            stopCapture()
            lockAfterSession()
        default:
            break
        }
        updateIcon()
    }

    // MARK: Bloquear al terminar (opcional)

    private static let lockKey = "lockAfterSession"
    private static let lockDelay: TimeInterval = 60

    /// El minuto de espera evita que un corte de red, o cambiar de app en el teléfono, bloquee el Mac.
    private func lockAfterSession() {
        guard hadSession else { return } // una conexión que no llegó a entrar no bloquea nada
        hadSession = false
        guard UserDefaults.standard.bool(forKey: Self.lockKey) else { return }
        let w = DispatchWorkItem { [weak self] in
            guard let self, self.session?.isAuthenticated != true, UserDefaults.standard.bool(forKey: Self.lockKey) else { return }
            MacLock.lock()
        }
        lockWork?.cancel()
        lockWork = w
        DispatchQueue.main.asyncAfter(deadline: .now() + Self.lockDelay, execute: w)
    }

    @objc private func toggleLockAfter() {
        UserDefaults.standard.set(!UserDefaults.standard.bool(forKey: Self.lockKey), forKey: Self.lockKey)
    }

    /// Al autenticar, el viewer manda enseguida su `display.request`. Se le da un momento para no capturar
    /// primero la pantalla real a 2940×1912 y cambiar a la virtual un segundo después.
    private func startCapture() {
        keepAwake(true)
        displayApplied = false
        lastRequest = nil
        sentDisplays = nil
        sendDisplays()
        DispatchQueue.main.asyncAfter(deadline: .now() + 1) { [weak self] in
            guard let self, self.session?.isAuthenticated == true, !self.displayApplied, !self.displayBusy else { return }
            self.requestDisplay(.real)
        }
    }

    /// Pantalla encendida y Mac despierto mientras hay sesión (como caffeinate -d). Sin esto, el reposo por
    /// inactividad corta el video y el teléfono ya no puede volver a conectar hasta despertar el Mac a mano.
    private func keepAwake(_ on: Bool) {
        if on, sleepAssertion == 0 {
            let r = IOPMAssertionCreateWithName(kIOPMAssertionTypePreventUserIdleDisplaySleep as CFString,
                                                IOPMAssertionLevel(kIOPMAssertionLevelOn),
                                                "Tinybook: sesión activa desde el teléfono" as CFString, &sleepAssertion)
            duoLog(r == kIOReturnSuccess ? "reposo: bloqueado mientras dure la sesión" : "reposo: no se pudo bloquear (\(r))")
        } else if !on, sleepAssertion != 0 {
            IOPMAssertionRelease(sleepAssertion)
            sleepAssertion = 0
            duoLog("reposo: liberado")
        }
    }

    private func stopCapture() {
        keepAwake(false)
        audioDevice.enabled = false
        capturing = false
        pendingDisplay = nil
        displayApplied = false
        displaySummary = ""
        Task { @MainActor in
            await capture.stop()
            // Solo si en el intertanto no empezó otra sesión que ya la esté usando.
            if session?.isAuthenticated != true { await returnWindows(); virtualDisplay.destroy() }
        }
    }

    /// Manda la lista de monitores al teléfono si cambió desde la última vez.
    private func sendDisplays() {
        guard let s = session, s.isAuthenticated else { return }
        let list = displays.list()
        guard list != sentDisplays else { return }
        sentDisplays = list
        s.sendDisplays(list)
        duoLog("monitores: \(list.map { "\($0.name) \(Int($0.pt.w))×\(Int($0.pt.h))" }.joined(separator: ", "))")
    }

    /// Se conectó o desconectó un monitor. Si era el que se transmitía, se vuelve a aplicar el último pedido
    /// (sin ese monitor, cae en la principal).
    private func displaysChanged() {
        guard session?.isAuthenticated == true else { return }
        sendDisplays()
        if virtualDisplay.displayID == nil, displayApplied, let id = capture.displayID, !Displays.isOnline(id) {
            duoLog("el monitor transmitido se desconectó: se pasa a la principal")
            requestDisplay(lastRequest.map { .request($0) } ?? .real)
        } else if virtualDisplay.displayID != nil, displayApplied, virtualDisplay.mirrored.contains(where: { !Displays.isOnline($0) }) {
            // Sus ventanas ya están en la virtual: no hay a dónde devolverlas.
            duoLog("el monitor reemplazado se desconectó: la virtual pasa a la principal")
            carrying = nil
            windowMover.forget()
            requestDisplay(lastRequest.map { .request($0) } ?? .real)
        }
    }

    private func requestDisplay(_ t: DisplayTarget) {
        pendingDisplay = t
        guard !displayBusy else { return }
        displayBusy = true
        Task { @MainActor in
            while let next = pendingDisplay, session?.isAuthenticated == true {
                pendingDisplay = nil
                await applyDisplay(next)
            }
            displayBusy = false
        }
    }

    /// Deja la captura en la pantalla pedida. Virtual: tamaño en puntos = px del área / (2 × escala de UI),
    /// porque la virtual es HiDPI 2×. Si la virtual falla, se transmite la pantalla real (modo espejo).
    @MainActor
    private func applyDisplay(_ t: DisplayTarget) async {
        var wantVirtual: CGSize?
        if case .request(let r) = t, r.mode == .virtual {
            let k = 2 * min(max(r.uiScale, 0.5), 2)
            wantVirtual = CGSize(width: r.px.w / k, height: r.px.h / k)
        }
        // Virtual: el monitor que reemplaza (solo él la espeja), si sigue conectado; si no, la principal.
        var replace = displays.main
        if case .request(let r) = t, r.mode == .virtual, let id = r.replace.map({ CGDirectDisplayID($0) }), Displays.isOnline(id) {
            replace = id
        }
        // Espejo: el monitor pedido, si sigue conectado; si no, la principal.
        var wantMonitor: CGDirectDisplayID?
        if case .request(let r) = t, r.mode == .mirror, let id = r.target.map({ CGDirectDisplayID($0) }), Displays.isOnline(id) {
            wantMonitor = id
        }
        // Sin cambios (p. ej. el teléfono volvió a la misma postura): solo se reenvía el estado.
        let same = wantVirtual.map { VirtualDisplay.fit($0) == virtualDisplay.points && virtualDisplay.displayID != nil && virtualDisplay.mirrored == [replace] }
            ?? (virtualDisplay.displayID == nil && capture.displayID == (wantMonitor ?? displays.main))
        if same, displayApplied, let id = capture.displayID {
            session?.setDisplay(id, mode: wantVirtual == nil ? .mirror : .virtual, px: capture.size, replaces: wantVirtual == nil ? nil : replace)
            return
        }

        capturing = false
        await capture.stop()
        var target = CGMainDisplayID(), mode = DisplayStateMode.mirror
        if let pt = wantVirtual, await applyVirtual(pt, replacing: replace), let id = virtualDisplay.displayID {
            target = id; mode = .virtual
        } else {
            if wantVirtual != nil { duoLog("pantalla virtual no disponible: se transmite la pantalla real") }
            await releaseVirtualDisplay()
            target = wantMonitor ?? displays.main
        }
        guard session?.isAuthenticated == true else { return }
        do {
            // Se encoda a los píxeles que el video ocupa en el teléfono, no al Retina completo: el encode escala con
            // los píxeles y es lo que más pesa cuando cambia toda la pantalla (cambio de escritorio, scroll).
            var scale = 1.0
            var px: CGSize?
            if case .request(let r) = t, r.px.w > 0, r.px.h > 0 { px = CGSize(width: r.px.w, height: r.px.h) }
            else if let v = session?.viewportPx { px = v } // el video se ajusta dentro de la pantalla del teléfono
            if let px, let m = CGDisplayCopyDisplayMode(target) {
                scale = max(1, max(Double(m.pixelWidth) / px.width, Double(m.pixelHeight) / px.height) * 0.98)
            }
            normalScale = scale
            try await capture.start(displayID: target, fps: 60, scale: detailFull ? 1 : scale, showsCursor: false) // el cursor lo dibuja el teléfono
            guard session?.isAuthenticated == true else { // la sesión se cerró mientras arrancaba
                await capture.stop(); await releaseVirtualDisplay(); return
            }
            capturing = true
            displayApplied = true
            if mode == .virtual, case .request(let r) = t { dockSize.scaleApplied(r.uiScale) }
            let b = CGDisplayBounds(target)
            displaySummary = mode == .virtual ? "Pantalla virtual \(Int(b.width))×\(Int(b.height)) en lugar de \(displays.name(replace))" : displays.name(target)
            session?.setDisplay(target, mode: mode, px: capture.size, replaces: mode == .virtual ? replace : nil)
        } catch {
            duoLog("no se pudo capturar: \(error.localizedDescription)")
            await releaseVirtualDisplay()
            notify("Falta el permiso de Grabación de pantalla para Tinybook")
            session?.close("sin permiso de captura")
        }
    }

    @MainActor
    private func setDetail(_ full: Bool) async {
        detailFull = full
        guard capturing, !displayBusy else { return } // si está cambiando de pantalla, applyDisplay lo toma
        do { try await capture.setScale(full ? 1 : normalScale) }
        catch { duoLog("no se pudo cambiar el detalle de captura: \(error.localizedDescription)") }
    }

    /// Deja la virtual en `pt` puntos, espejada solo por `replace`. Si `replace` no es la principal, macOS no
    /// le pasa su escritorio a la virtual: sus ventanas se sacan antes del espejo y se llevan a la virtual
    /// después (WindowMover). Cambiar de monitor devuelve primero las ventanas del anterior.
    @MainActor
    private func applyVirtual(_ pt: CGSize, replacing replace: CGDirectDisplayID) async -> Bool {
        if let c = carrying, c != replace { await returnWindows() }
        let carry = replace != displays.main
        var wins: [WindowMover.Win] = [], src = CGRect.zero
        if carry {
            // La primera vez vienen del monitor; al recrear la virtual (rotar el teléfono), de la virtual actual.
            let again = carrying == replace && virtualDisplay.displayID != nil
            src = again ? CGDisplayBounds(virtualDisplay.displayID!) : CGDisplayBounds(replace)
            wins = windowMover.windows(in: src)
            windowMover.evacuate(wins, from: src, to: CGMainDisplayID(), remember: !again)
        }
        guard await virtualDisplay.apply(points: pt, mirrorOnly: [replace]), let vid = virtualDisplay.displayID else {
            if carry { carrying = replace; await returnWindows() }
            return false
        }
        if carry {
            try? await Task.sleep(for: .milliseconds(400)) // que macOS termine de acomodar los escritorios
            windowMover.bring(wins, from: src, to: vid)
            carrying = replace
        }
        return true
    }

    /// Devuelve las ventanas llevadas a la virtual a su monitor: deshace el espejo (la virtual queda como
    /// pantalla extendida, con las ventanas) y las mueve. No elimina la virtual.
    @MainActor
    private func returnWindows() async {
        guard let mon = carrying else { return }
        carrying = nil
        guard let vid = virtualDisplay.displayID, Displays.isOnline(mon) else { windowMover.forget(); return }
        let vb = CGDisplayBounds(vid)
        let wins = windowMover.windows(in: vb)
        let size = displays.frame(mon).size
        virtualDisplay.unmirror()
        // Esperar a que el monitor vuelva a ser una pantalla propia, con su tamaño (antes, mover la ventana ahí
        // no siempre llegaba y quedaba en la virtual, que después se elimina).
        for _ in 0..<40 where Displays.isMirroring(mon) || CGDisplayBounds(mon).size != size || CGDisplayIsActive(mon) == 0 {
            try? await Task.sleep(for: .milliseconds(50))
        }
        try? await Task.sleep(for: .milliseconds(250))
        windowMover.giveBack(wins, from: vb, to: mon)
        try? await Task.sleep(for: .milliseconds(250)) // que el movimiento se asiente antes de quitar la virtual
    }

    /// Una miniatura fija de cada monitor para el selector del teléfono. El monitor reemplazado no se puede
    /// capturar (espeja la virtual): su miniatura es la virtual, que es lo que muestra.
    @MainActor
    private func thumbnails() async -> [DisplayThumb] {
        guard let content = try? await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true) else { return [] }
        var out: [DisplayThumb] = []
        for d in displays.list() {
            let id = CGDirectDisplayID(d.id)
            let src = virtualDisplay.mirrored.contains(id) ? (virtualDisplay.displayID ?? id) : id
            guard let scd = content.displays.first(where: { $0.displayID == src }) else { continue }
            let cfg = SCStreamConfiguration()
            cfg.width = 360
            cfg.height = max(1, 360 * scd.height / max(scd.width, 1))
            cfg.showsCursor = false
            guard let img = try? await SCScreenshotManager.captureImage(contentFilter: SCContentFilter(display: scd, excludingWindows: []), configuration: cfg),
                  let jpeg = Self.jpeg(img) else { continue }
            out.append(DisplayThumb(id: d.id, jpeg: jpeg.base64EncodedString(), w: img.width, h: img.height))
        }
        duoLog("miniaturas: \(out.count) (\(out.reduce(0) { $0 + $1.jpeg.count } / 1024) KB)")
        return out
    }

    private static func jpeg(_ img: CGImage) -> Data? {
        let data = NSMutableData()
        guard let dest = CGImageDestinationCreateWithData(data, "public.jpeg" as CFString, 1, nil) else { return nil }
        CGImageDestinationAddImage(dest, img, [kCGImageDestinationLossyCompressionQuality: 0.6] as CFDictionary)
        return CGImageDestinationFinalize(dest) ? data as Data : nil
    }

    /// Elimina la virtual y espera a que la pantalla real vuelva a ser la principal (ScreenCaptureKit la
    /// lista recién entonces).
    @MainActor
    private func releaseVirtualDisplay() async {
        guard let vid = virtualDisplay.displayID else { return }
        await returnWindows()
        virtualDisplay.destroy()
        for _ in 0..<30 where CGMainDisplayID() == vid || CGDisplayIsOnline(vid) != 0 {
            try? await Task.sleep(for: .milliseconds(50))
        }
    }

    private func notify(_ text: String) {
        guard Bundle.main.bundleIdentifier != nil else { return }
        let c = UNMutableNotificationContent()
        c.title = "Tinybook"
        c.body = text
        UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: UUID().uuidString, content: c, trigger: nil))
    }

    // MARK: barra de menú

    private func updateIcon() {
        let connected = session?.isAuthenticated == true
        statusItem.button?.image = connected ? Self.menuIconConnected : Self.menuIcon
        statusItem.button?.appearsDisabled = !(signaling?.connected ?? false) && !connected
    }

    /// La silueta del ícono de Tinybook (Resources/MenuIcon.png, de design/icon/generar.sh) como plantilla, para que
    /// macOS la pinte según el tema; con un teléfono conectado va en naranja, el color de acción de la app. Sin el archivo (swift run) usa un símbolo.
    private static let menuIcon: NSImage? = {
        guard let url = Bundle.main.url(forResource: "MenuIcon", withExtension: "png"), let img = NSImage(contentsOf: url) else {
            return NSImage(systemSymbolName: "laptopcomputer", accessibilityDescription: "Tinybook")
        }
        img.size = NSSize(width: 18, height: 18)
        img.isTemplate = true
        img.accessibilityDescription = "Tinybook"
        return img
    }()

    private static let menuIconConnected: NSImage? = menuIcon.map { mask in
        let img = NSImage(size: mask.size, flipped: false) { rect in
            mask.draw(in: rect)
            NSColor(srgbRed: 0xd9 / 255, green: 0x77 / 255, blue: 0x57 / 255, alpha: 1).set()
            rect.fill(using: .sourceIn)
            return true
        }
        img.accessibilityDescription = "Tinybook: conectado"
        return img
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        let status: String
        if case .authenticated(let n)? = session?.state { status = "Conectado: \(n)" }
        else if session?.state == .authenticating || session?.state == .negotiating { status = "Conectando…" }
        else { status = signaling.connected ? "Listo, esperando al teléfono" : "Sin conexión con el servidor" }
        menu.addItem(disabled(status))
        if session?.isAuthenticated == true, !displaySummary.isEmpty { menu.addItem(disabled(displaySummary)) }

        if session?.isAuthenticated == true {
            menu.addItem(item("Desconectar", #selector(disconnect)))
        }
        menu.addItem(.separator())
        menu.addItem(item("Emparejar un teléfono…", #selector(pair)))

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
        pm.addItem(item("Accesibilidad: \(ax ? "concedido ✓" : "falta — abrir Ajustes")", #selector(openAXSettings)))
        perms.submenu = pm
        menu.addItem(perms)

        let login = item("Abrir al iniciar sesión", #selector(toggleLoginItem))
        login.state = SMAppService.mainApp.status == .enabled ? .on : .off
        menu.addItem(login)
        let lock = item("Bloquear el Mac un minuto después de desconectar", #selector(toggleLockAfter))
        lock.state = UserDefaults.standard.bool(forKey: Self.lockKey) ? .on : .off
        menu.addItem(lock)
        menu.addItem(item("Instalar en otro computador…", #selector(openDownloads)))
        menu.addItem(item("Cambiar servidor…", #selector(changeServer)))
        menu.addItem(.separator())
        if let s = updater.status { menu.addItem(disabled(s)) }
        else if let r = updater.available { menu.addItem(item("Actualizar a la versión \(r.version)…", #selector(installUpdate))) }
        else { menu.addItem(item("Buscar actualizaciones…", #selector(checkUpdates))) }
        if duoLogFile != nil { menu.addItem(item("Abrir el registro (log)", #selector(openLog))) }
        menu.addItem(disabled("Tinybook \(updater.current)"))
        menu.addItem(.separator())
        menu.addItem(item("Salir de Tinybook", #selector(quit)))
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
        let (link, code) = newPairingCode()
        let w = PairingWindow(link: link, code: code)
        w.onRenew = { [weak self] in self?.newPairingCode() }
        w.onClose = { [weak self, weak w] in
            guard let self, self.pairingWindow === w else { return }
            self.pairingCode = nil // cerrar la ventana invalida el código
            self.pairingWindow = nil
        }
        pairingWindow = w
        w.show()
    }

    /// Reemplaza el código de emparejamiento: el anterior deja de valer.
    private func newPairingCode() -> (URL, PairingCode) {
        let code = PairingCode()
        pairingCode = code
        let link = PairingWindow.link(server: server, identity: store.identity, code: code, hostName: hostName)
        // Solo en pruebas automáticas (DUO_STORE_DIR): el enlace lleva roomSecret y nunca va al log en uso normal.
        if ProcessInfo.processInfo.environment["DUO_STORE_DIR"] != nil { duoLog("enlace de pairing (dev): \(link.absoluteString)") }
        return (link, code)
    }

    @objc private func revoke(_ sender: NSMenuItem) {
        guard let id = sender.representedObject as? String else { return }
        store.revoke(id)
        if session?.deviceId == id { session?.close("dispositivo revocado") }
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
        displays.onChange = { [weak self] in self?.displaysChanged() }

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

    @objc private func openLog() {
        if let f = duoLogFile { NSWorkspace.shared.open(f) }
    }

    /// La página de descargas del servidor, con el código de invitación en el fragmento (no llega al servidor) si este
    /// Mac lo tiene: así sale el enlace para mandarle a otra persona o abrir en otro computador.
    @objc private func openDownloads() {
        var s = server.absoluteString
        if s.hasSuffix("/") { s.removeLast() }
        s += "/descargar"
        let invite = ServerSetting.invite
        if !invite.isEmpty { s += "#invite=" + (invite.addingPercentEncoding(withAllowedCharacters: .alphanumerics) ?? "") }
        if let u = URL(string: s) { NSWorkspace.shared.open(u) }
    }

    /// Otro Worker = otra sala de señalización: se guarda y se reinicia la app para empezar limpio.
    @objc private func changeServer() {
        guard let u = ServerSetting.ask(current: server, message: "Al cambiarlo, la app se reinicia. Los dispositivos emparejados se conservan, pero tienen que abrir la app web del servidor nuevo."),
              u != server else { return }
        UserDefaults.standard.set(u.absoluteString, forKey: "server")
        duoLog("servidor cambiado a \(u.absoluteString): reiniciando")
        let path = Bundle.main.bundlePath
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/bin/sh")
        p.arguments = ["-c", "sleep 1; open \"$0\"", path]
        try? p.run()
        NSApp.terminate(nil)
    }
    @objc private func checkUpdates() { updater.check(userInitiated: true) }
    @objc private func installUpdate() { updater.promptAvailable() }
    @objc private func quit() { NSApp.terminate(nil) }
}
