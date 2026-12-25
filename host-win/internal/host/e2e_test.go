//go:build darwin

package host

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/sshlpe/macbook-duo/host-win/internal/dcrypto"
	"github.com/sshlpe/macbook-duo/host-win/internal/h264"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

// fakeSignal: el "Durable Object" de la prueba. Lo que manda el host le llega al viewer y viceversa.
type fakeSignal struct{ toViewer chan proto.Message }

func (f *fakeSignal) Send(m proto.Message) { f.toViewer <- m }
func (f *fakeSignal) Stop()                {}

// viewer hace lo mismo que web/src/lib/session.ts: canales negociados, hello, pair.register, firma.
type viewer struct {
	t        *testing.T
	pc       *webrtc.PeerConnection
	control  *webrtc.DataChannel
	input    *webrtc.DataChannel
	key      *ecdsa.PrivateKey
	deviceID string
	code     string
	events   chan any
}

func newViewer(t *testing.T, code string) *viewer {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	v := &viewer{t: t, pc: pc, key: key, deviceID: "11111111-2222-3333-4444-555555555555", code: code, events: make(chan any, 256)}
	mk := func(spec proto.ChannelSpec) *webrtc.DataChannel {
		neg, id, ord := true, spec.ID, spec.Ordered
		dc, err := pc.CreateDataChannel(spec.Name, &webrtc.DataChannelInit{Negotiated: &neg, ID: &id, Ordered: &ord, MaxRetransmits: spec.MaxRetransmits})
		if err != nil {
			t.Fatal(err)
		}
		return dc
	}
	v.control = mk(proto.ChannelControl)
	v.input = mk(proto.ChannelInput)
	mk(proto.ChannelMotion)
	video := mk(proto.ChannelVideo)
	v.control.OnOpen(func() {
		v.send(proto.Hello{V: proto.ProtocolVersion, DeviceID: v.deviceID, Client: proto.ClientInfo{
			Viewport: proto.Size{W: 400, H: 300}, Dpr: 2, Posture: proto.ClientInfoPostureUnknown}})
		spki, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
		v.send(proto.PairRegister{DeviceID: v.deviceID, Name: "Teléfono de prueba", PublicKey: dcrypto.B64URL(spki), Code: v.code})
	})
	v.control.OnMessage(func(msg webrtc.DataChannelMessage) {
		m, err := proto.DecodeControl(msg.Data)
		if err != nil || m == nil {
			return
		}
		if ch, ok := m.(proto.PairChallenge); ok {
			v.respond(ch.Nonce)
		}
		v.events <- m
	})
	video.OnMessage(func(msg webrtc.DataChannelMessage) { v.events <- append([]byte(nil), msg.Data...) })
	return v
}

func (v *viewer) send(m proto.Message) {
	b, _ := json.Marshal(m)
	if err := v.control.SendText(string(b)); err != nil {
		v.t.Error(err)
	}
}

func (v *viewer) respond(nonce string) {
	viewerFP := dcrypto.Fingerprint(v.pc.LocalDescription().SDP)
	hostFP := dcrypto.Fingerprint(v.pc.RemoteDescription().SDP)
	h := sha256.Sum256(dcrypto.AuthMessage(nonce, viewerFP, hostFP))
	r, s, _ := ecdsa.Sign(rand.Reader, v.key, h[:])
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	v.send(proto.PairResponse{DeviceID: v.deviceID, Sig: dcrypto.B64URL(sig)})
}

// connect: el host completo contra un viewer nuevo, con un "Durable Object" en memoria entre los dos.
func connect(t *testing.T, fu *fakeUpdater) (*Controller, *store.Store, *viewer) {
	t.Helper()
	if _, err := os.Stat("/opt/homebrew/lib/libopenh264.dylib"); err != nil {
		t.Skip("sin openh264")
	}
	if err := h264.Load("/opt/homebrew/lib/libopenh264.dylib"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DUO_STORE_DIR", t.TempDir())
	st, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	server, _ := url.Parse("https://ejemplo.workers.dev")
	c := NewController(server, st)
	c.Version = "0.1.0"
	c.Updater = fu
	sig := &fakeSignal{toViewer: make(chan proto.Message, 256)}
	c.sig = sig
	go c.Loop.Run()

	c.code = store.NewPairingCode()
	v := newViewer(t, c.code.Code)
	v.pc.OnICECandidate(func(cand *webrtc.ICECandidate) {
		if cand == nil {
			return
		}
		j := cand.ToJSON()
		ic := proto.IceCandidate{Candidate: j.Candidate, SdpMid: j.SDPMid}
		if j.SDPMLineIndex != nil {
			i := int(*j.SDPMLineIndex)
			ic.SdpMLineIndex = &i
		}
		c.Loop.Post(func() { c.onSignal(proto.Ice{Candidate: ic}) })
	})
	// El "Durable Object": reenvía lo del host al viewer.
	go func() {
		for m := range sig.toViewer {
			switch m := m.(type) {
			case proto.Sdp:
				if err := v.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: m.Sdp.Sdp}); err != nil {
					t.Error(err)
					return
				}
				ans, _ := v.pc.CreateAnswer(nil)
				_ = v.pc.SetLocalDescription(ans)
				c.Loop.Post(func() {
					c.onSignal(proto.Sdp{Sdp: proto.SessionDescription{Type: proto.SessionDescriptionTypeAnswer, Sdp: ans.SDP}})
				})
			case proto.Ice:
				ci := webrtc.ICECandidateInit{Candidate: m.Candidate.Candidate, SDPMid: m.Candidate.SdpMid}
				_ = v.pc.AddICECandidate(ci)
			}
		}
	}()
	c.Loop.Post(func() { c.onSignal(proto.Join{ViewerID: "v1"}) })
	return c, st, v
}

func TestEndToEndPairingAndDirectVideo(t *testing.T) {
	t.Setenv("DUO_DISPLAYS", "2")
	fu := &fakeUpdater{}
	c, st, v := connect(t, fu)

	deadline := time.After(20 * time.Second)
	var gotOK, gotState, gotDisplays, gotUpdate, gotKey, asked, gotSecond bool
	thumbs := map[int]bool{}
	// Con lo básico listo, el selector de pantallas: miniaturas y cambio al segundo monitor.
	askSecond := func() {
		asked = true
		two := 2
		v.send(proto.DisplayThumbsGet{})
		v.send(proto.DisplayRequest{Mode: proto.DisplayRequestModeMirror, Px: proto.Size{W: 800, H: 600}, UiScale: 1, Fps: 60, Target: &two})
	}
	finish := func() {
		c.Disconnect()
		time.Sleep(200 * time.Millisecond)
		if d, ok := st.Device(v.deviceID); !ok || d.Name != "Teléfono de prueba" {
			t.Fatal("el dispositivo no quedó guardado")
		}
	}
	chunks := map[uint16][]byte{}
	var keySeq uint32
	for {
		select {
		case <-deadline:
			t.Fatalf("tiempo agotado: pair.ok=%v display.state=%v display.list=%v host.update.state=%v miniaturas=%d segundo=%v", gotOK, gotState, gotDisplays, gotUpdate, len(thumbs), gotSecond)
		case e := <-v.events:
			switch m := e.(type) {
			case proto.PairDenied:
				t.Fatalf("pair.denied: %s", m.Reason)
			case proto.PairOk:
				gotOK = true
				if m.Host == nil || m.Host.Platform != proto.HostInfoPlatformWindows || m.Host.Version != "0.1.0" ||
					m.Host.Rev != proto.ProtocolRevision || m.Host.CanUpdate == nil || !*m.Host.CanUpdate {
					t.Fatalf("pair.ok.host = %+v", m.Host)
				}
				v.send(proto.HostUpdate{Action: proto.HostUpdateActionCheck})
				mbps := 10.0
				v.send(proto.VideoTransport{Mode: proto.VideoTransportModeDirect, Mbps: &mbps})
				// Un atajo: llega al backend de desarrollo (solo log), pero recorre input → inyector.
				b, _ := json.Marshal(proto.Shortcut{Keys: []string{"meta", "KeyC"}})
				_ = v.input.SendText(string(b))
			case proto.DisplayState:
				gotState = true
				if asked && m.DisplayID == 2 {
					if m.Px.W != 750 || m.Px.H != 600 {
						t.Errorf("segundo monitor: px = %vx%v, se esperaba 750x600", m.Px.W, m.Px.H)
					}
					gotSecond = true
					if len(thumbs) == 2 {
						finish()
						return
					}
					continue
				}
				if m.Px.W != 800 || m.Px.H != 450 {
					t.Errorf("display.state px = %vx%v, se esperaba 800x450 (1920x1080 dentro de 800x600)", m.Px.W, m.Px.H)
				}
			case proto.HostUpdateState:
				if m.State == proto.HostUpdateStateStateAvailable {
					if m.Version == nil || *m.Version != "0.2.0" || fu.device != "Teléfono de prueba" {
						t.Fatalf("host.update.state = %+v (dispositivo %q)", m, fu.device)
					}
					gotUpdate = true
					if gotKey {
						askSecond()
					}
				}
			case proto.DisplayList:
				gotDisplays = len(m.Displays) == 2
				if gotDisplays && (m.Displays[1].Frame == nil || m.Displays[1].Frame.X != -1280) {
					t.Fatalf("frame del segundo monitor = %+v", m.Displays[1].Frame)
				}
			case proto.DisplayThumbs:
				for _, th := range m.Thumbs {
					if raw, err := base64.StdEncoding.DecodeString(th.Jpeg); err != nil || !bytes.HasPrefix(raw, []byte{0xff, 0xd8}) || th.W != 360 {
						t.Fatalf("miniatura %d inválida (%d px, %v)", th.ID, th.W, err)
					}
					thumbs[th.ID] = true
				}
				if gotSecond && len(thumbs) == 2 {
					finish()
					return
				}
			case []byte:
				if len(m) < directHeader {
					t.Fatal("trozo corto")
				}
				seq := binary.LittleEndian.Uint32(m[0:])
				idx := binary.LittleEndian.Uint16(m[4:])
				total := binary.LittleEndian.Uint16(m[6:])
				if m[8]&1 == 1 && keySeq == 0 {
					keySeq = seq
				}
				if seq != keySeq {
					continue
				}
				chunks[idx] = m[directHeader:]
				if len(chunks) == int(total) {
					var au []byte
					for i := range total {
						au = append(au, chunks[i]...)
					}
					if !bytes.HasPrefix(au, []byte{0, 0, 0, 1}) || au[4]&0x1f != 7 {
						t.Fatalf("el keyframe no empieza con SPS en Annex B: % x", au[:8])
					}
					if !gotOK || !gotState || !gotDisplays {
						t.Fatalf("video antes de tiempo: ok=%v state=%v list=%v", gotOK, gotState, gotDisplays)
					}
					t.Logf("keyframe de %d bytes en %d trozos", len(au), total)
					gotKey, keySeq = true, ^uint32(0)
					if gotUpdate {
						askSecond()
					}
				}
			}
		}
	}
}

type fakeUpdater struct{ device string }

func (*fakeUpdater) CanUpdate() bool { return true }
func (f *fakeUpdater) Remote(a proto.HostUpdateAction, device string, report func(proto.HostUpdateState)) {
	f.device = device
	report(proto.HostUpdateState{State: proto.HostUpdateStateStateChecking})
	v := "0.2.0"
	report(proto.HostUpdateState{State: proto.HostUpdateStateStateAvailable, Version: &v})
}

// Lo que pasa en una VPS: se cierra Escritorio remoto (queda un monitor que no se puede capturar), el escritorio
// vuelve a la consola y después se bloquea. La sesión no se corta: el latido sigue y dice por qué no hay imagen.
func TestDisplayLostAndBack(t *testing.T) {
	t.Setenv("DUO_DISPLAYS", "none")
	c, _, v := connect(t, &fakeUpdater{})
	defer c.Disconnect()

	// waitFor lee mensajes hasta que ok acepte uno; entre latidos no puede pasar más de lo que espera el teléfono.
	waitFor := func(what string, ok func(any) bool) {
		t.Helper()
		deadline, beat := time.After(20*time.Second), time.Now()
		for {
			select {
			case <-deadline:
				t.Fatalf("no llegó: %s", what)
			case e := <-v.events:
				if _, is := e.(proto.Stats); is {
					if gap := time.Since(beat); gap > 4*time.Second {
						t.Fatalf("%s: %v sin latido", what, gap)
					}
					beat = time.Now()
				}
				if ok(e) {
					return
				}
			}
		}
	}
	problem := func(want proto.StatsProblem) func(any) bool {
		return func(e any) bool {
			st, is := e.(proto.Stats)
			return is && st.Problem != nil && *st.Problem == want
		}
	}
	state := func(id int, w float64) func(any) bool {
		return func(e any) bool {
			d, is := e.(proto.DisplayState)
			return is && d.DisplayID == id && d.Pt.W == w
		}
	}
	healthy := func(e any) bool {
		st, is := e.(proto.Stats)
		return is && st.Problem == nil && st.Fps != nil && *st.Fps > 0
	}

	waitFor("pair.ok", func(e any) bool { _, is := e.(proto.PairOk); return is })
	mbps := 10.0
	v.send(proto.VideoTransport{Mode: proto.VideoTransportModeDirect, Mbps: &mbps})
	v.send(proto.DisplayRequest{Mode: proto.DisplayRequestModeMirror, Px: proto.Size{W: 800, H: 600}, UiScale: 1, Fps: 60})
	waitFor("sin monitores: aviso", problem(proto.StatsProblemNoDisplay))

	os.Setenv("DUO_DISPLAYS", "1") // entra por Escritorio remoto
	waitFor("aparece un monitor", state(1, 1920))
	waitFor("video", healthy)

	os.Setenv("DUO_DISPLAYS", "ghost") // cierra Escritorio remoto
	waitFor("monitor ficticio: aviso", problem(proto.StatsProblemNoDisplay))

	os.Setenv("DUO_DISPLAYS", "console") // tscon
	waitFor("la consola", state(5, 1024))
	waitFor("video de la consola", healthy)

	os.Setenv("DUO_DISPLAYS", "2") // vuelve a cambiar, y a la vez...
	waitFor("otro monitor", state(1, 1920))
	os.Setenv("DUO_DISPLAYS", "locked") // ...se bloquea
	c.Loop.Post(func() { c.pipeline.Configure(c.cfg) })
	waitFor("bloqueado: aviso", problem(proto.StatsProblemBlocked))
}
