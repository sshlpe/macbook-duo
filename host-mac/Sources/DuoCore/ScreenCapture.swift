import AppKit
import CoreMedia
import ScreenCaptureKit

/// Captura una pantalla (por defecto la principal) con ScreenCaptureKit y entrega cada frame nuevo como CVPixelBuffer NV12,
/// el formato que VideoToolbox codifica sin conversión.
public final class ScreenCapture: NSObject, SCStreamOutput, SCStreamDelegate {
    public var onFrame: ((CVPixelBuffer, Int64) -> Void)?
    /// Audio del sistema (48 kHz, estéreo, float32 no intercalado), sin el de esta app.
    public var onAudio: ((CMSampleBuffer) -> Void)?
    public private(set) var size = CGSize.zero
    /// Cuadros entregados desde el arranque (para las estadísticas: captura vs encode). Se escribe en la cola
    /// de captura y se lee aproximado desde otra; para un contador de diagnóstico basta.
    public private(set) var framesDelivered = 0

    private var stream: SCStream?
    private var config: SCStreamConfiguration?
    private var nativeSize = CGSize.zero // píxeles reales de la pantalla capturada
    /// Divisor de la resolución nativa en uso (1 = Retina completa).
    public private(set) var scale = 1.0
    private let queue = DispatchQueue(label: "duo.capture", qos: .userInteractive)
    private let audioQueue = DispatchQueue(label: "duo.capture.audio", qos: .userInteractive)

    public override init() { super.init() }

    /// Pantalla que se está capturando.
    public private(set) var displayID: CGDirectDisplayID?

    /// `scale` divide la resolución nativa (1 = un píxel de video por píxel de la pantalla).
    public func start(displayID: CGDirectDisplayID? = nil, fps: Int, scale: Double, showsCursor: Bool = true) async throws {
        let content = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
        let wanted = displayID ?? CGMainDisplayID()
        guard let display = content.displays.first(where: { $0.displayID == wanted })
                ?? (displayID == nil ? content.displays.first : nil) else {
            throw NSError(domain: "DuoHost", code: 1, userInfo: [NSLocalizedDescriptionKey: "no está la pantalla \(wanted) para capturar"])
        }
        // Escala real de la pantalla (2 en Retina y en la virtual HiDPI), del modo en uso.
        let backing = CGDisplayCopyDisplayMode(display.displayID).map { Double($0.pixelWidth) / Double(max($0.width, 1)) } ?? 2
        // Ancho y alto pares: el encoder H.264 trabaja con macrobloques y NV12 submuestrea a la mitad.
        let w = Int(Double(display.width) * backing / scale) & ~1
        let h = Int(Double(display.height) * backing / scale) & ~1
        size = CGSize(width: w, height: h)
        nativeSize = CGSize(width: Double(display.width) * backing, height: Double(display.height) * backing)
        self.scale = scale

        let cfg = SCStreamConfiguration()
        cfg.width = w
        cfg.height = h
        cfg.minimumFrameInterval = CMTime(value: 1, timescale: CMTimeScale(fps))
        cfg.pixelFormat = kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange
        cfg.queueDepth = 4
        cfg.showsCursor = showsCursor
        cfg.colorSpaceName = CGColorSpace.sRGB
        cfg.capturesAudio = onAudio != nil
        cfg.sampleRate = 48000
        cfg.channelCount = 2
        cfg.excludesCurrentProcessAudio = true

        // Solo banco de pruebas (bench/): DUO_EXCLUDE_APP=com.apple.Safari deja fuera de la captura al Safari que
        // hace de teléfono en este mismo Mac; si no, el video se filma a sí mismo y la pantalla nunca está quieta.
        let filter: SCContentFilter
        if let bundle = ProcessInfo.processInfo.environment["DUO_EXCLUDE_APP"] {
            let apps = content.applications.filter { $0.bundleIdentifier == bundle }
            filter = SCContentFilter(display: display, excludingApplications: apps, exceptingWindows: [])
        } else {
            filter = SCContentFilter(display: display, excludingWindows: [])
        }
        let stream = SCStream(filter: filter, configuration: cfg, delegate: self)
        try stream.addStreamOutput(self, type: .screen, sampleHandlerQueue: queue)
        if onAudio != nil { try stream.addStreamOutput(self, type: .audio, sampleHandlerQueue: audioQueue) }
        try await stream.startCapture()
        self.stream = stream
        self.config = cfg
        self.displayID = display.displayID
        duoLog("captura: \(w)×\(h) @ \(fps) fps (pantalla \(display.width)×\(display.height) pt, escala \(backing)×)")
    }

    public func stream(_ stream: SCStream, didOutputSampleBuffer sb: CMSampleBuffer, of type: SCStreamOutputType) {
        if type == .audio { if sb.isValid { onAudio?(sb) }; return }
        guard type == .screen, sb.isValid,
              let attachments = CMSampleBufferGetSampleAttachmentsArray(sb, createIfNecessary: false) as? [[SCStreamFrameInfo: Any]],
              let raw = attachments.first?[.status] as? Int,
              SCFrameStatus(rawValue: raw) == .complete,
              let pb = CMSampleBufferGetImageBuffer(sb)
        else { return } // los frames .idle (pantalla sin cambios) no traen imagen

        // PTS de ScreenCaptureKit en el reloj del host (mach), el mismo que usa libwebrtc.
        let pts = CMSampleBufferGetPresentationTimeStamp(sb)
        let ns = pts.isValid ? Int64(CMTimeGetSeconds(pts) * 1e9) : Int64(CACurrentMediaTime() * 1e9)
        framesDelivered += 1
        onFrame?(pb, ns)
    }

    public func stream(_ stream: SCStream, didStopWithError error: Error) {
        duoLog("captura detenida: \(error.localizedDescription)")
    }
}

extension ScreenCapture {
    /// Cambia la resolución del video sin reiniciar la captura (la pantalla del Mac no cambia).
    public func setScale(_ newScale: Double) async throws {
        guard let stream, let cfg = config, newScale != scale else { return }
        let w = Int(nativeSize.width / newScale) & ~1, h = Int(nativeSize.height / newScale) & ~1
        cfg.width = w
        cfg.height = h
        try await stream.updateConfiguration(cfg)
        scale = newScale
        size = CGSize(width: w, height: h)
        duoLog("captura: \(w)×\(h) (detalle \(newScale == 1 ? "completo" : "normal"))")
    }

    /// Detiene la captura (el indicador de grabación de macOS desaparece).
    public func stop() async {
        guard let stream else { return }
        self.stream = nil
        displayID = nil
        try? await stream.stopCapture()
        duoLog("captura detenida")
    }
}
