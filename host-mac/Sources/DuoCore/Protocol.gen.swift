// GENERADO por shared/protocol/gen.mjs a partir de schema.json. No editar a mano.
import Foundation

public enum Proto {
    public static let protocolVersion = 1
    public static let protocolRevision = 3
    public static let signalHkdfInfo = "duo-signal-v1"
    public static let authContext = "duo-auth-v1"
    public static let pairCodeTtlS = 120
    public static let signalSkewS = 60
}

public struct ChannelSpec: Sendable { public let name: String; public let id: Int32; public let ordered: Bool; public let maxRetransmits: Int32? }
public enum Channels {
    public static let control = ChannelSpec(name: "control", id: 0, ordered: true, maxRetransmits: nil)
    public static let input = ChannelSpec(name: "input", id: 1, ordered: true, maxRetransmits: nil)
    public static let motion = ChannelSpec(name: "motion", id: 2, ordered: false, maxRetransmits: 0)
    public static let video = ChannelSpec(name: "video", id: 3, ordered: true, maxRetransmits: nil)
}

private enum MessageTypeKey: String, CodingKey { case t }

public struct Size: Codable, Equatable, Sendable {
    public var w: Double
    public var h: Double
    public init(w: Double, h: Double) {
        self.w = w
        self.h = h
    }
}

public struct Rect: Codable, Equatable, Sendable {
    public var x: Double
    public var y: Double
    public var w: Double
    public var h: Double
    public init(x: Double, y: Double, w: Double, h: Double) {
        self.x = x
        self.y = y
        self.w = w
        self.h = h
    }
}

/// Un monitor real del Mac (sin la pantalla virtual).
public struct MacDisplay: Codable, Equatable, Sendable {
    public var id: Int
    public var name: String
    public var pt: Size
    public var main: Bool
    public var builtin: Bool
    public var frame: Rect?
    public init(id: Int, name: String, pt: Size, main: Bool, builtin: Bool, frame: Rect? = nil) {
        self.id = id
        self.name = name
        self.pt = pt
        self.main = main
        self.builtin = builtin
        self.frame = frame
    }
}

/// Miniatura fija de lo que muestra un monitor (el reemplazado por la virtual: lo que muestra la virtual).
public struct DisplayThumb: Codable, Equatable, Sendable {
    public var id: Int
    public var jpeg: String
    public var w: Int
    public var h: Int
    public init(id: Int, jpeg: String, w: Int, h: Int) {
        self.id = id
        self.jpeg = jpeg
        self.w = w
        self.h = h
    }
}

public enum SessionDescriptionType: String, Codable, Equatable, Sendable {
    case offer = "offer"
    case answer = "answer"
}

public struct SessionDescription: Codable, Equatable, Sendable {
    public var type: SessionDescriptionType
    public var sdp: String
    public init(type: SessionDescriptionType, sdp: String) {
        self.type = type
        self.sdp = sdp
    }
}

public struct IceServer: Codable, Equatable, Sendable {
    public var urls: [String]
    public var username: String?
    public var credential: String?
    public init(urls: [String], username: String? = nil, credential: String? = nil) {
        self.urls = urls
        self.username = username
        self.credential = credential
    }
}

public struct IceCandidate: Codable, Equatable, Sendable {
    public var candidate: String
    public var sdpMid: String?
    public var sdpMLineIndex: Int?
    public var usernameFragment: String?
    public init(candidate: String, sdpMid: String? = nil, sdpMLineIndex: Int? = nil, usernameFragment: String? = nil) {
        self.candidate = candidate
        self.sdpMid = sdpMid
        self.sdpMLineIndex = sdpMLineIndex
        self.usernameFragment = usernameFragment
    }
}

public enum ClientInfoPosture: String, Codable, Equatable, Sendable {
    case folded = "folded"
    case continuous = "continuous"
    case unknown = "unknown"
}

public struct ClientInfo: Codable, Equatable, Sendable {
    public var viewport: Size
    public var dpr: Double
    public var posture: ClientInfoPosture
    public var segments: [Rect]
    public var standalone: Bool?
    public var userAgent: String?
    public init(viewport: Size, dpr: Double, posture: ClientInfoPosture, segments: [Rect], standalone: Bool? = nil, userAgent: String? = nil) {
        self.viewport = viewport
        self.dpr = dpr
        self.posture = posture
        self.segments = segments
        self.standalone = standalone
        self.userAgent = userAgent
    }
}

public enum HostInfoPlatform: String, Codable, Equatable, Sendable {
    case mac = "mac"
    case windows = "windows"
}

/// Quién es el host, en pair.ok. El teléfono compara rev con su PROTOCOL_REVISION: si el host tiene menos, le ofrece actualizarse antes de usarlo. Sin este objeto, es un host anterior a la revisión 2.
public struct HostInfo: Codable, Equatable, Sendable {
    public var platform: HostInfoPlatform
    public var version: String
    public var rev: Int
    public var canUpdate: Bool?
    public init(platform: HostInfoPlatform, version: String, rev: Int, canUpdate: Bool? = nil) {
        self.platform = platform
        self.version = version
        self.rev = rev
        self.canUpdate = canUpdate
    }
}

public struct GestureCaps: Codable, Equatable, Sendable {
    public var continuous: Bool
    public init(continuous: Bool) {
        self.continuous = continuous
    }
}

/// DO → cliente: quién está conectado al Room.
public struct Presence: Codable, Equatable, Sendable {
    public static let type = "presence"
    public var t: String = "presence"
    public var host: Bool
    public var viewer: Bool
    public init(host: Bool, viewer: Bool) {
        self.host = host
        self.viewer = viewer
    }
}

/// DO → los dos: servidores ICE para la próxima conexión. relay=false: sin relevo TURN (reason: quota | usage-unavailable | error).
public struct Turn: Codable, Equatable, Sendable {
    public static let type = "turn"
    public var t: String = "turn"
    public var iceServers: [IceServer]
    public var relay: Bool
    public var reason: String?
    public init(iceServers: [IceServer], relay: Bool, reason: String? = nil) {
        self.iceServers = iceServers
        self.relay = relay
        self.reason = reason
    }
}

/// Viewer → Host (por el DO): pide una oferta nueva.
public struct Join: Codable, Equatable, Sendable {
    public static let type = "join"
    public var t: String = "join"
    public var viewerId: String
    public init(viewerId: String) {
        self.viewerId = viewerId
    }
}

public struct Sdp: Codable, Equatable, Sendable {
    public static let type = "sdp"
    public var t: String = "sdp"
    public var sdp: SessionDescription
    public init(sdp: SessionDescription) {
        self.sdp = sdp
    }
}

public struct Ice: Codable, Equatable, Sendable {
    public static let type = "ice"
    public var t: String = "ice"
    public var candidate: IceCandidate
    public init(candidate: IceCandidate) {
        self.candidate = candidate
    }
}

public struct Bye: Codable, Equatable, Sendable {
    public static let type = "bye"
    public var t: String = "bye"
    public var reason: String
    public init(reason: String) {
        self.reason = reason
    }
}

/// Viewer → Host, al abrir el canal control.
public struct Hello: Codable, Equatable, Sendable {
    public static let type = "hello"
    public var t: String = "hello"
    public var v: Int
    public var deviceId: String
    public var client: ClientInfo
    public var rev: Int?
    public init(v: Int, deviceId: String, client: ClientInfo, rev: Int? = nil) {
        self.v = v
        self.deviceId = deviceId
        self.client = client
        self.rev = rev
    }
}

/// Viewer → Host, solo la primera vez. publicKey: SPKI DER en base64url.
public struct PairRegister: Codable, Equatable, Sendable {
    public static let type = "pair.register"
    public var t: String = "pair.register"
    public var deviceId: String
    public var name: String
    public var publicKey: String
    public var code: String
    public init(deviceId: String, name: String, publicKey: String, code: String) {
        self.deviceId = deviceId
        self.name = name
        self.publicKey = publicKey
        self.code = code
    }
}

/// Host → Viewer. nonce: 32 bytes en base64url.
public struct PairChallenge: Codable, Equatable, Sendable {
    public static let type = "pair.challenge"
    public var t: String = "pair.challenge"
    public var nonce: String
    public init(nonce: String) {
        self.nonce = nonce
    }
}

/// Viewer → Host. sig: ECDSA P-256 (r||s, 64 bytes, base64url) sobre authMessage().
public struct PairResponse: Codable, Equatable, Sendable {
    public static let type = "pair.response"
    public var t: String = "pair.response"
    public var deviceId: String
    public var sig: String
    public init(deviceId: String, sig: String) {
        self.deviceId = deviceId
        self.sig = sig
    }
}

public struct PairOk: Codable, Equatable, Sendable {
    public static let type = "pair.ok"
    public var t: String = "pair.ok"
    public var hostName: String?
    public var host: HostInfo?
    public init(hostName: String? = nil, host: HostInfo? = nil) {
        self.hostName = hostName
        self.host = host
    }
}

public enum PairDeniedReason: String, Codable, Equatable, Sendable {
    case version = "version"
    case unknownDevice = "unknown-device"
    case badCode = "bad-code"
    case badSignature = "bad-signature"
    case fingerprint = "fingerprint"
    case timeout = "timeout"
}

public struct PairDenied: Codable, Equatable, Sendable {
    public static let type = "pair.denied"
    public var t: String = "pair.denied"
    public var reason: PairDeniedReason
    public init(reason: PairDeniedReason) {
        self.reason = reason
    }
}

public enum HostUpdateAction: String, Codable, Equatable, Sendable {
    case check = "check"
    case install = "install"
}

/// teléfono → host (autenticado): buscar una versión nueva o instalarla. install no pide confirmación en el host: la da el dispositivo emparejado. El host contesta con host.update.state.
public struct HostUpdate: Codable, Equatable, Sendable {
    public static let type = "host.update"
    public var t: String = "host.update"
    public var action: HostUpdateAction
    public init(action: HostUpdateAction) {
        self.action = action
    }
}

public enum HostUpdateStateState: String, Codable, Equatable, Sendable {
    case checking = "checking"
    case current = "current"
    case available = "available"
    case downloading = "downloading"
    case installing = "installing"
    case failed = "failed"
    case unsupported = "unsupported"
}

/// host → teléfono: en qué va la actualización. installing es lo último que llega: después el host se reinicia y el teléfono reconecta solo.
public struct HostUpdateState: Codable, Equatable, Sendable {
    public static let type = "host.update.state"
    public var t: String = "host.update.state"
    public var state: HostUpdateStateState
    public var version: String?
    public var message: String?
    public init(state: HostUpdateStateState, version: String? = nil, message: String? = nil) {
        self.state = state
        self.version = version
        self.message = message
    }
}

public enum DisplayRequestMode: String, Codable, Equatable, Sendable {
    case virtual = "virtual"
    case mirror = "mirror"
}

public struct DisplayRequest: Codable, Equatable, Sendable {
    public static let type = "display.request"
    public var t: String = "display.request"
    public var mode: DisplayRequestMode
    public var px: Size
    public var uiScale: Double
    public var fps: Int
    public var target: Int?
    public var replace: Int?
    public init(mode: DisplayRequestMode, px: Size, uiScale: Double, fps: Int, target: Int? = nil, replace: Int? = nil) {
        self.mode = mode
        self.px = px
        self.uiScale = uiScale
        self.fps = fps
        self.target = target
        self.replace = replace
    }
}

public enum VideoTransportMode: String, Codable, Equatable, Sendable {
    case webrtc = "webrtc"
    case direct = "direct"
}

/// teléfono → host, al conectar: por dónde va el video. webrtc: la pista de video de siempre. direct (spike WebCodecs): cuadros H.264 por el canal video, sin jitter buffer en el teléfono; mbps fija el bitrate.
public struct VideoTransport: Codable, Equatable, Sendable {
    public static let type = "video.transport"
    public var t: String = "video.transport"
    public var mode: VideoTransportMode
    public var mbps: Double?
    public init(mode: VideoTransportMode, mbps: Double? = nil) {
        self.mode = mode
        self.mbps = mbps
    }
}

/// teléfono → host (solo video directo): full = capturar a la resolución real del Mac (Retina) mientras hay zoom; false = a los píxeles del teléfono. No cambia la pantalla del Mac, solo cuántos píxeles tiene el video.
public struct CaptureDetail: Codable, Equatable, Sendable {
    public static let type = "capture.detail"
    public var t: String = "capture.detail"
    public var full: Bool
    public init(full: Bool) {
        self.full = full
    }
}

public enum LatencyProbePhase: String, Codable, Equatable, Sendable {
    case start = "start"
    case flip = "flip"
    case stop = "stop"
}

/// teléfono → host: prueba de latencia de punta a punta. start muestra un cuadro negro en la esquina de arriba a la izquierda de la pantalla transmitida, flip lo pone blanco (id impar) o negro (id par), stop lo quita. El host contesta cada uno con latency.ack.
public struct LatencyProbe: Codable, Equatable, Sendable {
    public static let type = "latency.probe"
    public var t: String = "latency.probe"
    public var id: Int
    public var phase: LatencyProbePhase
    public init(id: Int, phase: LatencyProbePhase) {
        self.id = id
        self.phase = phase
    }
}

/// host → teléfono: recibió la prueba id (mide la ida y vuelta de la red).
public struct LatencyAck: Codable, Equatable, Sendable {
    public static let type = "latency.ack"
    public var t: String = "latency.ack"
    public var id: Int
    public var size: Double
    public init(id: Int, size: Double) {
        self.id = id
        self.size = size
    }
}

/// teléfono → host: resultado de la prueba, para el log del Mac.
public struct LatencyReport: Codable, Equatable, Sendable {
    public static let type = "latency.report"
    public var t: String = "latency.report"
    public var n: Int
    public var lost: Int
    public var totalP50: Double
    public var totalP90: Double
    public var netP50: Double
    public var mode: String
    public init(n: Int, lost: Int, totalP50: Double, totalP90: Double, netP50: Double, mode: String) {
        self.n = n
        self.lost = lost
        self.totalP50 = totalP50
        self.totalP90 = totalP90
        self.netP50 = netP50
        self.mode = mode
    }
}

/// host → teléfono: los monitores del Mac, al autenticar y cada vez que cambian (se conecta o desconecta uno).
public struct DisplayList: Codable, Equatable, Sendable {
    public static let type = "display.list"
    public var t: String = "display.list"
    public var displays: [MacDisplay]
    public init(displays: [MacDisplay]) {
        self.displays = displays
    }
}

public enum DisplayStateMode: String, Codable, Equatable, Sendable {
    case virtual = "virtual"
    case mirror = "mirror"
}

public struct DisplayState: Codable, Equatable, Sendable {
    public static let type = "display.state"
    public var t: String = "display.state"
    public var mode: DisplayStateMode
    public var px: Size
    public var pt: Size
    public var displayId: Int
    public var replaces: Int?
    public init(mode: DisplayStateMode, px: Size, pt: Size, displayId: Int, replaces: Int? = nil) {
        self.mode = mode
        self.px = px
        self.pt = pt
        self.displayId = displayId
        self.replaces = replaces
    }
}

/// teléfono → host: al abrir el selector de pantallas. El host contesta con display.thumbs.
public struct DisplayThumbsGet: Codable, Equatable, Sendable {
    public static let type = "display.thumbs.get"
    public var t: String = "display.thumbs.get"
    public init() {
    }
}

/// host → teléfono: una miniatura por monitor (~320 px de ancho).
public struct DisplayThumbs: Codable, Equatable, Sendable {
    public static let type = "display.thumbs"
    public var t: String = "display.thumbs"
    public var thumbs: [DisplayThumb]
    public init(thumbs: [DisplayThumb]) {
        self.thumbs = thumbs
    }
}

public struct StreamKeyframe: Codable, Equatable, Sendable {
    public static let type = "stream.keyframe"
    public var t: String = "stream.keyframe"
    public init() {
    }
}

/// Teléfono → host, tras pair.ok: lo que anotó el teléfono desde la última conexión (cortes, segundo plano, red). El host lo copia a su registro. Opcional: un host que no lo conoce lo ignora, por eso no sube la revisión.
public struct ClientLog: Codable, Equatable, Sendable {
    public static let type = "client.log"
    public var t: String = "client.log"
    public var events: [String]
    public init(events: [String]) {
        self.events = events
    }
}

public enum StatsProblem: String, Codable, Equatable, Sendable {
    case noDisplay = "no-display"
    case blocked = "blocked"
    case capture = "capture"
}

public struct Stats: Codable, Equatable, Sendable {
    public static let type = "stats"
    public var t: String = "stats"
    public var rttMs: Double?
    public var fps: Double?
    public var kbps: Double?
    public var encoder: String?
    public var encodeMs: Double?
    public var limitedBy: String?
    public var problem: StatsProblem?
    public var locked: Bool?
    public var jitterMs: Double?
    public var decodeMs: Double?
    public var dropped: Double?
    public var audioBufferMs: Double?
    public var audioConcealPct: Double?
    public var audioStretchPct: Double?
    public var audioLost: Double?
    public init(rttMs: Double? = nil, fps: Double? = nil, kbps: Double? = nil, encoder: String? = nil, encodeMs: Double? = nil, limitedBy: String? = nil, problem: StatsProblem? = nil, locked: Bool? = nil, jitterMs: Double? = nil, decodeMs: Double? = nil, dropped: Double? = nil, audioBufferMs: Double? = nil, audioConcealPct: Double? = nil, audioStretchPct: Double? = nil, audioLost: Double? = nil) {
        self.rttMs = rttMs
        self.fps = fps
        self.kbps = kbps
        self.encoder = encoder
        self.encodeMs = encodeMs
        self.limitedBy = limitedBy
        self.problem = problem
        self.locked = locked
        self.jitterMs = jitterMs
        self.decodeMs = decodeMs
        self.dropped = dropped
        self.audioBufferMs = audioBufferMs
        self.audioConcealPct = audioConcealPct
        self.audioStretchPct = audioStretchPct
        self.audioLost = audioLost
    }
}

public struct Capabilities: Codable, Equatable, Sendable {
    public static let type = "capabilities"
    public var t: String = "capabilities"
    public var actions: [String]
    public var gestures: GestureCaps
    public init(actions: [String], gestures: GestureCaps) {
        self.actions = actions
        self.gestures = gestures
    }
}

public struct ScreenshotNew: Codable, Equatable, Sendable {
    public static let type = "screenshot.new"
    public var t: String = "screenshot.new"
    public var id: String
    public var thumb: String
    public var bytes: Int
    public init(id: String, thumb: String, bytes: Int) {
        self.id = id
        self.thumb = thumb
        self.bytes = bytes
    }
}

public struct ScreenshotGet: Codable, Equatable, Sendable {
    public static let type = "screenshot.get"
    public var t: String = "screenshot.get"
    public var id: String
    public init(id: String) {
        self.id = id
    }
}

public struct AudioSet: Codable, Equatable, Sendable {
    public static let type = "audio.set"
    public var t: String = "audio.set"
    public var on: Bool
    public init(on: Bool) {
        self.on = on
    }
}

public struct FileSaved: Codable, Equatable, Sendable {
    public static let type = "file.saved"
    public var t: String = "file.saved"
    public var id: String
    public var name: String
    public init(id: String, name: String) {
        self.id = id
        self.name = name
    }
}

public struct FileError: Codable, Equatable, Sendable {
    public static let type = "file.error"
    public var t: String = "file.error"
    public var id: String
    public var reason: String
    public init(id: String, reason: String) {
        self.id = id
        self.reason = reason
    }
}

public struct ClipboardChanged: Codable, Equatable, Sendable {
    public static let type = "clipboard.changed"
    public var t: String = "clipboard.changed"
    public var text: String
    public init(text: String) {
        self.text = text
    }
}

public struct ClipboardSet: Codable, Equatable, Sendable {
    public static let type = "clipboard.set"
    public var t: String = "clipboard.set"
    public var text: String
    public var paste: Bool?
    public init(text: String, paste: Bool? = nil) {
        self.text = text
        self.paste = paste
    }
}

public struct Cursor: Codable, Equatable, Sendable {
    public static let type = "cursor"
    public var t: String = "cursor"
    public var x: Double
    public var y: Double
    public var shape: String
    public init(x: Double, y: Double, shape: String) {
        self.x = x
        self.y = y
        self.shape = shape
    }
}

public struct Move: Codable, Equatable, Sendable {
    public static let type = "move"
    public var t: String = "move"
    public var dx: Double
    public var dy: Double
    public init(dx: Double, dy: Double) {
        self.dx = dx
        self.dy = dy
    }
}

public struct MoveTo: Codable, Equatable, Sendable {
    public static let type = "moveTo"
    public var t: String = "moveTo"
    public var x: Double
    public var y: Double
    public init(x: Double, y: Double) {
        self.x = x
        self.y = y
    }
}

public enum ScrollPhase: String, Codable, Equatable, Sendable {
    case began = "began"
    case changed = "changed"
    case ended = "ended"
    case momentum = "momentum"
}

public struct Scroll: Codable, Equatable, Sendable {
    public static let type = "scroll"
    public var t: String = "scroll"
    public var dx: Double
    public var dy: Double
    public var phase: ScrollPhase
    public init(dx: Double, dy: Double, phase: ScrollPhase) {
        self.dx = dx
        self.dy = dy
        self.phase = phase
    }
}

public struct PointerSync: Codable, Equatable, Sendable {
    public static let type = "pointer.sync"
    public var t: String = "pointer.sync"
    public var x: Double
    public var y: Double
    public init(x: Double, y: Double) {
        self.x = x
        self.y = y
    }
}

public enum ButtonB: String, Codable, Equatable, Sendable {
    case left = "left"
    case right = "right"
    case middle = "middle"
}

public struct Button: Codable, Equatable, Sendable {
    public static let type = "button"
    public var t: String = "button"
    public var b: ButtonB
    public var down: Bool
    public var clicks: Int
    public init(b: ButtonB, down: Bool, clicks: Int) {
        self.b = b
        self.down = down
        self.clicks = clicks
    }
}

public enum KeyMods: String, Codable, Equatable, Sendable {
    case meta = "meta"
    case shift = "shift"
    case alt = "alt"
    case ctrl = "ctrl"
    case fn = "fn"
}

/// code = KeyboardEvent.code
public struct Key: Codable, Equatable, Sendable {
    public static let type = "key"
    public var t: String = "key"
    public var code: String
    public var down: Bool
    public var mods: [KeyMods]
    public var raw: Bool?
    public init(code: String, down: Bool, mods: [KeyMods], raw: Bool? = nil) {
        self.code = code
        self.down = down
        self.mods = mods
        self.raw = raw
    }
}

public enum TextInsertThen: String, Codable, Equatable, Sendable {
    case enter = "enter"
}

public struct TextInsert: Codable, Equatable, Sendable {
    public static let type = "text.insert"
    public var t: String = "text.insert"
    public var text: String
    public var then: TextInsertThen?
    public init(text: String, then: TextInsertThen? = nil) {
        self.text = text
        self.then = then
    }
}

/// Desbloquear Windows (modo VPS). El host lo ignora si no está en la pantalla de contraseña: así la contraseña no termina escrita en otra ventana. Solo se manda si stats.locked.
public struct Unlock: Codable, Equatable, Sendable {
    public static let type = "unlock"
    public var t: String = "unlock"
    public var password: String
    public init(password: String) {
        self.password = password
    }
}

public struct Shortcut: Codable, Equatable, Sendable {
    public static let type = "shortcut"
    public var t: String = "shortcut"
    public var keys: [String]
    public var raw: Bool?
    public init(keys: [String], raw: Bool? = nil) {
        self.keys = keys
        self.raw = raw
    }
}

public struct SysKey: Codable, Equatable, Sendable {
    public static let type = "sysKey"
    public var t: String = "sysKey"
    public var key: String
    public var down: Bool
    public init(key: String, down: Bool) {
        self.key = key
        self.down = down
    }
}

public enum GestureKind: String, Codable, Equatable, Sendable {
    case magnify = "magnify"
    case rotate = "rotate"
    case smartMagnify = "smartMagnify"
    case swipe = "swipe"
    case dockSwipe = "dockSwipe"
}

public enum GesturePhase: String, Codable, Equatable, Sendable {
    case began = "began"
    case changed = "changed"
    case ended = "ended"
}

public enum GestureDir: String, Codable, Equatable, Sendable {
    case left = "left"
    case right = "right"
    case up = "up"
    case down = "down"
}

public struct Gesture: Codable, Equatable, Sendable {
    public static let type = "gesture"
    public var t: String = "gesture"
    public var kind: GestureKind
    public var phase: GesturePhase
    public var value: Double?
    public var fingers: Int?
    public var dir: GestureDir?
    public init(kind: GestureKind, phase: GesturePhase, value: Double? = nil, fingers: Int? = nil, dir: GestureDir? = nil) {
        self.kind = kind
        self.phase = phase
        self.value = value
        self.fingers = fingers
        self.dir = dir
    }
}

public struct Action: Codable, Equatable, Sendable {
    public static let type = "action"
    public var t: String = "action"
    public var id: String
    public init(id: String) {
        self.id = id
    }
}

public struct ReleaseAll: Codable, Equatable, Sendable {
    public static let type = "release.all"
    public var t: String = "release.all"
    public init() {
    }
}

public enum SignalMessage: Codable, Equatable, Sendable {
    case presence(Presence)
    case turn(Turn)
    case join(Join)
    case sdp(Sdp)
    case ice(Ice)
    case bye(Bye)
    /// Un `t` que esta versión no conoce: se ignora (protocolo.md §5).
    case unknown(String)

    public init(from decoder: Decoder) throws {
        let t = try decoder.container(keyedBy: MessageTypeKey.self).decode(String.self, forKey: .t)
        switch t {
        case "presence": self = .presence(try Presence(from: decoder))
        case "turn": self = .turn(try Turn(from: decoder))
        case "join": self = .join(try Join(from: decoder))
        case "sdp": self = .sdp(try Sdp(from: decoder))
        case "ice": self = .ice(try Ice(from: decoder))
        case "bye": self = .bye(try Bye(from: decoder))
        default: self = .unknown(t)
        }
    }

    public func encode(to encoder: Encoder) throws {
        switch self {
        case .presence(let m): try m.encode(to: encoder)
        case .turn(let m): try m.encode(to: encoder)
        case .join(let m): try m.encode(to: encoder)
        case .sdp(let m): try m.encode(to: encoder)
        case .ice(let m): try m.encode(to: encoder)
        case .bye(let m): try m.encode(to: encoder)
        case .unknown(let t):
            var c = encoder.container(keyedBy: MessageTypeKey.self)
            try c.encode(t, forKey: .t)
        }
    }
}

public enum ControlMessage: Codable, Equatable, Sendable {
    case hello(Hello)
    case pairRegister(PairRegister)
    case pairChallenge(PairChallenge)
    case pairResponse(PairResponse)
    case pairOk(PairOk)
    case pairDenied(PairDenied)
    case hostUpdate(HostUpdate)
    case hostUpdateState(HostUpdateState)
    case displayRequest(DisplayRequest)
    case videoTransport(VideoTransport)
    case captureDetail(CaptureDetail)
    case latencyProbe(LatencyProbe)
    case latencyAck(LatencyAck)
    case latencyReport(LatencyReport)
    case displayList(DisplayList)
    case displayState(DisplayState)
    case displayThumbsGet(DisplayThumbsGet)
    case displayThumbs(DisplayThumbs)
    case streamKeyframe(StreamKeyframe)
    case clientLog(ClientLog)
    case stats(Stats)
    case capabilities(Capabilities)
    case screenshotNew(ScreenshotNew)
    case screenshotGet(ScreenshotGet)
    case audioSet(AudioSet)
    case fileSaved(FileSaved)
    case fileError(FileError)
    case clipboardChanged(ClipboardChanged)
    case clipboardSet(ClipboardSet)
    case cursor(Cursor)
    /// Un `t` que esta versión no conoce: se ignora (protocolo.md §5).
    case unknown(String)

    public init(from decoder: Decoder) throws {
        let t = try decoder.container(keyedBy: MessageTypeKey.self).decode(String.self, forKey: .t)
        switch t {
        case "hello": self = .hello(try Hello(from: decoder))
        case "pair.register": self = .pairRegister(try PairRegister(from: decoder))
        case "pair.challenge": self = .pairChallenge(try PairChallenge(from: decoder))
        case "pair.response": self = .pairResponse(try PairResponse(from: decoder))
        case "pair.ok": self = .pairOk(try PairOk(from: decoder))
        case "pair.denied": self = .pairDenied(try PairDenied(from: decoder))
        case "host.update": self = .hostUpdate(try HostUpdate(from: decoder))
        case "host.update.state": self = .hostUpdateState(try HostUpdateState(from: decoder))
        case "display.request": self = .displayRequest(try DisplayRequest(from: decoder))
        case "video.transport": self = .videoTransport(try VideoTransport(from: decoder))
        case "capture.detail": self = .captureDetail(try CaptureDetail(from: decoder))
        case "latency.probe": self = .latencyProbe(try LatencyProbe(from: decoder))
        case "latency.ack": self = .latencyAck(try LatencyAck(from: decoder))
        case "latency.report": self = .latencyReport(try LatencyReport(from: decoder))
        case "display.list": self = .displayList(try DisplayList(from: decoder))
        case "display.state": self = .displayState(try DisplayState(from: decoder))
        case "display.thumbs.get": self = .displayThumbsGet(try DisplayThumbsGet(from: decoder))
        case "display.thumbs": self = .displayThumbs(try DisplayThumbs(from: decoder))
        case "stream.keyframe": self = .streamKeyframe(try StreamKeyframe(from: decoder))
        case "client.log": self = .clientLog(try ClientLog(from: decoder))
        case "stats": self = .stats(try Stats(from: decoder))
        case "capabilities": self = .capabilities(try Capabilities(from: decoder))
        case "screenshot.new": self = .screenshotNew(try ScreenshotNew(from: decoder))
        case "screenshot.get": self = .screenshotGet(try ScreenshotGet(from: decoder))
        case "audio.set": self = .audioSet(try AudioSet(from: decoder))
        case "file.saved": self = .fileSaved(try FileSaved(from: decoder))
        case "file.error": self = .fileError(try FileError(from: decoder))
        case "clipboard.changed": self = .clipboardChanged(try ClipboardChanged(from: decoder))
        case "clipboard.set": self = .clipboardSet(try ClipboardSet(from: decoder))
        case "cursor": self = .cursor(try Cursor(from: decoder))
        default: self = .unknown(t)
        }
    }

    public func encode(to encoder: Encoder) throws {
        switch self {
        case .hello(let m): try m.encode(to: encoder)
        case .pairRegister(let m): try m.encode(to: encoder)
        case .pairChallenge(let m): try m.encode(to: encoder)
        case .pairResponse(let m): try m.encode(to: encoder)
        case .pairOk(let m): try m.encode(to: encoder)
        case .pairDenied(let m): try m.encode(to: encoder)
        case .hostUpdate(let m): try m.encode(to: encoder)
        case .hostUpdateState(let m): try m.encode(to: encoder)
        case .displayRequest(let m): try m.encode(to: encoder)
        case .videoTransport(let m): try m.encode(to: encoder)
        case .captureDetail(let m): try m.encode(to: encoder)
        case .latencyProbe(let m): try m.encode(to: encoder)
        case .latencyAck(let m): try m.encode(to: encoder)
        case .latencyReport(let m): try m.encode(to: encoder)
        case .displayList(let m): try m.encode(to: encoder)
        case .displayState(let m): try m.encode(to: encoder)
        case .displayThumbsGet(let m): try m.encode(to: encoder)
        case .displayThumbs(let m): try m.encode(to: encoder)
        case .streamKeyframe(let m): try m.encode(to: encoder)
        case .clientLog(let m): try m.encode(to: encoder)
        case .stats(let m): try m.encode(to: encoder)
        case .capabilities(let m): try m.encode(to: encoder)
        case .screenshotNew(let m): try m.encode(to: encoder)
        case .screenshotGet(let m): try m.encode(to: encoder)
        case .audioSet(let m): try m.encode(to: encoder)
        case .fileSaved(let m): try m.encode(to: encoder)
        case .fileError(let m): try m.encode(to: encoder)
        case .clipboardChanged(let m): try m.encode(to: encoder)
        case .clipboardSet(let m): try m.encode(to: encoder)
        case .cursor(let m): try m.encode(to: encoder)
        case .unknown(let t):
            var c = encoder.container(keyedBy: MessageTypeKey.self)
            try c.encode(t, forKey: .t)
        }
    }
}

public enum InputMessage: Codable, Equatable, Sendable {
    case pointerSync(PointerSync)
    case button(Button)
    case key(Key)
    case textInsert(TextInsert)
    case unlock(Unlock)
    case shortcut(Shortcut)
    case sysKey(SysKey)
    case gesture(Gesture)
    case action(Action)
    case releaseAll(ReleaseAll)
    /// Un `t` que esta versión no conoce: se ignora (protocolo.md §5).
    case unknown(String)

    public init(from decoder: Decoder) throws {
        let t = try decoder.container(keyedBy: MessageTypeKey.self).decode(String.self, forKey: .t)
        switch t {
        case "pointer.sync": self = .pointerSync(try PointerSync(from: decoder))
        case "button": self = .button(try Button(from: decoder))
        case "key": self = .key(try Key(from: decoder))
        case "text.insert": self = .textInsert(try TextInsert(from: decoder))
        case "unlock": self = .unlock(try Unlock(from: decoder))
        case "shortcut": self = .shortcut(try Shortcut(from: decoder))
        case "sysKey": self = .sysKey(try SysKey(from: decoder))
        case "gesture": self = .gesture(try Gesture(from: decoder))
        case "action": self = .action(try Action(from: decoder))
        case "release.all": self = .releaseAll(try ReleaseAll(from: decoder))
        default: self = .unknown(t)
        }
    }

    public func encode(to encoder: Encoder) throws {
        switch self {
        case .pointerSync(let m): try m.encode(to: encoder)
        case .button(let m): try m.encode(to: encoder)
        case .key(let m): try m.encode(to: encoder)
        case .textInsert(let m): try m.encode(to: encoder)
        case .unlock(let m): try m.encode(to: encoder)
        case .shortcut(let m): try m.encode(to: encoder)
        case .sysKey(let m): try m.encode(to: encoder)
        case .gesture(let m): try m.encode(to: encoder)
        case .action(let m): try m.encode(to: encoder)
        case .releaseAll(let m): try m.encode(to: encoder)
        case .unknown(let t):
            var c = encoder.container(keyedBy: MessageTypeKey.self)
            try c.encode(t, forKey: .t)
        }
    }
}

public enum MotionMessage: Codable, Equatable, Sendable {
    case move(Move)
    case moveTo(MoveTo)
    case scroll(Scroll)
    /// Un `t` que esta versión no conoce: se ignora (protocolo.md §5).
    case unknown(String)

    public init(from decoder: Decoder) throws {
        let t = try decoder.container(keyedBy: MessageTypeKey.self).decode(String.self, forKey: .t)
        switch t {
        case "move": self = .move(try Move(from: decoder))
        case "moveTo": self = .moveTo(try MoveTo(from: decoder))
        case "scroll": self = .scroll(try Scroll(from: decoder))
        default: self = .unknown(t)
        }
    }

    public func encode(to encoder: Encoder) throws {
        switch self {
        case .move(let m): try m.encode(to: encoder)
        case .moveTo(let m): try m.encode(to: encoder)
        case .scroll(let m): try m.encode(to: encoder)
        case .unknown(let t):
            var c = encoder.container(keyedBy: MessageTypeKey.self)
            try c.encode(t, forKey: .t)
        }
    }
}
