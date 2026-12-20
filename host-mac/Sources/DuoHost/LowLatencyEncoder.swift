import CoreMedia
import DuoCore
import Foundation
import VideoToolbox
import WebRTC

/// Encoder H.264 propio con el modo de baja latencia de VideoToolbox (el de FaceTime:
/// `kVTVideoEncoderSpecification_EnableLowLatencyRateControl`, macOS 11.3+).
///
/// Por qué: el encoder H.264 que trae WebRTC usa VideoToolbox en modo normal, que retiene cuadros dentro del
/// encoder: medido, 12–13 ms por cuadro, siempre, aunque el hardware tarda bastante menos. El modo de baja
/// latencia entrega cada cuadro apenas está, y su control de tasa reparte los bits para que un cambio de
/// pantalla completa no salga como un cuadro enorme (las ráfagas que trababan la red).
///
/// Apagado por defecto (2026-12-19): en las pruebas con Mission Control produjo cuadros más grandes que el de
/// WebRTC y una vez desplomó el ancho de banda (~26 s pegado), y su encode no fue más rápido (~11 vs 12–13 ms).
/// Para probarlo: `defaults write io.github.sshlpe.tinybook encoder lowlatency`. Se lee al crear cada sesión.
final class LowLatencyEncoderFactory: NSObject, RTCVideoEncoderFactory {
    private let fallback = RTCDefaultVideoEncoderFactory()

    static var enabled: Bool { UserDefaults.standard.string(forKey: "encoder") == "lowlatency" }

    func supportedCodecs() -> [RTCVideoCodecInfo] { fallback.supportedCodecs() }

    func createEncoder(_ info: RTCVideoCodecInfo) -> RTCVideoEncoder? {
        guard Self.enabled, info.name == kRTCVideoCodecH264Name else {
            duoLog("encoder: el de WebRTC (\(info.name))")
            return fallback.createEncoder(info)
        }
        return LowLatencyH264Encoder(profileLevelId: info.parameters["profile-level-id"] ?? "")
    }
}

final class LowLatencyH264Encoder: NSObject, RTCVideoEncoder {
    private let profile: CFString
    private var session: VTCompressionSession?
    private var sessionSize = (w: 0, h: 0)
    private var callback: RTCVideoEncoderCallback?
    private var bitrateBps = 4_000_000
    private var framerate = 60
    private var lowLatency = false
    private var loggedBadBuffer = false
    /// Diagnóstico: tiempo real dentro de VideoToolbox (entrar el cuadro → salir comprimido), y tamaño de los
    /// cuadros. Se registra cada 5 s con movimiento.
    private let statsLock = NSLock()
    private var vtMs: [Double] = []
    private var bytes: [Int] = []
    private var lastStats = Date()

    init(profileLevelId: String) {
        // Constrained High (64…) o Constrained Baseline (42…): los dos que admite el modo de baja latencia.
        profile = profileLevelId.lowercased().hasPrefix("42")
            ? kVTProfileLevel_H264_ConstrainedBaseline_AutoLevel
            : kVTProfileLevel_H264_ConstrainedHigh_AutoLevel
        super.init()
    }

    deinit { destroySession() }

    // MARK: RTCVideoEncoder

    func setCallback(_ callback: RTCVideoEncoderCallback?) { self.callback = callback }

    func startEncode(with settings: RTCVideoEncoderSettings, numberOfCores: Int32) -> Int {
        if settings.startBitrate > 0 { bitrateBps = Int(settings.startBitrate) * 1000 }
        if settings.maxFramerate > 0 { framerate = Int(settings.maxFramerate) }
        // La sesión se crea con el primer cuadro: su tamaño real manda (la captura cambia con la pantalla).
        return 0
    }

    func release() -> Int { destroySession(); return 0 }

    func encode(_ frame: RTCVideoFrame, codecSpecificInfo info: RTCCodecSpecificInfo?, frameTypes: [NSNumber]) -> Int {
        guard let rtcBuffer = frame.buffer as? RTCCVPixelBuffer else {
            if !loggedBadBuffer { loggedBadBuffer = true; duoLog("encoder baja latencia: el cuadro no trae CVPixelBuffer") }
            return -1
        }
        let pb = rtcBuffer.pixelBuffer
        let w = CVPixelBufferGetWidth(pb), h = CVPixelBufferGetHeight(pb)
        if session == nil || sessionSize != (w, h) {
            destroySession()
            guard createSession(width: w, height: h) else { return -1 }
        }
        guard let session else { return -1 }

        let forceKey = frameTypes.contains { $0.uintValue == RTCFrameType.videoFrameKey.rawValue }
        let props = forceKey ? [kVTEncodeFrameOptionKey_ForceKeyFrame: kCFBooleanTrue] as CFDictionary : nil
        let pts = CMTime(value: frame.timeStampNs, timescale: 1_000_000_000)
        let rtpTimestamp = UInt32(bitPattern: frame.timeStamp)
        let captureMs = frame.timeStampNs / 1_000_000
        let rotation = frame.rotation
        let start = Int64(Date().timeIntervalSince1970 * 1000)
        let t0 = CACurrentMediaTime()

        let status = VTCompressionSessionEncodeFrame(session, imageBuffer: pb, presentationTimeStamp: pts, duration: .invalid,
                                                     frameProperties: props, infoFlagsOut: nil) { [weak self] status, _, sample in
            guard let self, status == noErr, let sample else {
                if status != noErr { duoLog("encoder baja latencia: error \(status)") }
                return
            }
            self.deliver(sample, width: w, height: h, rtpTimestamp: rtpTimestamp, captureMs: captureMs, rotation: rotation, startMs: start)
            self.record(ms: (CACurrentMediaTime() - t0) * 1000, size: CMSampleBufferGetTotalSampleSize(sample))
        }
        if status != noErr {
            duoLog("encoder baja latencia: no se pudo encodar (\(status)); se rehace la sesión")
            destroySession()
            return -1
        }
        return 0
    }

    func setBitrate(_ bitrateKbit: UInt32, framerate: UInt32) -> Int32 {
        bitrateBps = Int(bitrateKbit) * 1000
        if framerate > 0 { self.framerate = Int(framerate) }
        if let session { applyRate(session) }
        return 0
    }

    func implementationName() -> String { lowLatency ? "VideoToolbox baja latencia" : "VideoToolbox" }

    // Sin escalado por QP: la resolución se mantiene (maintainResolution) y el QP no se calcula.
    func scalingSettings() -> RTCVideoEncoderQpThresholds? { nil }
    var resolutionAlignment: Int { 2 }
    var applyAlignmentToAllSimulcastLayers: Bool { false }
    var supportsNativeHandle: Bool { true }

    private func record(ms: Double, size: Int) {
        statsLock.lock(); defer { statsLock.unlock() }
        vtMs.append(ms); bytes.append(size)
        guard Date().timeIntervalSince(lastStats) >= 5 else { return }
        lastStats = Date()
        let v = vtMs.sorted(), b = bytes.sorted()
        vtMs.removeAll(); bytes.removeAll()
        guard v.count >= 25 else { return } // pantalla casi quieta: nada que medir
        func p(_ a: [Double], _ q: Double) -> Double { a[min(a.count - 1, Int(Double(a.count) * q))] }
        duoLog(String(format: "encoder VT: %.1f ms p50 · %.1f ms p90 · cuadro %d KB p50 · %d KB máx · %d cuadros",
                      p(v, 0.5), p(v, 0.9), b[b.count / 2] / 1024, b.last! / 1024, v.count))
    }

    // MARK: sesión

    private func createSession(width: Int, height: Int) -> Bool {
        var s: VTCompressionSession?
        // Primero con baja latencia; si este Mac no la ofrece, el modo normal en tiempo real.
        for low in [true, false] {
            let spec: [CFString: Any] = low ? [kVTVideoEncoderSpecification_EnableLowLatencyRateControl: true] : [:]
            let st = VTCompressionSessionCreate(allocator: nil, width: Int32(width), height: Int32(height),
                                                codecType: kCMVideoCodecType_H264, encoderSpecification: spec as CFDictionary,
                                                imageBufferAttributes: nil, compressedDataAllocator: nil,
                                                outputCallback: nil, refcon: nil, compressionSessionOut: &s)
            if st == noErr, s != nil { lowLatency = low; break }
            duoLog("encoder: VideoToolbox\(low ? " baja latencia" : "") no disponible (\(st))")
        }
        guard let s else { return false }
        func set(_ k: CFString, _ v: Any) {
            let st = VTSessionSetProperty(s, key: k, value: v as CFTypeRef)
            if st != noErr { duoLog("encoder: \(k) rechazado (\(st))") }
        }
        set(kVTCompressionPropertyKey_RealTime, kCFBooleanTrue!)
        set(kVTCompressionPropertyKey_ProfileLevel, profile)
        set(kVTCompressionPropertyKey_AllowFrameReordering, kCFBooleanFalse!) // sin cuadros B: cada cuadro sale solo
        // Keyframes solo cuando el teléfono los pide (pérdida, conexión nueva): uno periódico es un cuadro enorme.
        set(kVTCompressionPropertyKey_MaxKeyFrameInterval, 3600)
        set(kVTCompressionPropertyKey_MaxKeyFrameIntervalDuration, 60)
        applyRate(s)
        VTCompressionSessionPrepareToEncodeFrames(s)
        session = s
        sessionSize = (width, height)
        duoLog("encoder: \(implementationName()) \(width)×\(height), \(bitrateBps / 1000) kbps")
        return true
    }

    /// ExpectedFrameRate es necesario: sin él el control de tasa se desarma (cuadros vacíos y uno enorme por
    /// segundo; WebRTC lo leyó como congestión y bajó a 0,4 Mbps). Probado el 2026-12-19.
    private func applyRate(_ s: VTCompressionSession) {
        VTSessionSetProperty(s, key: kVTCompressionPropertyKey_AverageBitRate, value: bitrateBps as CFNumber)
        VTSessionSetProperty(s, key: kVTCompressionPropertyKey_ExpectedFrameRate, value: framerate as CFNumber)
    }

    private func destroySession() {
        guard let s = session else { return }
        VTCompressionSessionCompleteFrames(s, untilPresentationTimeStamp: .invalid)
        VTCompressionSessionInvalidate(s)
        session = nil
    }

    // MARK: salida: AVCC (largo + NAL) → Annex B (código de inicio + NAL), con SPS/PPS en cada keyframe

    private static let startCode: [UInt8] = [0, 0, 0, 1]

    private func deliver(_ sample: CMSampleBuffer, width: Int, height: Int, rtpTimestamp: UInt32, captureMs: Int64,
                         rotation: RTCVideoRotation, startMs: Int64) {
        guard let callback, let block = CMSampleBufferGetDataBuffer(sample),
              let format = CMSampleBufferGetFormatDescription(sample) else { return }
        let attachments = CMSampleBufferGetSampleAttachmentsArray(sample, createIfNecessary: false) as? [[CFString: Any]]
        let isKey = !(attachments?.first?[kCMSampleAttachmentKey_NotSync] as? Bool ?? false)

        var out = Data()
        var nalHeaderLength: Int32 = 4
        if isKey {
            var count = 0
            CMVideoFormatDescriptionGetH264ParameterSetAtIndex(format, parameterSetIndex: 0, parameterSetPointerOut: nil,
                                                               parameterSetSizeOut: nil, parameterSetCountOut: &count,
                                                               nalUnitHeaderLengthOut: &nalHeaderLength)
            for i in 0..<count {
                var ptr: UnsafePointer<UInt8>?
                var size = 0
                if CMVideoFormatDescriptionGetH264ParameterSetAtIndex(format, parameterSetIndex: i, parameterSetPointerOut: &ptr,
                                                                      parameterSetSizeOut: &size, parameterSetCountOut: nil,
                                                                      nalUnitHeaderLengthOut: nil) == noErr, let ptr {
                    out.append(contentsOf: Self.startCode)
                    out.append(ptr, count: size)
                }
            }
        } else {
            CMVideoFormatDescriptionGetH264ParameterSetAtIndex(format, parameterSetIndex: 0, parameterSetPointerOut: nil,
                                                               parameterSetSizeOut: nil, parameterSetCountOut: nil,
                                                               nalUnitHeaderLengthOut: &nalHeaderLength)
        }

        var total = 0
        var raw: UnsafeMutablePointer<CChar>?
        guard CMBlockBufferGetDataPointer(block, atOffset: 0, lengthAtOffsetOut: nil, totalLengthOut: &total, dataPointerOut: &raw) == noErr,
              let raw else { return }
        let hl = Int(nalHeaderLength)
        raw.withMemoryRebound(to: UInt8.self, capacity: total) { p in
            var i = 0
            while i + hl <= total {
                var len = 0
                for b in 0..<hl { len = (len << 8) | Int(p[i + b]) }
                i += hl
                guard len > 0, i + len <= total else { break }
                out.append(contentsOf: Self.startCode)
                out.append(p + i, count: len)
                i += len
            }
        }

        let image = RTCEncodedImage()
        image.buffer = out
        image.encodedWidth = Int32(width)
        image.encodedHeight = Int32(height)
        image.timeStamp = rtpTimestamp
        image.captureTimeMs = captureMs
        image.encodeStartMs = startMs
        image.encodeFinishMs = Int64(Date().timeIntervalSince1970 * 1000)
        image.frameType = isKey ? .videoFrameKey : .videoFrameDelta
        image.rotation = rotation
        image.qp = NSNumber(value: -1) // no se calcula (sin escalado por QP)
        image.contentType = .screenshare
        let info = RTCCodecSpecificInfoH264()
        info.packetizationMode = .nonInterleaved
        _ = callback(image, info)
    }
}
