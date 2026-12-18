import Foundation
import WebRTC
import DuoCore

/// Una conexión WebRTC con el Duo: un transceiver de video solo-envío y el DataChannel `input` (id 0, negociado).
/// Habla el mismo protocolo que `spikes/latencia/public/mac.html`, así el receptor no cambia.
final class Peer: NSObject, RTCPeerConnectionDelegate, RTCDataChannelDelegate {
    var sendSignal: (([String: Any]) -> Void)?
    var onPing: ((Int) -> Void)?
    var onReset: (() -> Void)?
    var onState: ((String) -> Void)?

    private let config: Config
    private let factory: RTCPeerConnectionFactory
    private let track: RTCVideoTrack
    private var pc: RTCPeerConnection?
    private var dc: RTCDataChannel?
    private var transceiver: RTCRtpTransceiver?
    private var iceQueue: [RTCIceCandidate] = []
    private var statsTimer: Timer?
    private var captureSize = CGSize.zero

    init(config: Config, factory: RTCPeerConnectionFactory, track: RTCVideoTrack) {
        self.config = config
        self.factory = factory
        self.track = track
    }

    func start(captureSize: CGSize) {
        self.captureSize = captureSize
        close()
        iceQueue = []

        let rtc = RTCConfiguration()
        rtc.sdpSemantics = .unifiedPlan
        rtc.iceServers = [RTCIceServer(urlStrings: ["stun:stun.cloudflare.com:3478"])]
        rtc.continualGatheringPolicy = .gatherContinually
        let constraints = RTCMediaConstraints(mandatoryConstraints: nil, optionalConstraints: nil)
        guard let pc = factory.peerConnection(with: rtc, constraints: constraints, delegate: self) else {
            log("no se pudo crear la RTCPeerConnection"); return
        }
        self.pc = pc

        let dcConf = RTCDataChannelConfiguration()
        dcConf.isNegotiated = true
        dcConf.channelId = 0
        dc = pc.dataChannel(forLabel: "input", configuration: dcConf)
        dc?.delegate = self

        let tinit = RTCRtpTransceiverInit()
        tinit.direction = .sendOnly
        tinit.streamIds = ["duo"]
        transceiver = pc.addTransceiver(with: track, init: tinit)
        preferH264()

        pc.offer(for: constraints) { [weak self] sdp, err in
            guard let self, let sdp, err == nil else { log("createOffer: \(err?.localizedDescription ?? "?")"); return }
            pc.setLocalDescription(sdp) { err in
                if let err { log("setLocalDescription: \(err.localizedDescription)"); return }
                DispatchQueue.main.async {
                    self.sendSignal?([
                        "t": "offer",
                        "sdp": ["type": "offer", "sdp": sdp.sdp],
                        "cfg": [
                            "sender": "DuoHost (Swift, ScreenCaptureKit + libwebrtc M159)",
                            "codec": "h264", "mbps": self.config.mbps, "fps": self.config.fps,
                            "load": self.config.load.rawValue, "level": self.config.level, "scale": self.config.scale,
                            "capture": ["width": Int(self.captureSize.width), "height": Int(self.captureSize.height)],
                        ],
                    ])
                }
            }
        }
    }

    func close() {
        statsTimer?.invalidate()
        statsTimer = nil
        dc?.close()
        pc?.close()
        dc = nil
        pc = nil
        transceiver = nil
    }

    // MARK: señalización entrante

    func handleAnswer(_ sdp: String) {
        guard let pc else { return }
        let desc = RTCSessionDescription(type: .answer, sdp: mungeAnswer(sdp))
        pc.setRemoteDescription(desc) { [weak self] err in
            if let err { log("setRemoteDescription: \(err.localizedDescription)"); return }
            DispatchQueue.main.async {
                guard let self else { return }
                for c in self.iceQueue { pc.add(c) { _ in } }
                self.iceQueue = []
            }
        }
    }

    func handleCandidate(_ c: [String: Any]) {
        guard let pc, let cand = c["candidate"] as? String, !cand.isEmpty else { return }
        let ice = RTCIceCandidate(sdp: cand, sdpMLineIndex: Int32(c["sdpMLineIndex"] as? Int ?? 0), sdpMid: c["sdpMid"] as? String)
        if pc.remoteDescription == nil { iceQueue.append(ice) } else { pc.add(ice) { _ in } }
    }

    // MARK: SDP

    private func preferH264() {
        guard let transceiver else { return }
        let caps = factory.rtpSenderCapabilities(forKind: kRTCMediaStreamTrackKindVideo).codecs
        // H.264 primero, con perfil High antes que Baseline: comprime mejor el texto con el mismo bitrate.
        let h264 = caps.filter { $0.mimeType.lowercased() == "video/h264" }
            .sorted { ($0.parameters["profile-level-id"] ?? "").hasPrefix("64") && !($1.parameters["profile-level-id"] ?? "").hasPrefix("64") }
        let rest = caps.filter { $0.mimeType.lowercased() != "video/h264" }
        do { try transceiver.setCodecPreferences(h264 + rest, error: ()) } catch { log("setCodecPreferences: \(error)") }
    }

    /// Igual que el emisor en navegador: sube el nivel H.264 que anuncia Safari (3.1 limita a ~8 fps a 2.6K)
    /// y fija el bitrate máximo, que libwebrtc deja en ~2.5 Mbps si el SDP no lo trae.
    private func mungeAnswer(_ sdp: String) -> String {
        var out = sdp
        if config.level != "off" {
            out = out.replacingOccurrences(of: #"profile-level-id=([0-9a-fA-F]{4})[0-9a-fA-F]{2}"#,
                                           with: "profile-level-id=$1\(config.level)", options: .regularExpression)
        }
        let maxK = Int(config.mbps * 1000)
        out = out.components(separatedBy: "\r\n").map { line in
            line.hasPrefix("a=fmtp:") && !line.contains("apt=") ? line + ";x-google-max-bitrate=\(maxK)" : line
        }.joined(separator: "\r\n")
        return out
    }

    private func applyEncodingParameters() {
        guard let sender = transceiver?.sender else { return }
        let p = sender.parameters
        if let e = p.encodings.first {
            e.maxBitrateBps = NSNumber(value: Int(config.mbps * 1e6))
            e.maxFramerate = NSNumber(value: config.fps)
        }
        p.degradationPreference = NSNumber(value: RTCDegradationPreference.maintainResolution.rawValue)
        sender.parameters = p
    }

    // MARK: estadísticas del emisor → Duo

    private func startStats() {
        statsTimer?.invalidate()
        let t = Timer(timeInterval: 1, repeats: true) { [weak self] _ in self?.reportStats() }
        RunLoop.main.add(t, forMode: .common)
        statsTimer = t
    }

    private func reportStats() {
        pc?.statistics { [weak self] report in
            guard let self else { return }
            var out: RTCStatistics?, pair: RTCStatistics?
            for s in report.statistics.values {
                if s.type == "outbound-rtp", (s.values["kind"] as? String) == "video" { out = s }
                if s.type == "transport", let id = s.values["selectedCandidatePairId"] as? String { pair = report.statistics[id] }
            }
            guard let o = out?.values else { return }
            func num(_ k: String) -> Double? { (o[k] as? NSNumber)?.doubleValue }
            let frames = num("framesEncoded") ?? 0, packets = num("packetsSent") ?? 0
            var tx: [String: Any] = ["t": "tx"]
            tx["encoder"] = o["encoderImplementation"] as? String
            tx["powerEfficient"] = (o["powerEfficientEncoder"] as? NSNumber)?.boolValue
            tx["limitedBy"] = o["qualityLimitationReason"] as? String
            tx["targetMbps"] = num("targetBitrate").map { $0 / 1e6 }
            tx["availableOutMbps"] = (pair?.values["availableOutgoingBitrate"] as? NSNumber).map { $0.doubleValue / 1e6 }
            tx["width"] = num("frameWidth"); tx["height"] = num("frameHeight"); tx["fps"] = num("framesPerSecond")
            tx["encodeMs"] = frames > 0 ? (num("totalEncodeTime") ?? 0) / frames * 1000 : nil
            tx["sendDelayMs"] = packets > 0 ? (num("totalPacketSendDelay") ?? 0) / packets * 1000 : nil
            tx["hugeFrames"] = num("hugeFramesSent"); tx["nack"] = num("nackCount"); tx["pli"] = num("pliCount")
            tx["retransmitted"] = num("retransmittedPacketsSent")
            let clean = tx.compactMapValues { $0 }
            if let data = try? JSONSerialization.data(withJSONObject: clean) {
                self.dc?.sendData(RTCDataBuffer(data: data, isBinary: false))
            }
            let line = "encoder \(clean["encoder"] ?? "?") · \(Int(clean["fps"] as? Double ?? 0)) fps · "
                + String(format: "%.1f ms encode · objetivo %.1f Mbps · limitado por %@",
                         clean["encodeMs"] as? Double ?? 0, clean["targetMbps"] as? Double ?? 0, (clean["limitedBy"] as? String) ?? "?")
            DispatchQueue.main.async { self.onState?(line) }
        }
    }

    // MARK: RTCDataChannelDelegate

    func dataChannelDidChangeState(_ dataChannel: RTCDataChannel) {
        log("DataChannel: \(dataChannel.readyState.rawValue == 1 ? "abierto" : "estado \(dataChannel.readyState.rawValue)")")
    }

    func dataChannel(_ dataChannel: RTCDataChannel, didReceiveMessageWith buffer: RTCDataBuffer) {
        guard let obj = try? JSONSerialization.jsonObject(with: buffer.data) as? [String: Any],
              let t = obj["t"] as? String else { return }
        if t == "reset" {
            DispatchQueue.main.async { self.onReset?() }
        } else if t == "ping", let id = obj["id"] as? Int {
            // El cambio de color va primero; el pong sale enseguida desde este mismo hilo.
            DispatchQueue.main.async { self.onPing?(id) }
            if let data = try? JSONSerialization.data(withJSONObject: ["t": "pong", "id": id]) {
                dataChannel.sendData(RTCDataBuffer(data: data, isBinary: false))
            }
        }
    }

    // MARK: RTCPeerConnectionDelegate

    func peerConnection(_ pc: RTCPeerConnection, didGenerate candidate: RTCIceCandidate) {
        let c: [String: Any] = ["candidate": candidate.sdp, "sdpMid": candidate.sdpMid ?? "0", "sdpMLineIndex": candidate.sdpMLineIndex]
        DispatchQueue.main.async { self.sendSignal?(["t": "ice", "c": c]) }
    }

    func peerConnection(_ pc: RTCPeerConnection, didChange newState: RTCPeerConnectionState) {
        let names = ["new", "connecting", "connected", "disconnected", "failed", "closed"]
        let name = newState.rawValue < names.count ? names[newState.rawValue] : "\(newState.rawValue)"
        log("WebRTC: \(name)")
        DispatchQueue.main.async {
            self.onState?("WebRTC: \(name)")
            if newState == .connected {
                self.applyEncodingParameters()
                self.startStats()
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
    func peerConnection(_ pc: RTCPeerConnection, didOpen dataChannel: RTCDataChannel) {}
}
