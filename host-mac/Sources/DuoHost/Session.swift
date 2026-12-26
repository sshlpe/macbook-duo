import AppKit
import DuoCore
import Foundation
import WebRTC

/// Una sesión con un viewer: RTCPeerConnection, los DataChannels control/input/motion y la autenticación.
/// Hasta `pair.ok` no sale video ni se procesa input (seguridad.md).
final class Session: NSObject, RTCPeerConnectionDelegate, RTCDataChannelDelegate {
    enum State: Equatable { case negotiating, authenticating, authenticated(deviceName: String), closed(String) }

    var sendSignal: ((SignalMessage) -> Void)?
    var onState: ((State) -> Void)?
    var pairingCode: (() -> PairingCode?)?
    /// El viewer pidió otra pantalla (E4). Lo resuelve HostController, que luego llama a `setDisplay`.
    var onDisplayRequest: ((DisplayRequest) -> Void)?
    /// El viewer abrió el selector de pantallas: HostController arma las miniaturas y llama a `sendThumbs`.
    var onThumbsRequest: (() -> Void)?
    var onAudio: ((Bool) -> Void)?
    /// Spike WebCodecs: el teléfono pidió el video por el canal `video` (o volver a la pista de WebRTC con nil).
    /// HostController manda ahí los cuadros capturados en vez de a la pista.
    var onDirectVideo: ((DirectVideo?) -> Void)?
    /// Zoom nítido (solo video directo): el teléfono pide capturar a resolución completa mientras hay zoom.
    var onCaptureDetail: ((Bool) -> Void)?
    /// Quién es este host (va en pair.ok): el teléfono compara la revisión del protocolo y ofrece actualizar.
    var hostInfo: () -> HostInfo? = { nil }
    /// host.update del teléfono autenticado: (acción, nombre del dispositivo).
    var onHostUpdate: ((HostUpdateAction, String) -> Void)?
    private var direct: DirectVideo?

    private(set) var state = State.negotiating { didSet { if state != oldValue { onState?(state) } } }
    var isAuthenticated: Bool { if case .authenticated = state { return true } else { return false } }

    private let factory: RTCPeerConnectionFactory
    private let track: RTCVideoTrack
    private let audioTrack: RTCAudioTrack
    private let store: Store
    private let hostName: String
    // Margen para las ráfagas (Mission Control, cambio de escritorio): con tope 10 la estimación se quedaba en
    // ~6 Mbps y un cuadro grande tardaba ~150 ms en llegar, lo que inflaba el buffer del teléfono (2026-12-19).
    private let maxMbps = 25.0
    private let minMbps = 1.5
    private let startMbps = 8.0
    private let fps = 60

    private var pc: RTCPeerConnection?
    private var transceiver: RTCRtpTransceiver?
    private var control: RTCDataChannel?
    private var input: RTCDataChannel?
    private var motion: RTCDataChannel?
    private var videoChannel: RTCDataChannel?
    private var iceQueue: [RTCIceCandidate] = []

    private(set) var deviceId: String?
    private var nonce: String?
    private var authTimer: Timer?
    private var injector: InputInjector?
    private let keys = KeyInjector()
    private var cursorTimer: Timer?
    private var statsTimer: Timer?
    private var files: [String: FileReceiver] = [:]
    private lazy var clipboard = ClipboardSync { [weak self] text in
        self?.sendControl(.clipboardChanged(ClipboardChanged(text: text)))
    }
    /// Pantalla del teléfono en píxeles (del hello): tope de la captura si el viewer no pide pantalla.
    private(set) var viewportPx: CGSize?
    /// Lo último que reportó el teléfono (jitter buffer, decode, descartados) y los contadores del envío.
    private var rxStats: Stats?
    private var lastRxLog = Date.distantPast
    private var prevAudioTx: (pk: Double, by: Double, t: Date)?
    private var prevAudioDur = 0.0
    private var lastAudioTxLog = Date.distantPast
    private var prevTx: (frames: Double, encode: Double, huge: Double, bytes: Double, key: Double, qp: Double, sent: Double, cap: Int, t: Date)?
    /// Cuadros que entregó la captura (HostController): si son muchos más que los encodados, el cuello está
    /// en el encoder o en el control de tasa, no en la captura.
    var capturedFrames: () -> Int = { 0 }
    private let latencyMarker = LatencyMarker()
    private var lastCursor: (x: Double, y: Double, shape: String)?
    /// Un rechazo es definitivo: después de pair.denied no se procesa nada más en esta sesión.
    private var denied = false

    private let iceServers: [IceServer]
    /// Por relevo TURN se paga cada GB: el video baja a este tope (y vuelve a maxMbps si la ruta pasa a directa).
    private let relayMaxMbps = 3.0
    private var relayed = false

    init(factory: RTCPeerConnectionFactory, track: RTCVideoTrack, audioTrack: RTCAudioTrack, store: Store, hostName: String,
         iceServers: [IceServer] = []) {
        self.iceServers = iceServers
        self.factory = factory
        self.track = track
        self.audioTrack = audioTrack
        self.store = store
        self.hostName = hostName
    }

    // MARK: ciclo de vida

    func start() {
        let rtc = RTCConfiguration()
        rtc.sdpSemantics = .unifiedPlan
        rtc.iceServers = iceServers.isEmpty
            ? [RTCIceServer(urlStrings: ["stun:stun.cloudflare.com:3478"])]
            : iceServers.map { RTCIceServer(urlStrings: $0.urls, username: $0.username, credential: $0.credential) }
        rtc.continualGatheringPolicy = .gatherContinually
        let constraints = RTCMediaConstraints(mandatoryConstraints: nil, optionalConstraints: nil)
        guard let pc = factory.peerConnection(with: rtc, constraints: constraints, delegate: self) else {
            close("no se pudo crear la conexión"); return
        }
        self.pc = pc
        control = makeChannel(pc, Channels.control)
        input = makeChannel(pc, Channels.input)
        motion = makeChannel(pc, Channels.motion)
        videoChannel = makeChannel(pc, Channels.video)

        let tinit = RTCRtpTransceiverInit()
        tinit.direction = .sendOnly
        tinit.streamIds = ["screen"]
        transceiver = pc.addTransceiver(with: track, init: tinit)
        let ainit = RTCRtpTransceiverInit()
        ainit.direction = .sendOnly
        ainit.streamIds = ["screen"] // mismo stream que el video: el teléfono lo reproduce en el mismo <video>
        let audioTransceiver = pc.addTransceiver(with: audioTrack, init: ainit)
        preferH264()
        preferAudioRed(audioTransceiver)

        // Toda la sesión, incluida la autenticación, tiene que terminar a tiempo.
        authTimer = Timer.scheduledTimer(withTimeInterval: 30, repeats: false) { [weak self] _ in
            guard let self, !self.isAuthenticated else { return }
            self.deny(.timeout)
        }

        pc.offer(for: constraints) { [weak self] sdp, err in
            guard let self, let sdp, err == nil else { self?.close("createOffer falló"); return }
            pc.setLocalDescription(sdp) { err in
                DispatchQueue.main.async {
                    if let err { self.close("setLocalDescription: \(err.localizedDescription)"); return }
                    self.sendSignal?(.sdp(Sdp(sdp: SessionDescription(type: .offer, sdp: sdp.sdp))))
                }
            }
        }
    }

    private func setDirect(_ d: DirectVideo?) {
        if direct != nil && d == nil { onCaptureDetail?(false) } // el zoom nítido es solo del video directo
        direct?.stop()
        direct = d
        onDirectVideo?(d)
    }

    func close(_ reason: String) {
        if case .closed = state { return }
        authTimer?.invalidate()
        cursorTimer?.invalidate()
        statsTimer?.invalidate()
        for f in files.values { f.cancel("sesión cerrada") }
        clipboard.stop()
        latencyMarker.handle(LatencyProbe(id: 0, phase: .stop), display: 0) // si la sesión se corta a mitad de prueba
        setDirect(nil)
        files = [:]
        injector?.releaseAll() // nunca dejar un botón ni una tecla apretados en el Mac
        keys.releaseAll()
        injector = nil
        for ch in [control, input, motion] { ch?.close() }
        pc?.close()
        pc = nil
        state = .closed(reason)
        duoLog("sesión cerrada: \(reason)")
    }

    private func makeChannel(_ pc: RTCPeerConnection, _ spec: ChannelSpec) -> RTCDataChannel? {
        let c = RTCDataChannelConfiguration()
        c.isNegotiated = true
        c.channelId = spec.id
        c.isOrdered = spec.ordered
        if let r = spec.maxRetransmits { c.maxRetransmits = r }
        let ch = pc.dataChannel(forLabel: spec.name, configuration: c)
        ch?.delegate = self
        return ch
    }

    // MARK: señalización entrante

    func handle(_ msg: SignalMessage) {
        guard let pc else { return }
        switch msg {
        case .sdp(let m) where m.sdp.type == .answer:
            // Una respuesta a una oferta anterior (sesión ya reemplazada) se ignora.
            guard pc.signalingState == .haveLocalOffer else { duoLog("respuesta fuera de lugar, ignorada"); return }
            duoLog("respuesta: playout-delay \(m.sdp.sdp.contains("rtp-hdrext/playout-delay") ? "aceptado" : "NO aceptado por el teléfono")")
            pc.setRemoteDescription(RTCSessionDescription(type: .answer, sdp: mungeAnswer(m.sdp.sdp))) { [weak self] err in
                DispatchQueue.main.async {
                    guard let self else { return }
                    if let err { self.close("setRemoteDescription: \(err.localizedDescription)"); return }
                    for c in self.iceQueue { pc.add(c) { _ in } }
                    self.iceQueue = []
                }
            }
        case .ice(let m):
            guard !m.candidate.candidate.isEmpty else { return }
            let c = RTCIceCandidate(sdp: m.candidate.candidate, sdpMLineIndex: Int32(m.candidate.sdpMLineIndex ?? 0),
                                    sdpMid: m.candidate.sdpMid)
            if pc.remoteDescription == nil { iceQueue.append(c) } else { pc.add(c) { _ in } }
        default:
            break
        }
    }

    // MARK: autenticación (canal control)

    private func handleControl(_ msg: ControlMessage) {
        guard !denied else { return }
        if isAuthenticated, case .pairResponse = msg { return } // no se re-autentica una sesión abierta
        switch msg {
        case .hello(let m):
            guard m.v == Proto.protocolVersion else { deny(.version); return }
            deviceId = m.deviceId
            state = .authenticating
            viewportPx = CGSize(width: m.client.viewport.w * m.client.dpr, height: m.client.viewport.h * m.client.dpr)
            duoLog("hello de \(m.deviceId.prefix(8))… rev \(m.rev ?? 1) · viewport \(Int(m.client.viewport.w))×\(Int(m.client.viewport.h)) @\(m.client.dpr)x, \(m.client.posture.rawValue)")
            if store.device(m.deviceId) != nil {
                sendChallenge()
            } else {
                // Desconocido: el pair.register viaja justo detrás del hello. Si no llega, se rechaza pronto.
                DispatchQueue.main.asyncAfter(deadline: .now() + 3) { [weak self] in
                    guard let self, self.nonce == nil, !self.isAuthenticated else { return }
                    self.deny(.unknownDevice)
                }
            }

        case .pairRegister(let m):
            guard m.deviceId == deviceId else { deny(.unknownDevice); return }
            // Ya registrado con la misma clave (el teléfono no alcanzó a guardar pair.ok): solo se verifica la firma.
            if let known = store.device(m.deviceId), known.publicKey == m.publicKey {
                if nonce == nil { sendChallenge() } // si ya hay un desafío pendiente (por el hello), vale ese
                return
            }
            guard let code = pairingCode?(), code.consume(m.code) else {
                duoLog("pairing rechazado: código inválido o vencido"); deny(.badCode); return
            }
            guard let spki = Data(base64URL: m.publicKey), DuoCrypto.isValidPublicKey(spki) else {
                deny(.badSignature); return
            }
            store.add(PairedDevice(deviceId: m.deviceId, name: String(m.name.prefix(60)), publicKey: m.publicKey, addedAt: Date()))
            duoLog("dispositivo emparejado: \(m.name)")
            sendChallenge()

        case .pairResponse(let m):
            guard let nonce, m.deviceId == deviceId, let dev = store.device(m.deviceId),
                  let spki = Data(base64URL: dev.publicKey), let sig = Data(base64URL: m.sig) else {
                deny(.unknownDevice); return
            }
            guard let hostFp = pc?.localDescription.flatMap({ DuoCrypto.fingerprint(inSDP: $0.sdp) }),
                  let viewerFp = pc?.remoteDescription.flatMap({ DuoCrypto.fingerprint(inSDP: $0.sdp) }) else {
                deny(.fingerprint); return
            }
            let message = DuoCrypto.authMessage(nonce: nonce, viewerFingerprint: viewerFp, hostFingerprint: hostFp)
            guard DuoCrypto.verify(publicKeySPKI: spki, signatureRaw: sig, message: message) else {
                duoLog("firma inválida de \(dev.name)"); deny(.badSignature); return
            }
            self.nonce = nil
            authTimer?.invalidate()
            store.touch(dev.deviceId)
            sendControl(.pairOk(PairOk(hostName: hostName, host: hostInfo())))
            applyEncodingParameters()
            state = .authenticated(deviceName: dev.name)
            duoLog("autenticado: \(dev.name)")
            startInput()
            prevTx = nil
            statsTimer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in self?.pollStats() }
            clipboard.start()

        case .displayRequest(let m):
            guard isAuthenticated else { return }
            onDisplayRequest?(m)

        case .displayThumbsGet:
            guard isAuthenticated else { return }
            onThumbsRequest?()
        case .hostUpdate(let m):
            guard case .authenticated(let name) = state else { return }
            onHostUpdate?(m.action, name)
        case .latencyProbe(let m):
            guard isAuthenticated, let inj = injector else { return }
            sendControl(.latencyAck(LatencyAck(id: m.id, size: Double(LatencyMarker.size))))
            latencyMarker.handle(m, display: inj.displayID)

        case .videoTransport(let m):
            guard isAuthenticated else { return }
            if m.mode == .direct, let ch = videoChannel {
                setDirect(DirectVideo(channel: ch, mbps: m.mbps ?? 20))
            } else {
                setDirect(nil)
                duoLog("video por la pista de WebRTC")
            }

        case .captureDetail(let m):
            guard isAuthenticated, direct != nil else { return }
            onCaptureDetail?(m.full)

        case .streamKeyframe:
            guard isAuthenticated else { return }
            direct?.requestKeyframe()

        case .latencyReport(let m):
            duoLog(String(format: "latencia (%@): total %.0f ms p50 · %.0f ms p90 · red ida y vuelta %.0f ms · %d pruebas, %d perdidas",
                          m.mode, m.totalP50, m.totalP90, m.netP50, m.n, m.lost))

        case .stats(let m):
            rxStats = m
            logRx(m)

        case .clientLog(let m):
            guard isAuthenticated else { return }
            for e in m.events.prefix(60) {
                duoLog("teléfono: " + String(String.UnicodeScalarView(e.unicodeScalars.prefix(200).filter { !CharacterSet.controlCharacters.contains($0) })))
            }

        case .audioSet(let m):
            guard isAuthenticated else { return }
            onAudio?(m.on)

        case .clipboardSet(let m):
            guard isAuthenticated, m.text.utf8.count <= ClipboardSync.maxBytes else { return }
            clipboard.set(m.text)
            duoLog("portapapeles: \(m.text.count) caracteres del teléfono\(m.paste == true ? ", pegados" : "")")
            if m.paste == true { keys.handle(.shortcut(Shortcut(keys: ["meta", "KeyV"]))) }

        default:
            // El resto de los mensajes de control llegan en etapas siguientes.
            break
        }
    }

    /// La pantalla transmitida cambió: el input apunta a ella y el viewer recibe sus medidas.
    func setDisplay(_ id: CGDirectDisplayID, mode: DisplayStateMode, px: CGSize, replaces: CGDirectDisplayID? = nil) {
        guard isAuthenticated, let inj = injector else { return }
        inj.retarget(id)
        let b = inj.bounds
        sendControl(.displayState(DisplayState(mode: mode, px: Size(w: px.width, h: px.height),
                                               pt: Size(w: b.width, h: b.height), displayId: Int(id),
                                               replaces: replaces.map { Int($0) })))
        pollCursor(force: true)
    }

    func sendThumbs(_ thumbs: [DisplayThumb]) {
        guard isAuthenticated else { return }
        sendControl(.displayThumbs(DisplayThumbs(thumbs: thumbs)))
    }

    /// Los monitores del Mac, para el selector del teléfono.
    func sendDisplays(_ list: [MacDisplay]) {
        guard isAuthenticated else { return }
        sendControl(.displayList(DisplayList(displays: list)))
    }

    // MARK: estadísticas (latencia)

    /// Cada segundo: contadores del envío (encode, fps, cuadros enormes, motivo de la limitación). Van al
    /// teléfono, y al log junto a lo que reportó el teléfono cuando hubo movimiento, para ver de una mirada
    /// dónde se va el tiempo (encode en el Mac, jitter buffer o decode en el teléfono).
    private func pollStats() {
        pc?.statistics { [weak self] report in
            guard let self else { return }
            var out: [String: NSObject]?
            if let a = report.statistics.values.first(where: { $0.type == "outbound-rtp" && ($0.values["kind"] as? String) == "audio" }) {
                let pk = (a.values["packetsSent"] as? NSNumber)?.doubleValue ?? 0
                let by = (a.values["bytesSent"] as? NSNumber)?.doubleValue ?? 0
                // Segundos de audio que entraron al encoder: por segundo real debería sumar 1.
                let src = report.statistics.values.first { $0.type == "media-source" && ($0.values["kind"] as? String) == "audio" }
                let dur = (src?.values["totalSamplesDuration"] as? NSNumber)?.doubleValue ?? 0
                let level = (src?.values["audioLevel"] as? NSNumber)?.doubleValue ?? 0
                DispatchQueue.main.async {
                    defer { self.prevAudioTx = (pk, by, Date()); self.prevAudioDur = dur }
                    guard let p = self.prevAudioTx, Date().timeIntervalSince(self.lastAudioTxLog) >= 2 else { return }
                    let dt = max(Date().timeIntervalSince(p.t), 0.001)
                    guard pk > p.pk else { return }
                    self.lastAudioTxLog = Date()
                    let pps = (pk - p.pk) / dt, secs = (dur - self.prevAudioDur) / dt
                    duoLogPeriodic("audio.envio", unusual: pps < 45 || secs < 0.95 || secs > 1.05,
                                   String(format: "audio envío: %.0f paquetes/s (debería ~50) · %.0f kbps · al encoder %.2f s de audio por s · nivel %.2f",
                                          pps, (by - p.by) * 8 / dt / 1000, secs, level))
                }
            }
            for s in report.statistics.values where s.type == "outbound-rtp" && (s.values["kind"] as? String) == "video" { out = s.values }
            // Estimación de ancho de banda de la ruta elegida (lo que el control de congestión cree que cabe).
            var bwe: Double?
            if let t = report.statistics.values.first(where: { $0.type == "transport" }),
               let pid = t.values["selectedCandidatePairId"] as? String,
               let v = report.statistics[pid]?.values["availableOutgoingBitrate"] as? NSNumber { bwe = v.doubleValue / 1e6 }
            let relayed = Self.isRelayed(report)
            if relayed != self.relayed {
                DispatchQueue.main.async {
                    guard relayed != self.relayed else { return }
                    self.relayed = relayed
                    duoLog(relayed ? "ruta por relevo TURN: video limitado a \(Int(self.relayMaxMbps)) Mbps" : "ruta directa: video sin límite de relevo")
                    self.applyEncodingParameters()
                }
            }
            guard let o = out else { return }
            func num(_ k: String) -> Double { (o[k] as? NSNumber)?.doubleValue ?? 0 }
            let now = Date()
            let cur = (frames: num("framesEncoded"), encode: num("totalEncodeTime"), huge: num("hugeFramesSent"), bytes: num("bytesSent"),
                       key: num("keyFramesEncoded"), qp: num("qpSum"), sent: num("framesSent"), cap: self.capturedFrames(), t: now)
            let target = num("targetBitrate") / 1e6
            let limited = o["qualityLimitationReason"] as? String ?? "?"
            let encoder = o["encoderImplementation"] as? String
            DispatchQueue.main.async {
                defer { self.prevTx = cur }
                guard let p = self.prevTx else { return }
                let dt = max(now.timeIntervalSince(p.t), 0.001)
                let frames = cur.frames - p.frames
                let fps = frames / dt
                let encodeMs = frames > 0 ? (cur.encode - p.encode) / frames * 1000 : 0
                let mbps = (cur.bytes - p.bytes) * 8 / dt / 1e6
                let huge = Int(cur.huge - p.huge)
                let keys = Int(cur.key - p.key)
                let capFps = Double(cur.cap - p.cap) / dt
                let qp = frames > 0 ? (cur.qp - p.qp) / frames : 0
                self.sendControl(.stats(Stats(fps: fps, kbps: mbps * 1000, encoder: encoder, encodeMs: encodeMs, limitedBy: limited, locked: MacLock.isLocked ? true : nil)))
                guard fps >= 5 || huge > 0 || keys > 0 else { return } // pantalla quieta: nada que registrar
                let rx = self.rxStats
                func f(_ v: Double?, _ d: Int = 0) -> String { v.map { String(format: "%.\(d)f", $0) } ?? "–" }
                duoLog("cap \(f(capFps)) fps · qp \(f(qp)) · objetivo \(f(target, 1)) · bwe \(f(bwe, 1)) Mbps · tx \(f(fps)) fps · encode \(f(encodeMs, 1)) ms · \(f(mbps, 1)) Mbps · \(limited)\(huge > 0 ? " · \(huge) enormes" : "")\(keys > 0 ? " · \(keys) keyframes" : "")"
                    + " | rx \(f(rx?.fps)) fps · buffer \(f(rx?.jitterMs)) ms · decode \(f(rx?.decodeMs, 1)) ms · descartados \(f(rx?.dropped)) · rtt \(f(rx?.rttMs)) ms")
            }
        }
    }

    /// Lo que ve el teléfono (cada 2 s si algo anda mal; si no, un resumen por minuto): la ida y vuelta de red (en video directo no hay otra línea que la anote) y
    /// cómo llega el audio. Así un pico de latencia o un corte de sonido se cruza con las líneas "directo:" del log.
    private func logRx(_ m: Stats) {
        let hasAudio = m.audioConcealPct != nil
        guard direct != nil || hasAudio, Date().timeIntervalSince(lastRxLog) >= 2 else { return }
        lastRxLog = Date()
        func f(_ v: Double?, _ d: Int = 0) -> String { v.map { String(format: "%.\(d)f", $0) } ?? "–" }
        var line = "rx: rtt \(f(m.rttMs)) ms"
        if hasAudio {
            line += " · audio: buffer \(f(m.audioBufferMs)) ms · ocultado \(f(m.audioConcealPct, 1)) % · estirado \(f(m.audioStretchPct, 1)) % · perdidos \(f(m.audioLost))"
        }
        let unusual = (m.rttMs ?? 0) > 100 || (m.audioConcealPct ?? 0) > 2 || (m.audioLost ?? 0) >= 3
        duoLogPeriodic("rx", unusual: unusual, line)
    }

    // MARK: input (E2)

    private func startInput() {
        if !InputInjector.isTrusted {
            duoLog("falta el permiso de Accesibilidad: el Duo verá la pantalla pero no podrá controlarla")
            InputInjector.requestTrust()
        }
        // Apunta a la principal hasta que HostController confirme la pantalla (setDisplay).
        let inj = InputInjector()
        injector = inj
        lastCursor = nil
        pollCursor(force: true)
        cursorTimer = Timer.scheduledTimer(withTimeInterval: 1.0 / 20, repeats: true) { [weak self] _ in self?.pollCursor(force: false) }
    }

    /// El viewer dibuja el cursor él mismo (sin esperar al video). Aquí se le avisa de cambios de forma
    /// y de movimientos que no vinieron de él (mouse físico, apps que mueven el cursor).
    private func pollCursor(force: Bool) {
        guard let inj = injector, let loc = CGEvent(source: nil)?.location else { return }
        let shape = CursorShape.current()
        let b = inj.bounds
        let moved = hypot(loc.x - inj.lastInjected.x, loc.y - inj.lastInjected.y) > 1
        // Tras un movimiento nuestro, el sistema tarda en reflejarlo: en esa ventana no se corrige la posición.
        let quiet = Date().timeIntervalSince(inj.lastInjectedAt) > 0.3
        let external = moved && quiet
        if external { inj.adoptSystemPosition(loc) }
        guard force || external || shape != lastCursor?.shape else { return }
        let p = external || force ? loc : inj.lastInjected
        let x = (p.x - b.minX) / b.width, y = (p.y - b.minY) / b.height
        lastCursor = (x, y, shape)
        sendControl(.cursor(Cursor(x: x, y: y, shape: shape)))
    }

    private func sendChallenge() {
        let n = DuoCrypto.randomBytes(32).base64URL
        nonce = n
        sendControl(.pairChallenge(PairChallenge(nonce: n)))
    }

    private func deny(_ reason: PairDeniedReason) {
        guard !denied else { return }
        denied = true
        nonce = nil
        sendControl(.pairDenied(PairDenied(reason: reason)))
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { [weak self] in self?.close("denegado: \(reason.rawValue)") }
    }

    func sendUpdateState(_ s: HostUpdateState) {
        guard isAuthenticated else { return }
        sendControl(.hostUpdateState(s))
    }

    private func sendControl(_ msg: ControlMessage) {
        guard let control, let data = try? JSONEncoder().encode(msg) else { return }
        control.sendData(RTCDataBuffer(data: data, isBinary: false))
    }

    // MARK: SDP y codificación (ajustes validados en el spike de latencia)

    private func preferH264() {
        guard let transceiver else { return }
        let caps = factory.rtpSenderCapabilities(forKind: kRTCMediaStreamTrackKindVideo).codecs
        let h264 = caps.filter { $0.mimeType.lowercased() == "video/h264" }
            .sorted { ($0.parameters["profile-level-id"] ?? "").hasPrefix("64") && !($1.parameters["profile-level-id"] ?? "").hasPrefix("64") }
        let rest = caps.filter { $0.mimeType.lowercased() != "video/h264" }
        do { try transceiver.setCodecPreferences(h264 + rest, error: ()) } catch { duoLog("setCodecPreferences: \(error)") }
    }

    /// Redundancia de audio (RED, RFC 2198): cada paquete lleva también el fragmento anterior de Opus, así un
    /// paquete perdido suelto se recupera del siguiente sin esperar. Por celular se perdían 2–8 de 50 por segundo y
    /// se oían como microcortes (2026-12-20). Cuesta el doble de bitrate de audio (~260 kbps) y nada de latencia.
    private func preferAudioRed(_ t: RTCRtpTransceiver?) {
        guard let t else { return }
        let caps = factory.rtpSenderCapabilities(forKind: kRTCMediaStreamTrackKindAudio).codecs
        let red = caps.filter { $0.mimeType.lowercased() == "audio/red" }
        guard !red.isEmpty else { duoLog("audio: WebRTC no ofrece RED, va solo Opus"); return }
        let rest = caps.filter { $0.mimeType.lowercased() != "audio/red" }
        do { try t.setCodecPreferences(red + rest, error: ()) } catch { duoLog("audio RED: \(error)") }
    }

    /// Safari anuncia H.264 nivel 3.1 (~8 fps a resolución Retina) y libwebrtc limita a ~2.5 Mbps sin
    /// x-google-max-bitrate: se corrigen los dos en la respuesta (spikes/README.md, corridas 2–5).
    private func mungeAnswer(_ sdp: String) -> String {
        var out = DuoCrypto.forceH264Level(sdp, level: "34")
        let maxK = Int(maxMbps * 1000)
        let minK = Int(min(minMbps, relayMaxMbps) * 1000), startK = Int(startMbps * 1000)
        // Opus: el teléfono no pide estéreo por defecto; sin stereo=1 el Mac lo mezcla a mono.
        let opusPT = out.components(separatedBy: "\r\n").compactMap { l -> String? in
            guard l.hasPrefix("a=rtpmap:"), l.lowercased().contains(" opus/48000") else { return nil }
            return String(l.dropFirst(9).prefix { $0 != " " })
        }
        let redPT = out.components(separatedBy: "\r\n").compactMap { l -> String? in
            guard l.hasPrefix("a=rtpmap:"), l.lowercased().contains(" red/48000") else { return nil }
            return String(l.dropFirst(9).prefix { $0 != " " })
        }
        for l in out.components(separatedBy: "\r\n") where redPT.contains(where: { l.hasPrefix("a=fmtp:\($0) ") }) || opusPT.contains(where: { l.hasPrefix("a=fmtp:\($0) ") }) || l.hasPrefix("a=ptime") || l.hasPrefix("a=maxptime") {
            duoLog("respuesta, audio: \(l)")
        }
        out = out.components(separatedBy: "\r\n").map { line in
            if opusPT.contains(where: { line.hasPrefix("a=fmtp:\($0) ") }) {
                return line + ";stereo=1;sprop-stereo=1;maxaveragebitrate=128000"
            }
            // Piso y arranque: con la pantalla quieta la estimación de ancho de banda decae, y el primer cuadro al
            // volver el movimiento salía con muy poco bitrate (borroso) mientras la estimación volvía a subir.
            if redPT.contains(where: { line.hasPrefix("a=fmtp:\($0) ") }) { return line } // RED de audio: "111/111" tal cual
            return line.hasPrefix("a=fmtp:") && !line.contains("apt=")
                ? line + ";x-google-max-bitrate=\(maxK);x-google-min-bitrate=\(minK);x-google-start-bitrate=\(startK)" : line
        }.joined(separator: "\r\n")
        return out
    }

    /// La ruta elegida pasa por TURN si cualquiera de las dos puntas usa un candidato relay.
    private static func isRelayed(_ report: RTCStatisticsReport) -> Bool {
        let stats = report.statistics
        guard let transport = stats.values.first(where: { $0.type == "transport" }),
              let pairId = transport.values["selectedCandidatePairId"] as? String,
              let pair = stats[pairId] else { return false }
        return ["localCandidateId", "remoteCandidateId"].contains { key in
            guard let id = pair.values[key] as? String else { return false }
            return (stats[id]?.values["candidateType"] as? String) == "relay"
        }
    }

    private func applyEncodingParameters() {
        guard let sender = transceiver?.sender else { return }
        let p = sender.parameters
        if let e = p.encodings.first {
            e.maxBitrateBps = NSNumber(value: Int((relayed ? min(maxMbps, relayMaxMbps) : maxMbps) * 1e6))
            e.maxFramerate = NSNumber(value: fps)
        }
        p.degradationPreference = NSNumber(value: RTCDegradationPreference.maintainResolution.rawValue)
        sender.parameters = p
    }

    // MARK: RTCDataChannelDelegate

    func dataChannelDidChangeState(_ dataChannel: RTCDataChannel) {}

    func dataChannel(_ dataChannel: RTCDataChannel, didReceiveMessageWith buffer: RTCDataBuffer) {
        let label = dataChannel.label
        let data = buffer.data
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            if label == Channels.control.name {
                if let msg = try? JSONDecoder().decode(ControlMessage.self, from: data) { self.handleControl(msg) }
            } else if self.isAuthenticated, let injector = self.injector {
                // Antes de autenticar, input y motion se descartan siempre.
                if label == Channels.motion.name {
                    if let msg = try? JSONDecoder().decode(MotionMessage.self, from: data) { injector.handle(msg) }
                } else if label == Channels.input.name {
                    if let msg = try? JSONDecoder().decode(InputMessage.self, from: data) {
                        switch msg {
                        case .key, .textInsert, .shortcut: self.keys.handle(msg)
                        case .releaseAll: injector.handle(msg); self.keys.handle(msg)
                        case .unlock(let u): MacLock.unlock(u.password, with: self.keys) { [weak self] in self?.isAuthenticated == true }
                        default: injector.handle(msg)
                        }
                    }
                }
            }
        }
    }

    // MARK: RTCPeerConnectionDelegate

    func peerConnection(_ pc: RTCPeerConnection, didGenerate candidate: RTCIceCandidate) {
        let c = IceCandidate(candidate: candidate.sdp, sdpMid: candidate.sdpMid, sdpMLineIndex: Int(candidate.sdpMLineIndex))
        DispatchQueue.main.async { self.sendSignal?(.ice(Ice(candidate: c))) }
    }

    func peerConnection(_ pc: RTCPeerConnection, didChange newState: RTCPeerConnectionState) {
        DispatchQueue.main.async {
            switch newState {
            case .failed: self.close("WebRTC falló")
            case .closed: self.close("WebRTC cerrado")
            case .disconnected: duoLog("WebRTC desconectado (puede recuperarse)")
            case .connected: duoLog("WebRTC conectado")
            default: break
            }
        }
    }

    func peerConnection(_ pc: RTCPeerConnection, didChange stateChanged: RTCSignalingState) {}
    func peerConnection(_ pc: RTCPeerConnection, didAdd stream: RTCMediaStream) {}
    func peerConnection(_ pc: RTCPeerConnection, didRemove stream: RTCMediaStream) {}
    func peerConnectionShouldNegotiate(_ pc: RTCPeerConnection) {}
    func peerConnection(_ pc: RTCPeerConnection, didChange newState: RTCIceConnectionState) {}
    func peerConnection(_ pc: RTCPeerConnection, didChange newState: RTCIceGatheringState) {}
    func peerConnection(_ pc: RTCPeerConnection, didRemove candidates: [RTCIceCandidate]) {}
    /// Canales que abre el teléfono: por ahora solo "file:<id>" (un archivo cada uno). El delegado se fija
    /// aquí mismo para no perder el primer mensaje; el receptor no procesa nada hasta confirmar la autenticación.
    func peerConnection(_ pc: RTCPeerConnection, didOpen dataChannel: RTCDataChannel) {
        let label = dataChannel.label
        guard label.hasPrefix("file:") else { return }
        let id = String(label.dropFirst(5).prefix(64))
        let r = FileReceiver(channel: dataChannel, id: id) { [weak self] r, result in
            guard let self else { return }
            self.files[r.id] = nil
            switch result {
            case .success(let name): self.sendControl(.fileSaved(FileSaved(id: r.id, name: name)))
            case .failure(let e): self.sendControl(.fileError(FileError(id: r.id, reason: e.localizedDescription)))
            }
        }
        DispatchQueue.main.async { [weak self] in
            guard let self, self.isAuthenticated else { r.accept(); r.cancel("sin autenticar"); return }
            self.files[id] = r
            r.accept()
        }
    }
}
