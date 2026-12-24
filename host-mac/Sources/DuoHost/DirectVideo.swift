import CoreMedia
import DuoCore
import Foundation
import VideoToolbox
import WebRTC

/// Spike WebCodecs (2026-12-19): el video sin la pista de WebRTC.
///
/// Cada cuadro capturado se codifica con VideoToolbox y se manda en trozos por el canal `video` (confiable y en
/// orden). El teléfono lo decodifica con WebCodecs y lo dibuja apenas llega: sin jitter buffer, sin estimación de
/// ancho de banda que se desplome y sin keyframes enormes por cada paquete perdido (el canal los reenvía solo).
///
/// El control de congestión es simple, como Moonlight: bitrate fijo elegido en el teléfono, y si el canal tiene
/// más de ~60 ms de datos sin salir, el cuadro nuevo no se codifica (se salta antes del encoder, así las
/// referencias siguen bien y no hace falta keyframe). La pantalla se pone al día con el cuadro siguiente.
///
/// Formato de cada mensaje: encabezado de 12 bytes (little endian) + trozo del cuadro en Annex B.
///   u32 seq · u16 índice del trozo · u16 total de trozos · u8 flags (1 = keyframe) · 3 bytes en cero
final class DirectVideo {
    static let headerSize = 12
    static let chunkSize = 16 * 1024 // seguro como mensaje de SCTP en cualquier navegador

    private let channel: RTCDataChannel
    private let queue = DispatchQueue(label: "duo.direct", qos: .userInteractive)
    /// Tope pedido por el teléfono, y el bitrate que se le pide al encoder ahora (lo ajusta `adapt`).
    private let maxBps: Int
    private var targetBps: Int
    private let minBps = 1_000_000
    // Para medir a qué ritmo sale de verdad la cola del canal (SCTP frena con la pérdida aunque la red dé más).
    private var enqueued = 0
    private var tick = (t: CACurrentMediaTime(), enq: 0, buf: UInt64(0))
    private var backlogBefore = false
    private var session: VTCompressionSession?
    private var size = (w: 0, h: 0)
    private var seq: UInt32 = 0
    private var forceKey = true
    private var stopped = false
    // Pantalla quieta: se repite el último cuadro para afinarlo (con un solo encode el texto queda borroso) y,
    // después, uno casi vacío cada 100 ms para que el canal no "se enfríe" antes de la próxima ráfaga.
    private var lastPB: CVPixelBuffer?
    private var lastFrameAt = CACurrentMediaTime()
    private var lastRepeatAt = 0.0
    private var lastPts: Int64 = 0
    private var repeats = 0
    private var repeatsSent = 0
    private var timer: DispatchSourceTimer?

    // estadísticas, cada 2 s al log
    private var sent = 0, skipped = 0, bytes = 0, keys = 0
    private var encodeMs: [Double] = []
    private var lastLog = CACurrentMediaTime()

    init(channel: RTCDataChannel, mbps: Double) {
        self.channel = channel
        maxBps = Int(min(max(mbps, 2), 80) * 1_000_000)
        targetBps = maxBps / 2
        duoLog("video directo: hasta \(maxBps / 1_000_000) Mbps, adaptativo")
    }

    /// En la cola de captura.
    func push(_ pb: CVPixelBuffer, ns: Int64) {
        queue.async { [self] in
            if timer == nil { startTimer() }
            lastPB = pb; lastFrameAt = CACurrentMediaTime(); repeats = 0
            encode(pb, ns: ns)
        }
    }

    private func startTimer() {
        let t = DispatchSource.makeTimerSource(queue: queue)
        t.schedule(deadline: .now() + 0.05, repeating: 0.05, leeway: .milliseconds(5))
        t.setEventHandler { [weak self] in self?.refreshIfIdle() }
        t.resume()
        timer = t
    }

    /// 80 ms sin cuadros nuevos: 6 repeticiones seguidas (cada 50 ms) para afinar, luego una cada 100 ms.
    private func refreshIfIdle() {
        guard let pb = lastPB, !stopped else { return }
        let now = CACurrentMediaTime()
        guard now - lastFrameAt >= 0.08 else { return }
        if repeats >= 6 && now - lastRepeatAt < 0.1 { return }
        repeats += 1; repeatsSent += 1; lastRepeatAt = now
        encode(pb, ns: Int64(now * 1e9))
    }

    func requestKeyframe() { queue.async { [self] in forceKey = true } }

    func stop() {
        queue.async { [self] in
            stopped = true
            timer?.cancel(); timer = nil
            lastPB = nil
            if let s = session { VTCompressionSessionInvalidate(s) }
            session = nil
        }
    }

    private func encode(_ pb: CVPixelBuffer, ns: Int64) {
        guard !stopped, channel.readyState == .open else { return }
        adapt()
        // Contrapresión: más de ~50 ms de datos (al ritmo actual) esperando salir → este cuadro no se codifica.
        let limit = UInt64(max(targetBps / 8 * 50 / 1000, 24 * 1024))
        if channel.bufferedAmount > limit { skipped += 1; logIfDue(); return }

        let w = CVPixelBufferGetWidth(pb), h = CVPixelBufferGetHeight(pb)
        if session == nil || size != (w, h) {
            if let s = session { VTCompressionSessionInvalidate(s) }
            session = makeSession(w: w, h: h)
            size = (w, h)
            forceKey = true
        }
        guard let s = session else { return }

        let props: CFDictionary? = forceKey ? [kVTEncodeFrameOptionKey_ForceKeyFrame: kCFBooleanTrue!] as CFDictionary : nil
        forceKey = false
        let ns = max(ns, lastPts + 1_000_000) // creciente aunque mezcle tiempos de captura y de repetición
        lastPts = ns
        let pts = CMTime(value: ns / 1000, timescale: 1_000_000)
        let t0 = CACurrentMediaTime()
        let st = VTCompressionSessionEncodeFrame(s, imageBuffer: pb, presentationTimeStamp: pts, duration: .invalid,
                                                 frameProperties: props, infoFlagsOut: nil) { [weak self] status, _, sample in
            guard let self, status == noErr, let sample else { return }
            // El callback llega en un hilo de VideoToolbox; el envío y las cuentas, en la cola propia.
            let ms = (CACurrentMediaTime() - t0) * 1000
            guard let (data, key) = AnnexB.from(sample) else { return }
            self.queue.async { self.send(data, key: key, encodeMs: ms) }
        }
        if st != noErr { duoLog("video directo: encode falló (\(st))"); forceKey = true }
    }

    /// Control de tasa, cada 200 ms. Si la cola del canal crece, lo que salió en ese rato es la capacidad real:
    /// el objetivo baja al 80 % de eso. Si la cola está vacía, sube un 6 % (≈ +35 %/s) hasta el tope.
    private func adapt() {
        let now = CACurrentMediaTime(), dt = now - tick.t
        guard dt >= 0.2 else { return }
        let buf = channel.bufferedAmount
        let drained = Double(enqueued - tick.enq) - (Double(buf) - Double(tick.buf))
        let rate = max(drained, 0) * 8 / dt
        let backlog = Double(buf) * 8 / Double(targetBps) // segundos de cola al ritmo actual
        var next = targetBps
        // Solo con cola en dos mediciones seguidas: un keyframe solo la llena un instante y en ese rato sale poco,
        // lo que se leía como red lenta (bajaba a 1,4 Mbps al conectar; teléfono, 2026-12-20).
        // Sube solo si de verdad se está usando lo que hay (como la validación de cwnd de TCP, RFC 7661): con la
        // pantalla quieta sale ~0,2 Mbps y la cola vacía no prueba nada; antes el objetivo volvía al tope en ~10 s
        // y la primera ráfaga (scroll, ventana nueva) salía a 19 Mbps contra un celular que daba ~2: cola de 90 KB
        // en el Mac, más la que se forma en la red, y la ida y vuelta subía a 200–470 ms (celular, 2026-12-20).
        let appLimited = rate < Double(targetBps) * 0.5
        if backlog > 0.03 && backlogBefore { next = min(targetBps, Int(rate * 0.8)) }
        else if backlog < 0.01 && !appLimited { next = Int(Double(targetBps) * 1.06) }
        next = min(max(next, minBps), maxBps)
        if abs(next - targetBps) * 20 > targetBps, let s = session { // cambios de más de 5 %
            VTSessionSetProperty(s, key: kVTCompressionPropertyKey_AverageBitRate, value: next as CFNumber)
            VTSessionSetProperty(s, key: kVTCompressionPropertyKey_DataRateLimits, value: Self.burstLimit(next))
        }
        if abs(next - targetBps) * 20 > targetBps { targetBps = next }
        tick = (now, enqueued, buf)
        backlogBefore = backlog > 0.03
    }

    private func send(_ data: Data, key: Bool, encodeMs ms: Double) {
        guard !stopped else { return }
        seq &+= 1
        let count = max(1, (data.count + Self.chunkSize - 1) / Self.chunkSize)
        data.withUnsafeBytes { (raw: UnsafeRawBufferPointer) in
            for i in 0..<count {
                let start = i * Self.chunkSize, end = min(start + Self.chunkSize, data.count)
                var msg = Data(capacity: Self.headerSize + end - start)
                withUnsafeBytes(of: seq.littleEndian) { msg.append(contentsOf: $0) }
                withUnsafeBytes(of: UInt16(i).littleEndian) { msg.append(contentsOf: $0) }
                withUnsafeBytes(of: UInt16(count).littleEndian) { msg.append(contentsOf: $0) }
                msg.append(contentsOf: [key ? 1 : 0, 0, 0, 0])
                msg.append(contentsOf: raw[start..<end])
                channel.sendData(RTCDataBuffer(data: msg, isBinary: true))
                enqueued += msg.count
            }
        }
        sent += 1; bytes += data.count; if key { keys += 1 }
        encodeMs.append(ms)
        logIfDue()
    }

    private func logIfDue() {
        let now = CACurrentMediaTime()
        guard now - lastLog >= 2 else { return }
        let dt = now - lastLog
        let sorted = encodeMs.sorted()
        let p50 = sorted.isEmpty ? 0 : sorted[sorted.count / 2]
        if sent + skipped > 0 {
            let unusual = skipped > 0 || channel.bufferedAmount > 32 * 1024
            duoLogPeriodic("directo", unusual: unusual, String(format: "directo: %.0f fps · objetivo %.1f · %.1f Mbps · encode %.1f ms · %d saltados por red · %d repeticiones%@ · cola %d KB",
                          Double(sent) / dt, Double(targetBps) / 1e6, Double(bytes) * 8 / dt / 1e6, p50, skipped, repeatsSent,
                          keys > 0 ? " · \(keys) keyframes" : "", Int(channel.bufferedAmount / 1024)))
        }
        sent = 0; skipped = 0; repeatsSent = 0; bytes = 0; keys = 0; encodeMs.removeAll(keepingCapacity: true)
        lastLog = now
    }

    /// Encoder normal por hardware. El modo de baja latencia de VideoToolbox (EnableLowLatencyRateControl) se
    /// probó en el banco el 2026-12-20: encode 10,8 ms contra 7,8 y sin mejora de punta a punta, con o sin
    /// ExpectedFrameRate (sin él, además, baja a 17–43 fps). No vale la pena.
    static let spec: [CFString: Any] = [kVTVideoEncoderSpecification_RequireHardwareAcceleratedVideoEncoder: true]

    /// Tope de ráfaga: 1,5 veces el objetivo en ventanas de 100 ms (mínimo 64 KB). El encoder no lo cumple exacto,
    /// pero deja los keyframes en cerca de la mitad (1120 → 624 KB a 11 Mbps con la pantalla llena de texto).
    private static func burstLimit(_ bps: Int) -> CFArray {
        [NSNumber(value: max(bps / 80 * 3 / 2, 64 * 1024)), NSNumber(value: 0.1)] as CFArray
    }

    private func makeSession(w: Int, h: Int) -> VTCompressionSession? {
        var s: VTCompressionSession?
        let st = VTCompressionSessionCreate(allocator: nil, width: Int32(w), height: Int32(h), codecType: kCMVideoCodecType_H264,
                                            encoderSpecification: Self.spec as CFDictionary,
                                            imageBufferAttributes: nil, compressedDataAllocator: nil,
                                            outputCallback: nil, refcon: nil, compressionSessionOut: &s)
        guard st == noErr, let s else { duoLog("video directo: no se pudo crear el encoder (\(st))"); return nil }
        func set(_ k: CFString, _ v: Any) {
            let r = VTSessionSetProperty(s, key: k, value: v as CFTypeRef)
            if r != noErr { duoLog("video directo: \(k) rechazado (\(r))") }
        }
        set(kVTCompressionPropertyKey_RealTime, kCFBooleanTrue!)
        // Constrained High (sin cuadros B declarado en el SPS): con High a secas el decoder de Safari retiene ~19
        // cuadros por si hay que reordenar, 320 ms medidos en el banco (2026-12-20).
        set(kVTCompressionPropertyKey_ProfileLevel, kVTProfileLevel_H264_ConstrainedHigh_AutoLevel)
        set(kVTCompressionPropertyKey_AllowFrameReordering, kCFBooleanFalse!)
        // Sin keyframes periódicos: el canal es confiable, así que solo hacen falta al empezar y cuando el teléfono
        // los pide. Uno por minuto metía ~300 KB de golpe con la pantalla quieta (cortes del 2026-12-24).
        // Ojo: con 0 en MaxKeyFrameInterval el encoder elige cuándo; "nunca" es un número enorme.
        set(kVTCompressionPropertyKey_MaxKeyFrameInterval, Int(Int32.max))
        set(kVTCompressionPropertyKey_AverageBitRate, targetBps)
        set(kVTCompressionPropertyKey_DataRateLimits, Self.burstLimit(targetBps))
        set(kVTCompressionPropertyKey_ExpectedFrameRate, 60) // necesario para el control de tasa (ver LowLatencyEncoder)
        VTCompressionSessionPrepareToEncodeFrames(s)
        duoLog("video directo: encoder \(w)×\(h)")
        return s
    }
}

/// Salida de VideoToolbox (AVCC: largo + NAL) a Annex B (código de inicio + NAL), con SPS/PPS en cada keyframe:
/// el formato que esperan WebRTC y WebCodecs sin `description`.
enum AnnexB {
    private static let startCode: [UInt8] = [0, 0, 0, 1]

    static func from(_ sample: CMSampleBuffer) -> (Data, Bool)? {
        guard let block = CMSampleBufferGetDataBuffer(sample), let format = CMSampleBufferGetFormatDescription(sample) else { return nil }
        let attachments = CMSampleBufferGetSampleAttachmentsArray(sample, createIfNecessary: false) as? [[CFString: Any]]
        let isKey = !(attachments?.first?[kCMSampleAttachmentKey_NotSync] as? Bool ?? false)

        var out = Data()
        var count = 0
        var nalHeaderLength: Int32 = 4
        CMVideoFormatDescriptionGetH264ParameterSetAtIndex(format, parameterSetIndex: 0, parameterSetPointerOut: nil,
                                                           parameterSetSizeOut: nil, parameterSetCountOut: &count,
                                                           nalUnitHeaderLengthOut: &nalHeaderLength)
        if isKey {
            for i in 0..<count {
                var ptr: UnsafePointer<UInt8>?
                var size = 0
                if CMVideoFormatDescriptionGetH264ParameterSetAtIndex(format, parameterSetIndex: i, parameterSetPointerOut: &ptr,
                                                                      parameterSetSizeOut: &size, parameterSetCountOut: nil,
                                                                      nalUnitHeaderLengthOut: nil) == noErr, let ptr {
                    out.append(contentsOf: startCode)
                    out.append(ptr, count: size)
                }
            }
        }

        var total = 0
        var raw: UnsafeMutablePointer<CChar>?
        guard CMBlockBufferGetDataPointer(block, atOffset: 0, lengthAtOffsetOut: nil, totalLengthOut: &total, dataPointerOut: &raw) == noErr,
              let raw else { return nil }
        let hl = Int(nalHeaderLength)
        raw.withMemoryRebound(to: UInt8.self, capacity: total) { p in
            var i = 0
            while i + hl <= total {
                var len = 0
                for b in 0..<hl { len = (len << 8) | Int(p[i + b]) }
                i += hl
                guard len > 0, i + len <= total else { break }
                out.append(contentsOf: startCode)
                out.append(p + i, count: len)
                i += len
            }
        }
        return (out, isKey)
    }
}
