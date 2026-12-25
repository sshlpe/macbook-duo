package host

// Prueba del modo VPS contra el servicio instalado de verdad (scripts/probar-modo-vps.ps1). Un Worker falso en
// esta máquina y un teléfono simulado. Bloquea y desconecta la sesión: solo corre con TINYBOOK_VPS=1.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/pion/webrtc/v4"
	"golang.org/x/sys/windows"

	"github.com/sshlpe/macbook-duo/host-win/internal/dcrypto"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

const vpsAddr = "127.0.0.1:8787"

func vpsOnly(t *testing.T) (out string) {
	if os.Getenv("TINYBOOK_VPS") != "1" {
		t.Skip("solo en la máquina de pruebas")
	}
	return os.Getenv("TINYBOOK_VPS_OUT")
}

// TestVPSPrepare deja un teléfono ya emparejado en la app del usuario, antes de activar el modo VPS.
func TestVPSPrepare(t *testing.T) {
	out := vpsOnly(t)
	st, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalECPrivateKey(key)
	spki, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err := os.WriteFile(filepath.Join(out, "telefono.key"), der, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.SetServer("http://" + vpsAddr); err != nil {
		t.Fatal(err)
	}
	if err := st.Add(store.Device{DeviceID: "11111111-2222-3333-4444-555555555555", Name: "Teléfono de prueba", PublicKey: dcrypto.B64URL(spki), AddedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

// TestVPSForgotten: después de olvidarlo y desactivar, el teléfono tampoco vuelve a la app del usuario.
func TestVPSForgotten(t *testing.T) {
	vpsOnly(t)
	st, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(st.Devices()); n != 0 || st.Server() != "http://"+vpsAddr {
		t.Fatalf("quedaron %d teléfonos, servidor %q", n, st.Server())
	}
}

func TestVPSLive(t *testing.T) {
	out := vpsOnly(t)
	der, err := os.ReadFile(filepath.Join(out, "telefono.key"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.ParseECPrivateKey(der)
	if err != nil {
		t.Fatal(err)
	}
	var session uint32
	_ = windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session)

	// El Worker: el host se conecta solo cuando lo encuentra.
	hosts := make(chan *websocket.Conn, 4)
	mux := http.NewServeMux()
	mux.HandleFunc("/signal", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		c.SetReadLimit(1 << 20)
		hosts <- c
		<-r.Context().Done()
	})
	srv := &http.Server{Addr: vpsAddr, Handler: mux}
	go srv.ListenAndServe()
	defer srv.Close()
	var ws *websocket.Conn
	select {
	case ws = <-hosts:
	case <-time.After(45 * time.Second):
		t.Fatal("el agente no se conectó al servidor")
	}
	ctx := context.Background()
	toHost := func(m proto.Message) {
		b, _ := json.Marshal(m)
		_ = ws.Write(ctx, websocket.MessageText, b)
	}
	v := newViewerKey(t, "000000", key)
	defer v.pc.Close()
	dead := make(chan string, 8)
	v.pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateDisconnected || s == webrtc.PeerConnectionStateClosed {
			dead <- s.String()
		}
	})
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
		toHost(proto.Ice{Candidate: ic})
	})
	go func() {
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				return
			}
			m, _ := proto.DecodeSignal(data)
			switch m := m.(type) {
			case proto.Sdp:
				if err := v.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: m.Sdp.Sdp}); err != nil {
					t.Error(err)
					return
				}
				ans, _ := v.pc.CreateAnswer(nil)
				_ = v.pc.SetLocalDescription(ans)
				toHost(proto.Sdp{Sdp: proto.SessionDescription{Type: proto.SessionDescriptionTypeAnswer, Sdp: ans.SDP}})
			case proto.Ice:
				_ = v.pc.AddICECandidate(webrtc.ICECandidateInit{Candidate: m.Candidate.Candidate, SDPMid: m.Candidate.SdpMid})
			}
		}
	}()
	toHost(proto.Join{ViewerID: "v1"})

	start := time.Now()
	var last proto.Stats
	// until lee lo que manda el host hasta que ok acepte algo; nil: solo deja pasar el tiempo.
	until := func(d time.Duration, ok func(any) bool) bool {
		end := time.After(d)
		for {
			select {
			case <-end:
				return ok == nil
			case s := <-dead:
				t.Fatalf("se cortó la conexión: %s", s)
			case e := <-v.events:
				if s, is := e.(proto.Stats); is {
					last = s
				}
				if ok != nil && ok(e) {
					return true
				}
			}
		}
	}
	step := func(what string, ok bool) {
		t.Helper()
		t.Logf("%5.1f s  %v  %s", time.Since(start).Seconds(), ok, what)
		if !ok {
			b, _ := json.Marshal(last)
			t.Errorf("FALLA %s · último latido: %s", what, b)
		}
	}
	image := func(what string) {
		t.Helper()
		until(1500*time.Millisecond, nil) // que se note el cambio
		step(what, until(20*time.Second, func(e any) bool {
			s, is := e.(proto.Stats)
			return is && s.Problem == nil && s.Fps != nil && *s.Fps > 0
		}))
	}
	n := 0
	shot := func(name string) {
		n++
		v.send(proto.DisplayThumbsGet{})
		until(5*time.Second, func(e any) bool {
			th, is := e.(proto.DisplayThumbs)
			if !is || len(th.Thumbs) == 0 {
				return false
			}
			raw, _ := base64.StdEncoding.DecodeString(th.Thumbs[0].Jpeg)
			_ = os.WriteFile(filepath.Join(out, fmt.Sprintf("%d-%s.jpg", n, name)), raw, 0o644)
			return true
		})
	}
	locked := func(want bool, d time.Duration) bool {
		for end := time.Now().Add(d); time.Now().Before(end); until(250*time.Millisecond, nil) {
			if platform.SessionLocked(session) == want {
				return true
			}
		}
		return false
	}
	send := func(m proto.Message) {
		b, _ := json.Marshal(m)
		_ = v.input.SendText(string(b))
	}
	isLocked := func(want bool) bool {
		return until(6*time.Second, func(e any) bool {
			s, is := e.(proto.Stats)
			return is && (s.Locked != nil && *s.Locked) == want
		})
	}
	unlock := func(name string) {
		step(name+": el teléfono sabe que está bloqueada", isLocked(true))
		send(proto.Unlock{Password: "no-es-esta"})
		step(name+": con otra contraseña sigue bloqueada", !locked(false, 7*time.Second))
		shot(name + "-equivocada")
		send(proto.Unlock{Password: os.Getenv("TINYBOOK_VPS_PASS")})
		step(name+": la contraseña correcta desbloquea", locked(false, 15*time.Second))
		image(name + ": imagen después de desbloquear")
		step(name+": el teléfono sabe que está abierta", isLocked(false))
		send(proto.Unlock{Password: "no-debe-escribirse"}) // el host la ignora: lo revisa el script en el registro
		shot(name + "-abierto")
	}

	step("se autentica", until(20*time.Second, func(e any) bool { _, is := e.(proto.PairOk); return is }))
	mbps := 10.0
	v.send(proto.VideoTransport{Mode: proto.VideoTransportModeDirect, Mbps: &mbps})
	v.send(proto.DisplayRequest{Mode: proto.DisplayRequestModeMirror, Px: proto.Size{W: 1024, H: 768}, UiScale: 1, Fps: 30})
	image("imagen del escritorio")
	shot("escritorio")

	if err := exec.Command("rundll32.exe", "user32.dll,LockWorkStation").Run(); err != nil {
		t.Fatal(err)
	}
	step("la sesión se bloquea", locked(true, 10*time.Second))
	image("imagen con la sesión bloqueada, sin reconectar")
	shot("bloqueado")
	unlock("bloqueo")

	if b, err := exec.Command("tsdiscon.exe", fmt.Sprint(session)).CombinedOutput(); err != nil {
		t.Fatalf("tsdiscon: %v %s", err, b)
	}
	step("al desconectarse vuelve a la consola, bloqueada", locked(true, 20*time.Second))
	image("imagen después de volver, sin reconectar")
	shot("de-vuelta")
	unlock("vuelta")
}
