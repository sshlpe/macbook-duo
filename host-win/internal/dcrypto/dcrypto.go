// Package dcrypto: las primitivas de docs/seguridad.md, con el mismo formato que web/src/lib/crypto.ts y
// host-mac/Sources/DuoHost/Crypto.swift.
package dcrypto

import (
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
)

var b64 = base64.RawURLEncoding

// B64URL codifica en base64url sin relleno.
func B64URL(b []byte) string { return b64.EncodeToString(b) }

// FromB64URL acepta base64url con o sin relleno.
func FromB64URL(s string) ([]byte, error) { return b64.DecodeString(strings.TrimRight(s, "=")) }

// RandomBytes: n bytes del generador del sistema.
func RandomBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

// SignalKey = HKDF-SHA256(roomSecret, salt vacío, info = SIGNAL_HKDF_INFO), 32 bytes.
func SignalKey(roomSecret []byte) []byte {
	k, err := hkdf.Key(sha256.New, roomSecret, nil, proto.SignalHkdfInfo, 32)
	if err != nil {
		panic(err)
	}
	return k
}

// SignalSignature firma la URL de señalización: HMAC-SHA256(signalKey, "macId|role|ts").
func SignalSignature(signalKey []byte, macID, role string, ts int64) string {
	m := hmac.New(sha256.New, signalKey)
	fmt.Fprintf(m, "%s|%s|%d", macID, role, ts)
	return B64URL(m.Sum(nil))
}

// AuthMessage es lo que firma el viewer: "duo-auth-v1|<nonce>|<fingerprint del viewer>|<fingerprint del host>".
func AuthMessage(nonce, viewerFP, hostFP string) []byte {
	return []byte(proto.AuthContext + "|" + nonce + "|" + viewerFP + "|" + hostFP)
}

// ParsePublicKey lee una clave ECDSA P-256 en SPKI DER.
func ParsePublicKey(spki []byte) (*ecdsa.PublicKey, error) {
	k, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return nil, err
	}
	ec, ok := k.(*ecdsa.PublicKey)
	if !ok || ec.Curve.Params().Name != "P-256" {
		return nil, fmt.Errorf("no es una clave P-256")
	}
	return ec, nil
}

// Verify comprueba una firma ECDSA P-256 de WebCrypto (r||s, 64 bytes) sobre SHA-256(message).
func Verify(spki, sig, message []byte) bool {
	pub, err := ParsePublicKey(spki)
	if err != nil || len(sig) != 64 {
		return false
	}
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	h := sha256.Sum256(message)
	return ecdsa.Verify(pub, h[:], r, s)
}

var fpRe = regexp.MustCompile(`a=fingerprint:sha-256 ([0-9A-Fa-f:]+)`)

// Fingerprint devuelve el fingerprint DTLS SHA-256 de un SDP, en mayúsculas ("" si no hay).
func Fingerprint(sdp string) string {
	m := fpRe.FindStringSubmatch(sdp)
	if m == nil {
		return ""
	}
	return strings.ToUpper(m[1])
}
