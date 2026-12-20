package dcrypto

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"testing"
)

// Mismo vector que el host del Mac: si cambia, el Worker rechaza la firma de la URL.
func TestSignalKeyAndSignature(t *testing.T) {
	secret := make([]byte, 32)
	for i := range secret {
		secret[i] = byte(i)
	}
	k := SignalKey(secret)
	if len(k) != 32 {
		t.Fatal("largo")
	}
	// HKDF-SHA256 con salt vacío = HMAC(PRK) estándar (RFC 5869); se compara contra una derivación manual.
	prk := hmacSum(make([]byte, 32), secret)
	okm := hmacSum(prk, append([]byte("duo-signal-v1"), 1))
	if hex.EncodeToString(k) != hex.EncodeToString(okm) {
		t.Fatalf("signalKey = %x, esperado %x", k, okm)
	}
	sig := SignalSignature(k, "abcd", "host", 1700000000)
	if sig != B64URL(hmacSum(k, []byte("abcd|host|1700000000"))) {
		t.Fatal("firma de URL")
	}
}

func TestVerifyWebCryptoSignature(t *testing.T) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	spki, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	msg := AuthMessage("nonce", "AA:BB", "CC:DD")
	h := sha256.Sum256(msg)
	r, s, _ := ecdsa.Sign(rand.Reader, priv, h[:])
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	s.FillBytes(raw[32:])
	if !Verify(spki, raw, msg) {
		t.Fatal("firma válida rechazada")
	}
	raw[5] ^= 1
	if Verify(spki, raw, msg) {
		t.Fatal("firma alterada aceptada")
	}
}

func TestFingerprint(t *testing.T) {
	sdp := "v=0\r\na=fingerprint:sha-256 ab:cd:EF\r\n"
	if fp := Fingerprint(sdp); fp != "AB:CD:EF" {
		t.Fatal(fp)
	}
}
