package host

import (
	"encoding/json"
	"math"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"

	"github.com/sshlpe/macbook-duo/host-win/internal/dcrypto"
	"github.com/sshlpe/macbook-duo/host-win/internal/input"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

// SessionState: negociando → autenticando → autenticada → cerrada.
type SessionState int

const (
	StateNegotiating SessionState = iota
	StateAuthenticating
	StateAuthenticated
	StateClosed
)

// SessionDeps: lo que la sesión necesita del controlador. Todos los callbacks corren en el loop.
type SessionDeps struct {
	Loop        *Loop
	Store       *store.Store
	HostName    string
	Host        *proto.HostInfo // en pair.ok
	ICEServers  []webrtc.ICEServer
	PairingCode func() *store.PairingCode
	Clipboard   platform.Clipboard
	SendSignal  func(proto.Message)

	OnState          func(*Session)
	OnAuthenticated  func(*Session, proto.Hello)
	OnDisplayRequest func(proto.DisplayRequest)
	OnThumbsRequest  func()
	OnHostUpdate     func(proto.HostUpdateAction, string) // acción, nombre del dispositivo
	OnTransport      func(direct bool, mbps float64)
	OnKeyframe       func()
}

// Session: una conexión con un teléfono. Hasta pair.ok no sale video ni se procesa input (seguridad.md).
type Session struct {
	d SessionDeps

	State      SessionState
	DeviceName string
	reason     string

	pc       *webrtc.PeerConnection
	control  *webrtc.DataChannel
	Video    *webrtc.DataChannel
	Track    *webrtc.TrackLocalStaticSample
	iceQueue []webrtc.ICECandidateInit

	hello     *proto.Hello
	deviceID  string
	nonce     string
	denied    bool
	authTimer *time.Timer
	timers    []*time.Timer

	Injector   *input.Injector
	lastCursor struct {
		x, y  float64
		shape string
		sent  bool
	}
	clipSeq   uint32
	relayed   atomic.Bool
	backend   input.Backend
	unlocking bool
	ViewportW int
	ViewportH int
}

// Por TURN se paga cada GB: el video baja a este tope.
const relayMaxBps = 3_000_000

// NewSession crea la conexión y manda la oferta (el host ofrece: es quien envía el video).
func NewSession(d SessionDeps) *Session {
	s := &Session{d: d}
	if err := s.start(); err != nil {
		s.Close("no se pudo crear la conexión: " + err.Error())
	}
	return s
}

func (s *Session) setState(st SessionState) {
	if s.State == st {
		return
	}
	s.State = st
	if s.d.OnState != nil {
		s.d.OnState(s)
	}
}

// Reason: por qué se cerró.
func (s *Session) Reason() string { return s.reason }

// Authenticated: ya pasó el pairing.
func (s *Session) Authenticated() bool { return s.State == StateAuthenticated }

// RelayCap: el tope de bitrate por TURN, o 0 si la ruta es directa. Se lee desde el pipeline.
func (s *Session) RelayCap() int {
	if s.relayed.Load() {
		return relayMaxBps
	}
	return 0
}

func (s *Session) start() error {
	m := &webrtc.MediaEngine{}
	fb := []webrtc.RTCPFeedback{{Type: "nack"}, {Type: "nack", Parameter: "pli"}, {Type: "ccm", Parameter: "fir"}}
	// openh264 produce Constrained Baseline; level-asymmetry deja que el teléfono decodifique niveles altos.
	if err := m.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{
		MimeType: webrtc.MimeTypeH264, ClockRate: 90000,
		SDPFmtpLine:  "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
		RTCPFeedback: fb,
	}, PayloadType: 102}, webrtc.RTPCodecTypeVideo); err != nil {
		return err
	}
	ir := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(m, ir); err != nil {
		return err
	}
	api := webrtc.NewAPI(webrtc.WithMediaEngine(m), webrtc.WithInterceptorRegistry(ir))
	ice := s.d.ICEServers
	if len(ice) == 0 {
		ice = []webrtc.ICEServer{{URLs: []string{"stun:stun.cloudflare.com:3478"}}}
	}
	pc, err := api.NewPeerConnection(webrtc.Configuration{ICEServers: ice})
	if err != nil {
		return err
	}
	s.pc = pc

	ch := func(spec proto.ChannelSpec) *webrtc.DataChannel {
		neg, id, ord := true, spec.ID, spec.Ordered
		init := &webrtc.DataChannelInit{Negotiated: &neg, ID: &id, Ordered: &ord, MaxRetransmits: spec.MaxRetransmits}
		dc, err := pc.CreateDataChannel(spec.Name, init)
		if err != nil {
			logx.Printf("canal %s: %v", spec.Name, err)
			return nil
		}
		label := spec.Name
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			if msg.IsString {
				data := msg.Data
				s.d.Loop.Post(func() { s.onChannelMessage(label, data) })
			}
		})
		return dc
	}
	s.control = ch(proto.ChannelControl)
	ch(proto.ChannelInput)
	ch(proto.ChannelMotion)
	s.Video = ch(proto.ChannelVideo)

	s.Track, err = webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264}, "video", "screen")
	if err != nil {
		return err
	}
	tr, err := pc.AddTransceiverFromTrack(s.Track, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionSendonly})
	if err != nil {
		return err
	}
	go s.readRTCP(tr.Sender())

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		j := c.ToJSON()
		ic := proto.IceCandidate{Candidate: j.Candidate, SdpMid: j.SDPMid, UsernameFragment: j.UsernameFragment}
		if j.SDPMLineIndex != nil {
			v := int(*j.SDPMLineIndex)
			ic.SdpMLineIndex = &v
		}
		s.d.Loop.Post(func() { s.d.SendSignal(proto.Ice{Candidate: ic}) })
	})
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		s.d.Loop.Post(func() {
			switch st {
			case webrtc.PeerConnectionStateFailed:
				s.Close("WebRTC falló")
			case webrtc.PeerConnectionStateClosed:
				s.Close("WebRTC cerrado")
			case webrtc.PeerConnectionStateDisconnected:
				logx.Printf("WebRTC desconectado (puede recuperarse)")
			case webrtc.PeerConnectionStateConnected:
				logx.Printf("WebRTC conectado%s", s.routeDescription())
			}
		})
	})
	// Archivos del teléfono (canales "file:<id>"): todavía no en Windows; se avisa y se cierra.
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		label := dc.Label()
		if !strings.HasPrefix(label, "file:") {
			return
		}
		id := label[5:]
		if len(id) > 64 {
			id = id[:64]
		}
		dc.OnOpen(func() { _ = dc.Close() })
		s.d.Loop.Post(func() {
			if s.Authenticated() {
				s.SendControl(proto.FileError{ID: id, Reason: "Enviar archivos todavía no funciona en Windows"})
			}
		})
	})

	// Toda la sesión, incluida la autenticación, tiene que terminar a tiempo.
	s.authTimer = s.d.Loop.After(30*time.Second, func() {
		if !s.Authenticated() {
			s.deny(proto.PairDeniedReasonTimeout)
		}
	})

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return err
	}
	if err := pc.SetLocalDescription(offer); err != nil {
		return err
	}
	s.d.SendSignal(proto.Sdp{Sdp: proto.SessionDescription{Type: proto.SessionDescriptionTypeOffer, Sdp: offer.SDP}})
	return nil
}

// Los PLI/FIR del teléfono (pista de WebRTC) piden un keyframe.
func (s *Session) readRTCP(sender *webrtc.RTPSender) {
	for {
		pkts, _, err := sender.ReadRTCP()
		if err != nil {
			return
		}
		for _, p := range pkts {
			switch p.(type) {
			case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
				s.d.Loop.Post(func() {
					if s.Authenticated() && s.d.OnKeyframe != nil {
						s.d.OnKeyframe()
					}
				})
			}
		}
	}
}

// HandleSignal: sdp e ice del teléfono, reenviados por el Durable Object.
func (s *Session) HandleSignal(m proto.Message) {
	if s.pc == nil || s.State == StateClosed {
		return
	}
	switch m := m.(type) {
	case proto.Sdp:
		if m.Sdp.Type != proto.SessionDescriptionTypeAnswer {
			return
		}
		// Una respuesta a una oferta anterior (sesión ya reemplazada) se ignora.
		if s.pc.SignalingState() != webrtc.SignalingStateHaveLocalOffer {
			logx.Printf("respuesta fuera de lugar, ignorada")
			return
		}
		if err := s.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: m.Sdp.Sdp}); err != nil {
			s.Close("setRemoteDescription: " + err.Error())
			return
		}
		for _, c := range s.iceQueue {
			_ = s.pc.AddICECandidate(c)
		}
		s.iceQueue = nil
	case proto.Ice:
		if m.Candidate.Candidate == "" {
			return
		}
		c := webrtc.ICECandidateInit{Candidate: m.Candidate.Candidate, SDPMid: m.Candidate.SdpMid, UsernameFragment: m.Candidate.UsernameFragment}
		if m.Candidate.SdpMLineIndex != nil {
			v := uint16(*m.Candidate.SdpMLineIndex)
			c.SDPMLineIndex = &v
		}
		if s.pc.RemoteDescription() == nil {
			s.iceQueue = append(s.iceQueue, c)
		} else if err := s.pc.AddICECandidate(c); err != nil {
			logx.Printf("candidato ICE rechazado: %v", err)
		}
	}
}

// Close termina la sesión (idempotente).
func (s *Session) Close(reason string) {
	if s.State == StateClosed {
		return
	}
	s.reason = reason
	if s.authTimer != nil {
		s.authTimer.Stop()
	}
	for _, t := range s.timers {
		t.Stop()
	}
	if s.Injector != nil {
		s.Injector.ReleaseAll() // nunca dejar un botón ni una tecla apretados en el PC
		s.Injector = nil
	}
	if s.pc != nil {
		pc := s.pc
		go func() { _ = pc.Close() }() // puede tardar (DTLS close): fuera del loop
	}
	logx.Printf("sesión cerrada: %s", reason)
	s.setState(StateClosed)
}

// SendControl manda un mensaje por el canal control.
func (s *Session) SendControl(m proto.Message) {
	if s.control == nil || s.control.ReadyState() != webrtc.DataChannelStateOpen {
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	_ = s.control.SendText(string(b))
}

func (s *Session) onChannelMessage(label string, data []byte) {
	if s.State == StateClosed {
		return
	}
	switch label {
	case proto.ChannelControl.Name:
		m, err := proto.DecodeControl(data)
		if err == nil && m != nil {
			s.handleControl(m)
		}
	case proto.ChannelInput.Name, proto.ChannelMotion.Name:
		// Antes de autenticar, input y motion se descartan siempre.
		if !s.Authenticated() || s.Injector == nil {
			return
		}
		var m proto.Message
		var err error
		if label == proto.ChannelMotion.Name {
			m, err = proto.DecodeMotion(data)
		} else {
			m, err = proto.DecodeInput(data)
		}
		if u, ok := m.(proto.Unlock); ok && err == nil {
			s.unlock(u.Password)
		} else if err == nil && m != nil {
			s.Injector.Handle(m)
		}
	}
}

// unlock escribe la contraseña de Windows. Se comprueba dos veces que esté en la pantalla de contraseña, la última
// justo antes de escribir. Un solo intento por mensaje: Windows bloquea la cuenta tras varios fallidos.
func (s *Session) unlock(password string) {
	if s.unlocking || password == "" || len(password) > 512 {
		return
	}
	if !platform.AtLogon() {
		logx.Printf("desbloquear: no está en la pantalla de contraseña")
		return
	}
	s.unlocking = true
	s.Injector.ReleaseAll()
	s.backend.SecureAttention()
	raw := true
	// at sigue solo si todavía está en la pantalla de contraseña.
	at := func(d time.Duration, f func()) {
		s.d.Loop.After(d, func() {
			if !s.Authenticated() || !platform.AtLogon() {
				s.unlocking = false
				logx.Printf("desbloquear: ya no está en la pantalla de contraseña")
				return
			}
			f()
		})
	}
	at(2500*time.Millisecond, func() { // lo que tarda en aparecer el campo
		// Después de un error hay un aviso con un botón OK, que Ctrl+Alt+Supr no cierra: Espacio lo aprieta. Si no lo
		// hay, el espacio queda en el campo, que se vacía antes de escribir.
		s.Injector.Handle(proto.Shortcut{Keys: []string{"Space"}, Raw: &raw})
		at(700*time.Millisecond, func() {
			s.unlocking = false
			s.Injector.Handle(proto.Shortcut{Keys: []string{"ctrl", "KeyA"}, Raw: &raw})
			s.Injector.Handle(proto.Shortcut{Keys: []string{"Backspace"}, Raw: &raw})
			enter := proto.TextInsertThenEnter
			s.Injector.Handle(proto.TextInsert{Text: password, Then: &enter})
		})
	})
}

// --- autenticación (canal control) ---

func (s *Session) handleControl(msg proto.Message) {
	if s.denied {
		return // un rechazo es definitivo
	}
	switch m := msg.(type) {
	case proto.Hello:
		if m.V != proto.ProtocolVersion {
			s.deny(proto.PairDeniedReasonVersion)
			return
		}
		s.hello = &m
		s.deviceID = m.DeviceID
		s.ViewportW = int(m.Client.Viewport.W * m.Client.Dpr)
		s.ViewportH = int(m.Client.Viewport.H * m.Client.Dpr)
		s.setState(StateAuthenticating)
		logx.Printf("hello de %.8s… viewport %.0f×%.0f @%.1fx, %s", m.DeviceID, m.Client.Viewport.W, m.Client.Viewport.H, m.Client.Dpr, m.Client.Posture)
		if _, ok := s.d.Store.Device(m.DeviceID); ok {
			s.sendChallenge()
		} else {
			// Desconocido: el pair.register viaja justo detrás del hello. Si no llega, se rechaza pronto.
			s.timers = append(s.timers, s.d.Loop.After(3*time.Second, func() {
				if s.nonce == "" && !s.Authenticated() {
					s.deny(proto.PairDeniedReasonUnknownDevice)
				}
			}))
		}

	case proto.PairRegister:
		if m.DeviceID != s.deviceID || s.deviceID == "" {
			s.deny(proto.PairDeniedReasonUnknownDevice)
			return
		}
		// Ya registrado con la misma clave (el teléfono no alcanzó a guardar pair.ok): solo se verifica la firma.
		if known, ok := s.d.Store.Device(m.DeviceID); ok && known.PublicKey == m.PublicKey {
			if s.nonce == "" {
				s.sendChallenge()
			}
			return
		}
		code := s.d.PairingCode()
		if code == nil || !code.Consume(m.Code) {
			logx.Printf("pairing rechazado: código inválido o vencido")
			s.deny(proto.PairDeniedReasonBadCode)
			return
		}
		spki, err := dcrypto.FromB64URL(m.PublicKey)
		if err != nil {
			s.deny(proto.PairDeniedReasonBadSignature)
			return
		}
		if _, err := dcrypto.ParsePublicKey(spki); err != nil {
			s.deny(proto.PairDeniedReasonBadSignature)
			return
		}
		name := m.Name
		if r := []rune(name); len(r) > 60 {
			name = string(r[:60])
		}
		if err := s.d.Store.Add(store.Device{DeviceID: m.DeviceID, Name: name, PublicKey: m.PublicKey, AddedAt: time.Now()}); err != nil {
			logx.Printf("no se pudo guardar el dispositivo: %v", err)
		}
		logx.Printf("dispositivo emparejado: %s", name)
		s.sendChallenge()

	case proto.PairResponse:
		if s.Authenticated() {
			return // no se re-autentica una sesión abierta
		}
		dev, ok := s.d.Store.Device(m.DeviceID)
		if s.nonce == "" || m.DeviceID != s.deviceID || !ok {
			s.deny(proto.PairDeniedReasonUnknownDevice)
			return
		}
		spki, err1 := dcrypto.FromB64URL(dev.PublicKey)
		sig, err2 := dcrypto.FromB64URL(m.Sig)
		if err1 != nil || err2 != nil {
			s.deny(proto.PairDeniedReasonUnknownDevice)
			return
		}
		var hostFP, viewerFP string
		if ld := s.pc.LocalDescription(); ld != nil {
			hostFP = dcrypto.Fingerprint(ld.SDP)
		}
		if rd := s.pc.RemoteDescription(); rd != nil {
			viewerFP = dcrypto.Fingerprint(rd.SDP)
		}
		if hostFP == "" || viewerFP == "" {
			s.deny(proto.PairDeniedReasonFingerprint)
			return
		}
		if !dcrypto.Verify(spki, sig, dcrypto.AuthMessage(s.nonce, viewerFP, hostFP)) {
			logx.Printf("firma inválida de %s", dev.Name)
			s.deny(proto.PairDeniedReasonBadSignature)
			return
		}
		s.nonce = ""
		s.authTimer.Stop()
		s.d.Store.Touch(dev.DeviceID)
		s.SendControl(proto.PairOk{HostName: &s.d.HostName, Host: s.d.Host})
		s.DeviceName = dev.Name
		logx.Printf("autenticado: %s", dev.Name)
		s.setState(StateAuthenticated)
		s.startAuthenticated()

	case proto.HostUpdate:
		if s.Authenticated() && s.d.OnHostUpdate != nil {
			s.d.OnHostUpdate(m.Action, s.DeviceName)
		}
	case proto.DisplayRequest:
		if s.Authenticated() && s.d.OnDisplayRequest != nil {
			s.d.OnDisplayRequest(m)
		}
	case proto.DisplayThumbsGet:
		if s.Authenticated() && s.d.OnThumbsRequest != nil {
			s.d.OnThumbsRequest()
		}
	case proto.VideoTransport:
		if s.Authenticated() && s.d.OnTransport != nil {
			mbps := 20.0
			if m.Mbps != nil {
				mbps = *m.Mbps
			}
			s.d.OnTransport(m.Mode == proto.VideoTransportModeDirect, mbps)
		}
	case proto.StreamKeyframe:
		if s.Authenticated() && s.d.OnKeyframe != nil {
			s.d.OnKeyframe()
		}
	case proto.ClipboardSet:
		if !s.Authenticated() || len(m.Text) > maxClipboard {
			return
		}
		if s.d.Clipboard.SetText(m.Text) {
			s.clipSeq = s.d.Clipboard.Seq() // no devolverle al teléfono su propio texto
		}
		paste := m.Paste != nil && *m.Paste
		logx.Printf("portapapeles: %d caracteres del teléfono%s", len([]rune(m.Text)), map[bool]string{true: ", pegados"}[paste])
		if paste && s.Injector != nil {
			s.Injector.Handle(proto.Shortcut{Keys: []string{"meta", "KeyV"}})
		}
	case proto.Stats:
		// Lo que ve el teléfono: al log solo si algo anda mal (la línea del host ya va cada segundo).
		if m.RttMs != nil && *m.RttMs > 150 {
			logx.Printf("rx: rtt %.0f ms", *m.RttMs)
		}
	case proto.ClientLog:
		// Lo que anotó el teléfono desde la última conexión: por qué se cortó, visto desde su lado.
		if s.Authenticated() {
			for _, e := range m.Events[:min(len(m.Events), 60)] {
				logx.Printf("teléfono: %s", cleanLog(e))
			}
		}
	case proto.LatencyProbe:
		// La prueba de latencia dibuja un cuadro en la pantalla del Mac; en Windows no está: se contesta igual
		// para que la PWA mida la ida y vuelta de la red.
		if s.Authenticated() {
			s.SendControl(proto.LatencyAck{ID: m.ID, Size: 0})
		}
	}
}

const maxClipboard = 256 * 1024

// cleanLog deja un texto del teléfono en una sola línea corta, sin caracteres de control.
func cleanLog(s string) string {
	r := []rune(s)
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return -1
		}
		return c
	}, string(r[:min(len(r), 200)]))
}

func (s *Session) sendChallenge() {
	s.nonce = dcrypto.B64URL(dcrypto.RandomBytes(32))
	s.SendControl(proto.PairChallenge{Nonce: s.nonce})
}

func (s *Session) deny(reason proto.PairDeniedReason) {
	if s.denied {
		return
	}
	s.denied = true
	s.nonce = ""
	s.SendControl(proto.PairDenied{Reason: reason})
	s.d.Loop.After(500*time.Millisecond, func() { s.Close("denegado: " + string(reason)) })
}

// --- después de autenticar: input, cursor y portapapeles ---

func (s *Session) startAuthenticated() {
	disp := platform.Displays()
	var d platform.Display
	if len(disp) > 0 {
		d = disp[0]
	}
	s.backend = platform.NewInputBackend()
	s.Injector = input.New(s.backend, d.Bounds, d.Scale)
	s.lastCursor.sent = false
	s.pollCursor(true)
	s.every(50*time.Millisecond, func() { s.pollCursor(false) })

	if t, ok := s.d.Clipboard.Text(); ok && len(t) <= maxClipboard {
		s.SendControl(proto.ClipboardChanged{Text: t})
	}
	s.clipSeq = s.d.Clipboard.Seq()
	s.every(500*time.Millisecond, s.pollClipboard)
	s.every(2*time.Second, s.checkRoute)
	if s.d.OnAuthenticated != nil && s.hello != nil {
		s.d.OnAuthenticated(s, *s.hello)
	}
}

// every repite f en el loop mientras la sesión siga abierta (al cerrarse, el próximo tick no se rearma).
func (s *Session) every(d time.Duration, f func()) {
	var tick func()
	tick = func() {
		if s.State == StateClosed {
			return
		}
		f()
		s.d.Loop.After(d, tick)
	}
	s.d.Loop.After(d, tick)
}

// Retarget: la pantalla transmitida cambió; el input apunta a ella.
func (s *Session) Retarget(d platform.Display) {
	if s.Injector == nil {
		return
	}
	s.Injector.Retarget(d.Bounds, d.Scale)
	s.pollCursor(true)
}

// El teléfono dibuja el cursor él mismo (sin esperar al video). Se le avisa de cambios de forma y de
// movimientos que no vinieron de él (mouse físico, apps que mueven el cursor).
func (s *Session) pollCursor(force bool) {
	in := s.Injector
	if in == nil {
		return
	}
	x, y, ok := s.backend.CursorPos()
	if !ok {
		return
	}
	shape := platform.CursorShapeNow()
	lx, ly, at := in.LastInjected()
	moved := math.Hypot(float64(x-lx), float64(y-ly)) > 1
	external := moved && time.Since(at) > 300*time.Millisecond // en esa ventana el sistema todavía refleja lo nuestro
	if external {
		in.Adopt(x, y)
	}
	if !force && !external && s.lastCursor.sent && shape == s.lastCursor.shape {
		return
	}
	px, py := x, y
	if !external && !force {
		px, py = lx, ly
	}
	a := in.Area()
	nx := float64(px-a.X) / float64(max(a.W, 1))
	ny := float64(py-a.Y) / float64(max(a.H, 1))
	s.lastCursor.x, s.lastCursor.y, s.lastCursor.shape, s.lastCursor.sent = nx, ny, shape, true
	s.SendControl(proto.Cursor{X: nx, Y: ny, Shape: shape})
}

func (s *Session) pollClipboard() {
	seq := s.d.Clipboard.Seq()
	if seq == s.clipSeq {
		return
	}
	s.clipSeq = seq
	if t, ok := s.d.Clipboard.Text(); ok && len(t) <= maxClipboard {
		s.SendControl(proto.ClipboardChanged{Text: t})
	}
}

// checkRoute: si la ruta elegida pasa por TURN, el video baja de tope (se paga por GB).
func (s *Session) checkRoute() {
	r := s.isRelayed()
	if r != s.relayed.Load() {
		s.relayed.Store(r)
		if r {
			logx.Printf("ruta por relevo TURN: video limitado a %d Mbps", relayMaxBps/1_000_000)
		} else {
			logx.Printf("ruta directa: video sin límite de relevo")
		}
	}
}

func (s *Session) isRelayed() bool {
	if s.pc == nil {
		return false
	}
	sctp := s.pc.SCTP()
	if sctp == nil || sctp.Transport() == nil || sctp.Transport().ICETransport() == nil {
		return false
	}
	pair, err := sctp.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || pair == nil {
		return false
	}
	return pair.Local.Typ == webrtc.ICECandidateTypeRelay || pair.Remote.Typ == webrtc.ICECandidateTypeRelay
}

func (s *Session) routeDescription() string {
	if s.pc == nil || s.pc.SCTP() == nil || s.pc.SCTP().Transport() == nil {
		return ""
	}
	pair, err := s.pc.SCTP().Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || pair == nil {
		return ""
	}
	return " (" + pair.Local.Typ.String() + " ↔ " + pair.Remote.Typ.String() + ")"
}
