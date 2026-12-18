import AppKit
import WebRTC
import DuoCore

// Emisor mínimo (spike 3b): pantalla principal → ScreenCaptureKit → libwebrtc (VideoToolbox) → Duo.
// Usa la señalización y el receptor de spikes/latencia sin cambios.

final class Host {
    private let config: Config
    private let factory: RTCPeerConnectionFactory
    private let source: RTCVideoSource
    private let capturer: RTCVideoCapturer
    private let capture = ScreenCapture()
    private let signaling: Signaling
    private let peer: Peer
    private let pattern: TestPattern?
    private var capturing = false
    private var peerWanted = false

    init(config: Config) {
        self.config = config
        RTCInitializeSSL()
        factory = RTCPeerConnectionFactory(encoderFactory: RTCDefaultVideoEncoderFactory(),
                                           decoderFactory: RTCDefaultVideoDecoderFactory())
        // Modo screencast: libwebrtc ajusta la calidad para contenido de pantalla (texto nítido).
        source = factory.videoSource(forScreenCast: true)
        capturer = RTCVideoCapturer(delegate: source)
        let track = factory.videoTrack(with: source, trackId: "screen")
        peer = Peer(config: config, factory: factory, track: track)
        signaling = Signaling(server: config.server, code: config.code)
        pattern = config.pattern ? TestPattern(load: config.load, code: config.code) : nil
    }

    func start() {
        print("""

        Código para el Duo: \(config.code)
        Abre \(config.server.absoluteString) en Safari del Duo y escribe el código.

        """)

        capture.onFrame = { [source, capturer] pb, ns in
            let frame = RTCVideoFrame(buffer: RTCCVPixelBuffer(pixelBuffer: pb), rotation: ._0, timeStampNs: ns)
            source.capturer(capturer, didCapture: frame)
        }

        peer.sendSignal = { [weak self] msg in self?.signaling.send(msg) }
        peer.onPing = { [weak self] id in self?.pattern?.flash(white: id % 2 == 1) }
        peer.onReset = { [weak self] in self?.pattern?.flash(white: false) }
        peer.onState = { [weak self] s in self?.pattern?.setStatus(s) }

        signaling.onOpen = { [weak self] in self?.signaling.send(["t": "ready-mac"]) }
        signaling.onMessage = { [weak self] m in self?.handle(m) }

        pattern?.show()
        Task { @MainActor in
            do {
                try await capture.start(fps: config.fps, scale: config.scale)
                capturing = true
                if peerWanted { peer.start(captureSize: capture.size) }
            } catch {
                log("no se pudo iniciar la captura: \(error.localizedDescription)")
                log("Da permiso en Ajustes del Sistema → Privacidad y seguridad → Grabación de pantalla y audio del sistema, para la app de terminal, y vuelve a abrirla.")
                exit(2)
            }
        }
        signaling.connect()
    }

    private func handle(_ m: [String: Any]) {
        switch m["t"] as? String {
        case "ready":
            log("el Duo está listo; creando la oferta")
            peerWanted = true
            pattern?.setStatus("Duo conectado, negociando…")
            if capturing { peer.start(captureSize: capture.size) }
        case "answer":
            if let sdp = (m["sdp"] as? [String: Any])?["sdp"] as? String { peer.handleAnswer(sdp) }
        case "ice":
            if let c = m["c"] as? [String: Any] { peer.handleCandidate(c) }
        default:
            break
        }
    }
}

setvbuf(stdout, nil, _IOLBF, 0)
let config = Config.parse()
let app = NSApplication.shared
app.setActivationPolicy(.accessory)
let host = Host(config: config)
host.start()
signal(SIGINT) { _ in exit(0) }
app.run()
