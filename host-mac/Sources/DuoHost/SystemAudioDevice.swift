import CoreMedia
import DuoCore
import Foundation
import WebRTC
import WebRTCAudioShim

/// "Micrófono" de WebRTC que en realidad es el audio del sistema: ScreenCaptureKit lo entrega en float32
/// no intercalado y aquí se pasa a PCM de 16 bits intercalado, que es lo que consume el ADM de WebRTC
/// (luego Opus). No reproduce nada: el Host no recibe audio del teléfono.
final class SystemAudioDevice: NSObject, RTCAudioDevice {
    static let rate = 48000.0
    static let channels = 2

    /// El teléfono pidió sonido (audio.set). Sin eso no se entrega nada y Opus manda silencio (DTX, ~0 kbps).
    var enabled: Bool {
        get { lock.withLock { _enabled } }
        set { lock.withLock { _enabled = newValue } }
    }
    private var _enabled = false
    private let lock = NSLock()

    private var delegate: RTCAudioDeviceDelegate?
    private var pcm: [Int16] = []
    private var sampleTime = 0.0
    // Diagnóstico, cada 2 s al log mientras hay sonido: ritmo con que ScreenCaptureKit entrega el audio.
    private var diag = (t: CACurrentMediaTime(), calls: 0, frames: 0, maxGap: 0.0, last: 0.0, peak: Int16(0))

    private(set) var isInitialized = false
    private(set) var isPlayoutInitialized = false
    private(set) var isPlaying = false
    private(set) var isRecordingInitialized = false
    private(set) var isRecording = false

    var deviceInputSampleRate: Double { Self.rate }
    var inputIOBufferDuration: TimeInterval { 0.01 }
    var inputNumberOfChannels: Int { Self.channels }
    var inputLatency: TimeInterval { 0 }
    var deviceOutputSampleRate: Double { Self.rate }
    var outputIOBufferDuration: TimeInterval { 0.01 }
    var outputNumberOfChannels: Int { Self.channels }
    var outputLatency: TimeInterval { 0 }

    func initialize(with delegate: RTCAudioDeviceDelegate) -> Bool {
        self.delegate = delegate
        isInitialized = true
        return true
    }

    func terminateDevice() -> Bool {
        isRecording = false; isPlaying = false; isInitialized = false
        delegate = nil
        return true
    }

    func initializePlayout() -> Bool { isPlayoutInitialized = true; return true }
    func startPlayout() -> Bool { isPlaying = true; return true }
    func stopPlayout() -> Bool { isPlaying = false; return true }
    func initializeRecording() -> Bool { isRecordingInitialized = true; return true }
    func startRecording() -> Bool { isRecording = true; duoLog("audio: WebRTC empezó a enviar"); return true }
    func stopRecording() -> Bool { isRecording = false; return true }

    /// Desde la cola de audio de ScreenCaptureKit.
    func push(_ sb: CMSampleBuffer) {
        guard isRecording, enabled, let delegate,
              let fmt = CMSampleBufferGetFormatDescription(sb),
              let asbd = CMAudioFormatDescriptionGetStreamBasicDescription(fmt)?.pointee,
              asbd.mFormatID == kAudioFormatLinearPCM, asbd.mFormatFlags & kAudioFormatFlagIsFloat != 0,
              asbd.mBitsPerChannel == 32, Int(asbd.mSampleRate) == Int(Self.rate) else { return }
        let frames = CMSampleBufferGetNumSamples(sb)
        guard frames > 0 else { return }
        let now = CACurrentMediaTime()
        if diag.last > 0 { diag.maxGap = max(diag.maxGap, now - diag.last) }
        diag.last = now; diag.calls += 1; diag.frames += frames
        if now - diag.t >= 2 {
            let dt = now - diag.t
            duoLog(String(format: "audio captura: %.0f entregas/s · %.0f muestras/s (debería ~48000) · %.0f por entrega · hueco máx %.0f ms · pico %.0f %%",
                          Double(diag.calls) / dt, Double(diag.frames) / dt, Double(diag.frames) / Double(max(diag.calls, 1)), diag.maxGap * 1000,
                          Double(diag.peak) / 327.67))
            diag = (now, 0, 0, 0, now, 0)
        }

        var blockBuffer: CMBlockBuffer?
        var sizeNeeded = 0
        CMSampleBufferGetAudioBufferListWithRetainedBlockBuffer(sb, bufferListSizeNeededOut: &sizeNeeded, bufferListOut: nil,
            bufferListSize: 0, blockBufferAllocator: nil, blockBufferMemoryAllocator: nil, flags: 0, blockBufferOut: nil)
        let raw = UnsafeMutableRawPointer.allocate(byteCount: sizeNeeded, alignment: MemoryLayout<AudioBufferList>.alignment)
        defer { raw.deallocate() }
        let abl = raw.assumingMemoryBound(to: AudioBufferList.self)
        guard CMSampleBufferGetAudioBufferListWithRetainedBlockBuffer(sb, bufferListSizeNeededOut: nil, bufferListOut: abl,
            bufferListSize: sizeNeeded, blockBufferAllocator: nil, blockBufferMemoryAllocator: nil,
            flags: kCMSampleBufferFlag_AudioBufferList_Assure16ByteAlignment, blockBufferOut: &blockBuffer) == noErr else { return }

        // float32 (no intercalado: un buffer por canal; o intercalado: uno solo) → int16 intercalado estéreo.
        let list = UnsafeMutableAudioBufferListPointer(abl)
        let nonInterleaved = asbd.mFormatFlags & kAudioFormatFlagIsNonInterleaved != 0
        let ch = Self.channels
        if pcm.count < frames * ch { pcm = [Int16](repeating: 0, count: frames * ch) }
        func s16(_ v: Float) -> Int16 { Int16(max(-1, min(1, v)) * 32767) }
        if nonInterleaved {
            for c in 0..<ch {
                guard let p = list[min(c, list.count - 1)].mData?.assumingMemoryBound(to: Float.self) else { return }
                for i in 0..<frames { pcm[i * ch + c] = s16(p[i]) }
            }
        } else {
            let srcCh = Int(asbd.mChannelsPerFrame)
            guard let p = list[0].mData?.assumingMemoryBound(to: Float.self), srcCh > 0 else { return }
            for i in 0..<frames { for c in 0..<ch { pcm[i * ch + c] = s16(p[i * srcCh + min(c, srcCh - 1)]) } }
        }

        var peak: Int16 = 0
        for i in 0..<frames * ch { peak = max(peak, pcm[i] == .min ? .max : abs(pcm[i])) }
        diag.peak = max(diag.peak, peak)

        // En trozos de 10 ms (inputIOBufferDuration): ScreenCaptureKit entrega 20 ms (960 muestras) y el ADM de
        // WebRTC se quedaba solo con los primeros 10 ms de cada entrega. Salían 25 paquetes/s en vez de 50, sin
        // ninguno perdido en la red, y el teléfono inventaba la mitad del sonido (cortes, ruido, aceleración).
        let chunk = Int(Self.rate * inputIOBufferDuration)
        pcm.withUnsafeMutableBytes { bytes in
            var off = 0
            while off < frames {
                let n = min(chunk, frames - off)
                var out = AudioBufferList(mNumberBuffers: 1, mBuffers: AudioBuffer(
                    mNumberChannels: UInt32(ch), mDataByteSize: UInt32(n * ch * 2), mData: bytes.baseAddress! + off * ch * 2))
                var flags = AudioUnitRenderActionFlags()
                var ts = AudioTimeStamp()
                ts.mSampleTime = sampleTime
                ts.mFlags = .sampleTimeValid
                _ = delegate.deliverRecordedData(&flags, &ts, 1, UInt32(n), &out, nil, nil)
                sampleTime += Double(n)
                off += n
            }
        }
    }
}
