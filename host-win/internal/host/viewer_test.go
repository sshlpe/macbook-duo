package host

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"testing"

	"github.com/pion/webrtc/v4"

	"github.com/sshlpe/macbook-duo/host-win/internal/dcrypto"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
)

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
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return newViewerKey(t, code, key)
}

func newViewerKey(t *testing.T, code string, key *ecdsa.PrivateKey) *viewer {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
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
