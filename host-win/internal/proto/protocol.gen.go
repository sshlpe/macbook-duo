// GENERADO por shared/protocol/gen.mjs a partir de schema.json. No editar a mano.

package proto

import "encoding/json"

const (
	ProtocolVersion = 1
	ProtocolRevision = 3
	SignalHkdfInfo = "duo-signal-v1"
	AuthContext = "duo-auth-v1"
	PairCodeTtlS = 120
	SignalSkewS = 60
)

type ChannelSpec struct {
	Name           string
	ID             uint16
	Ordered        bool
	MaxRetransmits *uint16
}

func u16(v uint16) *uint16 { return &v }

var (
	ChannelControl = ChannelSpec{Name: "control", ID: 0, Ordered: true, MaxRetransmits: nil}
	ChannelInput = ChannelSpec{Name: "input", ID: 1, Ordered: true, MaxRetransmits: nil}
	ChannelMotion = ChannelSpec{Name: "motion", ID: 2, Ordered: false, MaxRetransmits: u16(0)}
	ChannelVideo = ChannelSpec{Name: "video", ID: 3, Ordered: true, MaxRetransmits: nil}
)

// Message: cualquier mensaje del protocolo (sabe su propio t).
type Message interface{ Type() string }

type Size struct {
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// MacDisplay: Un monitor real del Mac (sin la pantalla virtual).
type MacDisplay struct {
	ID int `json:"id"`
	Name string `json:"name"`
	Pt Size `json:"pt"`
	Main bool `json:"main"`
	Builtin bool `json:"builtin"`
	Frame *Rect `json:"frame,omitempty"`
}

// DisplayThumb: Miniatura fija de lo que muestra un monitor (el reemplazado por la virtual: lo que muestra la virtual).
type DisplayThumb struct {
	ID int `json:"id"`
	Jpeg string `json:"jpeg"`
	W int `json:"w"`
	H int `json:"h"`
}

type SessionDescriptionType string

const (
	SessionDescriptionTypeOffer SessionDescriptionType = "offer"
	SessionDescriptionTypeAnswer SessionDescriptionType = "answer"
)

type SessionDescription struct {
	Type SessionDescriptionType `json:"type"`
	Sdp string `json:"sdp"`
}

type IceServer struct {
	Urls []string `json:"urls"`
	Username *string `json:"username,omitempty"`
	Credential *string `json:"credential,omitempty"`
}

type IceCandidate struct {
	Candidate string `json:"candidate"`
	SdpMid *string `json:"sdpMid,omitempty"`
	SdpMLineIndex *int `json:"sdpMLineIndex,omitempty"`
	UsernameFragment *string `json:"usernameFragment,omitempty"`
}

type ClientInfoPosture string

const (
	ClientInfoPostureFolded ClientInfoPosture = "folded"
	ClientInfoPostureContinuous ClientInfoPosture = "continuous"
	ClientInfoPostureUnknown ClientInfoPosture = "unknown"
)

type ClientInfo struct {
	Viewport Size `json:"viewport"`
	Dpr float64 `json:"dpr"`
	Posture ClientInfoPosture `json:"posture"`
	Segments []Rect `json:"segments"`
	Standalone *bool `json:"standalone,omitempty"`
	UserAgent *string `json:"userAgent,omitempty"`
}

type HostInfoPlatform string

const (
	HostInfoPlatformMac HostInfoPlatform = "mac"
	HostInfoPlatformWindows HostInfoPlatform = "windows"
)

// HostInfo: Quién es el host, en pair.ok. El teléfono compara rev con su PROTOCOL_REVISION: si el host tiene menos, le ofrece actualizarse antes de usarlo. Sin este objeto, es un host anterior a la revisión 2.
type HostInfo struct {
	Platform HostInfoPlatform `json:"platform"`
	Version string `json:"version"`
	Rev int `json:"rev"`
	CanUpdate *bool `json:"canUpdate,omitempty"`
}

type GestureCaps struct {
	Continuous bool `json:"continuous"`
}

// Presence: DO → cliente: quién está conectado al Room.
type Presence struct {
	Host bool `json:"host"`
	Viewer bool `json:"viewer"`
}

func (Presence) Type() string { return "presence" }

func (m Presence) MarshalJSON() ([]byte, error) {
	type plain Presence
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"presence", plain(m)})
}

// Turn: DO → los dos: servidores ICE para la próxima conexión. relay=false: sin relevo TURN (reason: quota | usage-unavailable | error).
type Turn struct {
	IceServers []IceServer `json:"iceServers"`
	Relay bool `json:"relay"`
	Reason *string `json:"reason,omitempty"`
}

func (Turn) Type() string { return "turn" }

func (m Turn) MarshalJSON() ([]byte, error) {
	type plain Turn
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"turn", plain(m)})
}

// Join: Viewer → Host (por el DO): pide una oferta nueva.
type Join struct {
	ViewerID string `json:"viewerId"`
}

func (Join) Type() string { return "join" }

func (m Join) MarshalJSON() ([]byte, error) {
	type plain Join
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"join", plain(m)})
}

type Sdp struct {
	Sdp SessionDescription `json:"sdp"`
}

func (Sdp) Type() string { return "sdp" }

func (m Sdp) MarshalJSON() ([]byte, error) {
	type plain Sdp
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"sdp", plain(m)})
}

type Ice struct {
	Candidate IceCandidate `json:"candidate"`
}

func (Ice) Type() string { return "ice" }

func (m Ice) MarshalJSON() ([]byte, error) {
	type plain Ice
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"ice", plain(m)})
}

type Bye struct {
	Reason string `json:"reason"`
}

func (Bye) Type() string { return "bye" }

func (m Bye) MarshalJSON() ([]byte, error) {
	type plain Bye
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"bye", plain(m)})
}

// Hello: Viewer → Host, al abrir el canal control.
type Hello struct {
	V int `json:"v"`
	DeviceID string `json:"deviceId"`
	Client ClientInfo `json:"client"`
	Rev *int `json:"rev,omitempty"`
}

func (Hello) Type() string { return "hello" }

func (m Hello) MarshalJSON() ([]byte, error) {
	type plain Hello
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"hello", plain(m)})
}

// PairRegister: Viewer → Host, solo la primera vez. publicKey: SPKI DER en base64url.
type PairRegister struct {
	DeviceID string `json:"deviceId"`
	Name string `json:"name"`
	PublicKey string `json:"publicKey"`
	Code string `json:"code"`
}

func (PairRegister) Type() string { return "pair.register" }

func (m PairRegister) MarshalJSON() ([]byte, error) {
	type plain PairRegister
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"pair.register", plain(m)})
}

// PairChallenge: Host → Viewer. nonce: 32 bytes en base64url.
type PairChallenge struct {
	Nonce string `json:"nonce"`
}

func (PairChallenge) Type() string { return "pair.challenge" }

func (m PairChallenge) MarshalJSON() ([]byte, error) {
	type plain PairChallenge
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"pair.challenge", plain(m)})
}

// PairResponse: Viewer → Host. sig: ECDSA P-256 (r||s, 64 bytes, base64url) sobre authMessage().
type PairResponse struct {
	DeviceID string `json:"deviceId"`
	Sig string `json:"sig"`
}

func (PairResponse) Type() string { return "pair.response" }

func (m PairResponse) MarshalJSON() ([]byte, error) {
	type plain PairResponse
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"pair.response", plain(m)})
}

type PairOk struct {
	HostName *string `json:"hostName,omitempty"`
	Host *HostInfo `json:"host,omitempty"`
}

func (PairOk) Type() string { return "pair.ok" }

func (m PairOk) MarshalJSON() ([]byte, error) {
	type plain PairOk
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"pair.ok", plain(m)})
}

type PairDeniedReason string

const (
	PairDeniedReasonVersion PairDeniedReason = "version"
	PairDeniedReasonUnknownDevice PairDeniedReason = "unknown-device"
	PairDeniedReasonBadCode PairDeniedReason = "bad-code"
	PairDeniedReasonBadSignature PairDeniedReason = "bad-signature"
	PairDeniedReasonFingerprint PairDeniedReason = "fingerprint"
	PairDeniedReasonTimeout PairDeniedReason = "timeout"
)

type PairDenied struct {
	Reason PairDeniedReason `json:"reason"`
}

func (PairDenied) Type() string { return "pair.denied" }

func (m PairDenied) MarshalJSON() ([]byte, error) {
	type plain PairDenied
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"pair.denied", plain(m)})
}

type HostUpdateAction string

const (
	HostUpdateActionCheck HostUpdateAction = "check"
	HostUpdateActionInstall HostUpdateAction = "install"
)

// HostUpdate: teléfono → host (autenticado): buscar una versión nueva o instalarla. install no pide confirmación en el host: la da el dispositivo emparejado. El host contesta con host.update.state.
type HostUpdate struct {
	Action HostUpdateAction `json:"action"`
}

func (HostUpdate) Type() string { return "host.update" }

func (m HostUpdate) MarshalJSON() ([]byte, error) {
	type plain HostUpdate
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"host.update", plain(m)})
}

type HostUpdateStateState string

const (
	HostUpdateStateStateChecking HostUpdateStateState = "checking"
	HostUpdateStateStateCurrent HostUpdateStateState = "current"
	HostUpdateStateStateAvailable HostUpdateStateState = "available"
	HostUpdateStateStateDownloading HostUpdateStateState = "downloading"
	HostUpdateStateStateInstalling HostUpdateStateState = "installing"
	HostUpdateStateStateFailed HostUpdateStateState = "failed"
	HostUpdateStateStateUnsupported HostUpdateStateState = "unsupported"
)

// HostUpdateState: host → teléfono: en qué va la actualización. installing es lo último que llega: después el host se reinicia y el teléfono reconecta solo.
type HostUpdateState struct {
	State HostUpdateStateState `json:"state"`
	Version *string `json:"version,omitempty"`
	Message *string `json:"message,omitempty"`
}

func (HostUpdateState) Type() string { return "host.update.state" }

func (m HostUpdateState) MarshalJSON() ([]byte, error) {
	type plain HostUpdateState
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"host.update.state", plain(m)})
}

type DisplayRequestMode string

const (
	DisplayRequestModeVirtual DisplayRequestMode = "virtual"
	DisplayRequestModeMirror DisplayRequestMode = "mirror"
)

type DisplayRequest struct {
	Mode DisplayRequestMode `json:"mode"`
	Px Size `json:"px"`
	UiScale float64 `json:"uiScale"`
	Fps int `json:"fps"`
	Target *int `json:"target,omitempty"`
	Replace *int `json:"replace,omitempty"`
}

func (DisplayRequest) Type() string { return "display.request" }

func (m DisplayRequest) MarshalJSON() ([]byte, error) {
	type plain DisplayRequest
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"display.request", plain(m)})
}

type VideoTransportMode string

const (
	VideoTransportModeWebrtc VideoTransportMode = "webrtc"
	VideoTransportModeDirect VideoTransportMode = "direct"
)

// VideoTransport: teléfono → host, al conectar: por dónde va el video. webrtc: la pista de video de siempre. direct (spike WebCodecs): cuadros H.264 por el canal video, sin jitter buffer en el teléfono; mbps fija el bitrate.
type VideoTransport struct {
	Mode VideoTransportMode `json:"mode"`
	Mbps *float64 `json:"mbps,omitempty"`
}

func (VideoTransport) Type() string { return "video.transport" }

func (m VideoTransport) MarshalJSON() ([]byte, error) {
	type plain VideoTransport
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"video.transport", plain(m)})
}

// CaptureDetail: teléfono → host (solo video directo): full = capturar a la resolución real del Mac (Retina) mientras hay zoom; false = a los píxeles del teléfono. No cambia la pantalla del Mac, solo cuántos píxeles tiene el video.
type CaptureDetail struct {
	Full bool `json:"full"`
}

func (CaptureDetail) Type() string { return "capture.detail" }

func (m CaptureDetail) MarshalJSON() ([]byte, error) {
	type plain CaptureDetail
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"capture.detail", plain(m)})
}

type LatencyProbePhase string

const (
	LatencyProbePhaseStart LatencyProbePhase = "start"
	LatencyProbePhaseFlip LatencyProbePhase = "flip"
	LatencyProbePhaseStop LatencyProbePhase = "stop"
)

// LatencyProbe: teléfono → host: prueba de latencia de punta a punta. start muestra un cuadro negro en la esquina de arriba a la izquierda de la pantalla transmitida, flip lo pone blanco (id impar) o negro (id par), stop lo quita. El host contesta cada uno con latency.ack.
type LatencyProbe struct {
	ID int `json:"id"`
	Phase LatencyProbePhase `json:"phase"`
}

func (LatencyProbe) Type() string { return "latency.probe" }

func (m LatencyProbe) MarshalJSON() ([]byte, error) {
	type plain LatencyProbe
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"latency.probe", plain(m)})
}

// LatencyAck: host → teléfono: recibió la prueba id (mide la ida y vuelta de la red).
type LatencyAck struct {
	ID int `json:"id"`
	Size float64 `json:"size"`
}

func (LatencyAck) Type() string { return "latency.ack" }

func (m LatencyAck) MarshalJSON() ([]byte, error) {
	type plain LatencyAck
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"latency.ack", plain(m)})
}

// LatencyReport: teléfono → host: resultado de la prueba, para el log del Mac.
type LatencyReport struct {
	N int `json:"n"`
	Lost int `json:"lost"`
	TotalP50 float64 `json:"totalP50"`
	TotalP90 float64 `json:"totalP90"`
	NetP50 float64 `json:"netP50"`
	Mode string `json:"mode"`
}

func (LatencyReport) Type() string { return "latency.report" }

func (m LatencyReport) MarshalJSON() ([]byte, error) {
	type plain LatencyReport
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"latency.report", plain(m)})
}

// DisplayList: host → teléfono: los monitores del Mac, al autenticar y cada vez que cambian (se conecta o desconecta uno).
type DisplayList struct {
	Displays []MacDisplay `json:"displays"`
}

func (DisplayList) Type() string { return "display.list" }

func (m DisplayList) MarshalJSON() ([]byte, error) {
	type plain DisplayList
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"display.list", plain(m)})
}

type DisplayStateMode string

const (
	DisplayStateModeVirtual DisplayStateMode = "virtual"
	DisplayStateModeMirror DisplayStateMode = "mirror"
)

type DisplayState struct {
	Mode DisplayStateMode `json:"mode"`
	Px Size `json:"px"`
	Pt Size `json:"pt"`
	DisplayID int `json:"displayId"`
	Replaces *int `json:"replaces,omitempty"`
}

func (DisplayState) Type() string { return "display.state" }

func (m DisplayState) MarshalJSON() ([]byte, error) {
	type plain DisplayState
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"display.state", plain(m)})
}

// DisplayThumbsGet: teléfono → host: al abrir el selector de pantallas. El host contesta con display.thumbs.
type DisplayThumbsGet struct {
}

func (DisplayThumbsGet) Type() string { return "display.thumbs.get" }

func (m DisplayThumbsGet) MarshalJSON() ([]byte, error) {
	type plain DisplayThumbsGet
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"display.thumbs.get", plain(m)})
}

// DisplayThumbs: host → teléfono: una miniatura por monitor (~320 px de ancho).
type DisplayThumbs struct {
	Thumbs []DisplayThumb `json:"thumbs"`
}

func (DisplayThumbs) Type() string { return "display.thumbs" }

func (m DisplayThumbs) MarshalJSON() ([]byte, error) {
	type plain DisplayThumbs
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"display.thumbs", plain(m)})
}

type StreamKeyframe struct {
}

func (StreamKeyframe) Type() string { return "stream.keyframe" }

func (m StreamKeyframe) MarshalJSON() ([]byte, error) {
	type plain StreamKeyframe
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"stream.keyframe", plain(m)})
}

// ClientLog: Teléfono → host, tras pair.ok: lo que anotó el teléfono desde la última conexión (cortes, segundo plano, red). El host lo copia a su registro. Opcional: un host que no lo conoce lo ignora, por eso no sube la revisión.
type ClientLog struct {
	Events []string `json:"events"`
}

func (ClientLog) Type() string { return "client.log" }

func (m ClientLog) MarshalJSON() ([]byte, error) {
	type plain ClientLog
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"client.log", plain(m)})
}

type StatsProblem string

const (
	StatsProblemNoDisplay StatsProblem = "no-display"
	StatsProblemBlocked StatsProblem = "blocked"
	StatsProblemCapture StatsProblem = "capture"
)

type Stats struct {
	RttMs *float64 `json:"rttMs,omitempty"`
	Fps *float64 `json:"fps,omitempty"`
	Kbps *float64 `json:"kbps,omitempty"`
	Encoder *string `json:"encoder,omitempty"`
	EncodeMs *float64 `json:"encodeMs,omitempty"`
	LimitedBy *string `json:"limitedBy,omitempty"`
	Problem *StatsProblem `json:"problem,omitempty"`
	Locked *bool `json:"locked,omitempty"`
	JitterMs *float64 `json:"jitterMs,omitempty"`
	DecodeMs *float64 `json:"decodeMs,omitempty"`
	Dropped *float64 `json:"dropped,omitempty"`
	AudioBufferMs *float64 `json:"audioBufferMs,omitempty"`
	AudioConcealPct *float64 `json:"audioConcealPct,omitempty"`
	AudioStretchPct *float64 `json:"audioStretchPct,omitempty"`
	AudioLost *float64 `json:"audioLost,omitempty"`
}

func (Stats) Type() string { return "stats" }

func (m Stats) MarshalJSON() ([]byte, error) {
	type plain Stats
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"stats", plain(m)})
}

type Capabilities struct {
	Actions []string `json:"actions"`
	Gestures GestureCaps `json:"gestures"`
}

func (Capabilities) Type() string { return "capabilities" }

func (m Capabilities) MarshalJSON() ([]byte, error) {
	type plain Capabilities
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"capabilities", plain(m)})
}

type ScreenshotNew struct {
	ID string `json:"id"`
	Thumb string `json:"thumb"`
	Bytes int `json:"bytes"`
}

func (ScreenshotNew) Type() string { return "screenshot.new" }

func (m ScreenshotNew) MarshalJSON() ([]byte, error) {
	type plain ScreenshotNew
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"screenshot.new", plain(m)})
}

type ScreenshotGet struct {
	ID string `json:"id"`
}

func (ScreenshotGet) Type() string { return "screenshot.get" }

func (m ScreenshotGet) MarshalJSON() ([]byte, error) {
	type plain ScreenshotGet
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"screenshot.get", plain(m)})
}

type AudioSet struct {
	On bool `json:"on"`
}

func (AudioSet) Type() string { return "audio.set" }

func (m AudioSet) MarshalJSON() ([]byte, error) {
	type plain AudioSet
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"audio.set", plain(m)})
}

type FileSaved struct {
	ID string `json:"id"`
	Name string `json:"name"`
}

func (FileSaved) Type() string { return "file.saved" }

func (m FileSaved) MarshalJSON() ([]byte, error) {
	type plain FileSaved
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"file.saved", plain(m)})
}

type FileError struct {
	ID string `json:"id"`
	Reason string `json:"reason"`
}

func (FileError) Type() string { return "file.error" }

func (m FileError) MarshalJSON() ([]byte, error) {
	type plain FileError
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"file.error", plain(m)})
}

type ClipboardChanged struct {
	Text string `json:"text"`
}

func (ClipboardChanged) Type() string { return "clipboard.changed" }

func (m ClipboardChanged) MarshalJSON() ([]byte, error) {
	type plain ClipboardChanged
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"clipboard.changed", plain(m)})
}

type ClipboardSet struct {
	Text string `json:"text"`
	Paste *bool `json:"paste,omitempty"`
}

func (ClipboardSet) Type() string { return "clipboard.set" }

func (m ClipboardSet) MarshalJSON() ([]byte, error) {
	type plain ClipboardSet
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"clipboard.set", plain(m)})
}

type Cursor struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Shape string `json:"shape"`
}

func (Cursor) Type() string { return "cursor" }

func (m Cursor) MarshalJSON() ([]byte, error) {
	type plain Cursor
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"cursor", plain(m)})
}

type Move struct {
	Dx float64 `json:"dx"`
	Dy float64 `json:"dy"`
}

func (Move) Type() string { return "move" }

func (m Move) MarshalJSON() ([]byte, error) {
	type plain Move
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"move", plain(m)})
}

type MoveTo struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (MoveTo) Type() string { return "moveTo" }

func (m MoveTo) MarshalJSON() ([]byte, error) {
	type plain MoveTo
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"moveTo", plain(m)})
}

type ScrollPhase string

const (
	ScrollPhaseBegan ScrollPhase = "began"
	ScrollPhaseChanged ScrollPhase = "changed"
	ScrollPhaseEnded ScrollPhase = "ended"
	ScrollPhaseMomentum ScrollPhase = "momentum"
)

type Scroll struct {
	Dx float64 `json:"dx"`
	Dy float64 `json:"dy"`
	Phase ScrollPhase `json:"phase"`
}

func (Scroll) Type() string { return "scroll" }

func (m Scroll) MarshalJSON() ([]byte, error) {
	type plain Scroll
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"scroll", plain(m)})
}

type PointerSync struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (PointerSync) Type() string { return "pointer.sync" }

func (m PointerSync) MarshalJSON() ([]byte, error) {
	type plain PointerSync
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"pointer.sync", plain(m)})
}

type ButtonB string

const (
	ButtonBLeft ButtonB = "left"
	ButtonBRight ButtonB = "right"
	ButtonBMiddle ButtonB = "middle"
)

type Button struct {
	B ButtonB `json:"b"`
	Down bool `json:"down"`
	Clicks int `json:"clicks"`
}

func (Button) Type() string { return "button" }

func (m Button) MarshalJSON() ([]byte, error) {
	type plain Button
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"button", plain(m)})
}

type KeyMods string

const (
	KeyModsMeta KeyMods = "meta"
	KeyModsShift KeyMods = "shift"
	KeyModsAlt KeyMods = "alt"
	KeyModsCtrl KeyMods = "ctrl"
	KeyModsFn KeyMods = "fn"
)

// Key: code = KeyboardEvent.code
type Key struct {
	Code string `json:"code"`
	Down bool `json:"down"`
	Mods []KeyMods `json:"mods"`
	Raw *bool `json:"raw,omitempty"`
}

func (Key) Type() string { return "key" }

func (m Key) MarshalJSON() ([]byte, error) {
	type plain Key
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"key", plain(m)})
}

type TextInsertThen string

const (
	TextInsertThenEnter TextInsertThen = "enter"
)

type TextInsert struct {
	Text string `json:"text"`
	Then *TextInsertThen `json:"then,omitempty"`
}

func (TextInsert) Type() string { return "text.insert" }

func (m TextInsert) MarshalJSON() ([]byte, error) {
	type plain TextInsert
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"text.insert", plain(m)})
}

// Unlock: Desbloquear Windows (modo VPS). El host lo ignora si no está en la pantalla de contraseña: así la contraseña no termina escrita en otra ventana. Solo se manda si stats.locked.
type Unlock struct {
	Password string `json:"password"`
}

func (Unlock) Type() string { return "unlock" }

func (m Unlock) MarshalJSON() ([]byte, error) {
	type plain Unlock
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"unlock", plain(m)})
}

type Shortcut struct {
	Keys []string `json:"keys"`
	Raw *bool `json:"raw,omitempty"`
}

func (Shortcut) Type() string { return "shortcut" }

func (m Shortcut) MarshalJSON() ([]byte, error) {
	type plain Shortcut
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"shortcut", plain(m)})
}

type SysKey struct {
	Key string `json:"key"`
	Down bool `json:"down"`
}

func (SysKey) Type() string { return "sysKey" }

func (m SysKey) MarshalJSON() ([]byte, error) {
	type plain SysKey
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"sysKey", plain(m)})
}

type GestureKind string

const (
	GestureKindMagnify GestureKind = "magnify"
	GestureKindRotate GestureKind = "rotate"
	GestureKindSmartMagnify GestureKind = "smartMagnify"
	GestureKindSwipe GestureKind = "swipe"
	GestureKindDockSwipe GestureKind = "dockSwipe"
)

type GesturePhase string

const (
	GesturePhaseBegan GesturePhase = "began"
	GesturePhaseChanged GesturePhase = "changed"
	GesturePhaseEnded GesturePhase = "ended"
)

type GestureDir string

const (
	GestureDirLeft GestureDir = "left"
	GestureDirRight GestureDir = "right"
	GestureDirUp GestureDir = "up"
	GestureDirDown GestureDir = "down"
)

type Gesture struct {
	Kind GestureKind `json:"kind"`
	Phase GesturePhase `json:"phase"`
	Value *float64 `json:"value,omitempty"`
	Fingers *int `json:"fingers,omitempty"`
	Dir *GestureDir `json:"dir,omitempty"`
}

func (Gesture) Type() string { return "gesture" }

func (m Gesture) MarshalJSON() ([]byte, error) {
	type plain Gesture
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"gesture", plain(m)})
}

type Action struct {
	ID string `json:"id"`
}

func (Action) Type() string { return "action" }

func (m Action) MarshalJSON() ([]byte, error) {
	type plain Action
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"action", plain(m)})
}

type ReleaseAll struct {
}

func (ReleaseAll) Type() string { return "release.all" }

func (m ReleaseAll) MarshalJSON() ([]byte, error) {
	type plain ReleaseAll
	return json.Marshal(struct {
		T string `json:"t"`
		plain
	}{"release.all", plain(m)})
}

// DecodeSignal lee un mensaje del canal signal. Un t desconocido devuelve (nil, nil): se ignora (protocolo.md §5).
func DecodeSignal(data []byte) (Message, error) {
	var head struct {
		T string `json:"t"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	switch head.T {
	case "presence":
		var m Presence
		err := json.Unmarshal(data, &m)
		return m, err
	case "turn":
		var m Turn
		err := json.Unmarshal(data, &m)
		return m, err
	case "join":
		var m Join
		err := json.Unmarshal(data, &m)
		return m, err
	case "sdp":
		var m Sdp
		err := json.Unmarshal(data, &m)
		return m, err
	case "ice":
		var m Ice
		err := json.Unmarshal(data, &m)
		return m, err
	case "bye":
		var m Bye
		err := json.Unmarshal(data, &m)
		return m, err
	}
	return nil, nil
}

// DecodeControl lee un mensaje del canal control. Un t desconocido devuelve (nil, nil): se ignora (protocolo.md §5).
func DecodeControl(data []byte) (Message, error) {
	var head struct {
		T string `json:"t"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	switch head.T {
	case "hello":
		var m Hello
		err := json.Unmarshal(data, &m)
		return m, err
	case "pair.register":
		var m PairRegister
		err := json.Unmarshal(data, &m)
		return m, err
	case "pair.challenge":
		var m PairChallenge
		err := json.Unmarshal(data, &m)
		return m, err
	case "pair.response":
		var m PairResponse
		err := json.Unmarshal(data, &m)
		return m, err
	case "pair.ok":
		var m PairOk
		err := json.Unmarshal(data, &m)
		return m, err
	case "pair.denied":
		var m PairDenied
		err := json.Unmarshal(data, &m)
		return m, err
	case "host.update":
		var m HostUpdate
		err := json.Unmarshal(data, &m)
		return m, err
	case "host.update.state":
		var m HostUpdateState
		err := json.Unmarshal(data, &m)
		return m, err
	case "display.request":
		var m DisplayRequest
		err := json.Unmarshal(data, &m)
		return m, err
	case "video.transport":
		var m VideoTransport
		err := json.Unmarshal(data, &m)
		return m, err
	case "capture.detail":
		var m CaptureDetail
		err := json.Unmarshal(data, &m)
		return m, err
	case "latency.probe":
		var m LatencyProbe
		err := json.Unmarshal(data, &m)
		return m, err
	case "latency.ack":
		var m LatencyAck
		err := json.Unmarshal(data, &m)
		return m, err
	case "latency.report":
		var m LatencyReport
		err := json.Unmarshal(data, &m)
		return m, err
	case "display.list":
		var m DisplayList
		err := json.Unmarshal(data, &m)
		return m, err
	case "display.state":
		var m DisplayState
		err := json.Unmarshal(data, &m)
		return m, err
	case "display.thumbs.get":
		var m DisplayThumbsGet
		err := json.Unmarshal(data, &m)
		return m, err
	case "display.thumbs":
		var m DisplayThumbs
		err := json.Unmarshal(data, &m)
		return m, err
	case "stream.keyframe":
		var m StreamKeyframe
		err := json.Unmarshal(data, &m)
		return m, err
	case "client.log":
		var m ClientLog
		err := json.Unmarshal(data, &m)
		return m, err
	case "stats":
		var m Stats
		err := json.Unmarshal(data, &m)
		return m, err
	case "capabilities":
		var m Capabilities
		err := json.Unmarshal(data, &m)
		return m, err
	case "screenshot.new":
		var m ScreenshotNew
		err := json.Unmarshal(data, &m)
		return m, err
	case "screenshot.get":
		var m ScreenshotGet
		err := json.Unmarshal(data, &m)
		return m, err
	case "audio.set":
		var m AudioSet
		err := json.Unmarshal(data, &m)
		return m, err
	case "file.saved":
		var m FileSaved
		err := json.Unmarshal(data, &m)
		return m, err
	case "file.error":
		var m FileError
		err := json.Unmarshal(data, &m)
		return m, err
	case "clipboard.changed":
		var m ClipboardChanged
		err := json.Unmarshal(data, &m)
		return m, err
	case "clipboard.set":
		var m ClipboardSet
		err := json.Unmarshal(data, &m)
		return m, err
	case "cursor":
		var m Cursor
		err := json.Unmarshal(data, &m)
		return m, err
	}
	return nil, nil
}

// DecodeInput lee un mensaje del canal input. Un t desconocido devuelve (nil, nil): se ignora (protocolo.md §5).
func DecodeInput(data []byte) (Message, error) {
	var head struct {
		T string `json:"t"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	switch head.T {
	case "pointer.sync":
		var m PointerSync
		err := json.Unmarshal(data, &m)
		return m, err
	case "button":
		var m Button
		err := json.Unmarshal(data, &m)
		return m, err
	case "key":
		var m Key
		err := json.Unmarshal(data, &m)
		return m, err
	case "text.insert":
		var m TextInsert
		err := json.Unmarshal(data, &m)
		return m, err
	case "unlock":
		var m Unlock
		err := json.Unmarshal(data, &m)
		return m, err
	case "shortcut":
		var m Shortcut
		err := json.Unmarshal(data, &m)
		return m, err
	case "sysKey":
		var m SysKey
		err := json.Unmarshal(data, &m)
		return m, err
	case "gesture":
		var m Gesture
		err := json.Unmarshal(data, &m)
		return m, err
	case "action":
		var m Action
		err := json.Unmarshal(data, &m)
		return m, err
	case "release.all":
		var m ReleaseAll
		err := json.Unmarshal(data, &m)
		return m, err
	}
	return nil, nil
}

// DecodeMotion lee un mensaje del canal motion. Un t desconocido devuelve (nil, nil): se ignora (protocolo.md §5).
func DecodeMotion(data []byte) (Message, error) {
	var head struct {
		T string `json:"t"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	switch head.T {
	case "move":
		var m Move
		err := json.Unmarshal(data, &m)
		return m, err
	case "moveTo":
		var m MoveTo
		err := json.Unmarshal(data, &m)
		return m, err
	case "scroll":
		var m Scroll
		err := json.Unmarshal(data, &m)
		return m, err
	}
	return nil, nil
}
