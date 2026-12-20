package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.10.0", "0.9.1", true}, {"0.2.0", "0.2.0", false}, {"0.2", "0.2.1", false}, {"1.0.0", "dev", true}} {
		if Newer(c.a, c.b) != c.want {
			t.Errorf("Newer(%s, %s) != %v", c.a, c.b, c.want)
		}
	}
}

// Solo cuentan los win-v con exe y firma; gana el mayor, no el primero de la lista.
func TestPick(t *testing.T) {
	raw := `[
	 {"tag_name":"v0.3.0","assets":[{"name":"Tinybook-0.3.0.dmg","browser_download_url":"https://x/d"}]},
	 {"tag_name":"win-v0.1.2","assets":[{"name":"Tinybook.exe","browser_download_url":"https://x/a"},{"name":"Tinybook.exe.sig","browser_download_url":"https://x/a.sig"}]},
	 {"tag_name":"win-v0.1.10","assets":[{"name":"Tinybook.exe","browser_download_url":"https://x/b"},{"name":"Tinybook.exe.sig","browser_download_url":"https://x/b.sig"}]},
	 {"tag_name":"win-v0.9.0","draft":true,"assets":[{"name":"Tinybook.exe","browser_download_url":"https://x/c"},{"name":"Tinybook.exe.sig","browser_download_url":"https://x/c.sig"}]},
	 {"tag_name":"win-v0.5.0","assets":[{"name":"Tinybook.exe","browser_download_url":"https://x/e"}]}
	]`
	var list []ghRelease
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatal(err)
	}
	r := pick(list)
	if r == nil || r.Version != "0.1.10" || r.ExeURL != "https://x/b" {
		t.Fatalf("pick = %+v", r)
	}
}

func testKey(t *testing.T) ed25519.PrivateKey {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	old := trustedKey
	trustedKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { trustedKey = old })
	return priv
}

func TestDownloadVerifiesSignatureAndVersion(t *testing.T) {
	priv := testKey(t)
	exe := []byte("MZ exe nuevo")
	sig := func(v string) string { return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, Message(v, exe))) }
	sigs := map[string]string{"/good.sig": sig("0.2.0"), "/old.sig": sig("0.1.5")}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exe" {
			w.Write(exe)
			return
		}
		w.Write([]byte(sigs[r.URL.Path]))
	}))
	defer srv.Close()
	rel := &Release{Version: "0.2.0", ExeURL: srv.URL + "/exe", SigURL: srv.URL + "/good.sig", ExeSize: int64(len(exe))}
	got, err := Download(context.Background(), rel, "0.1.0")
	if err != nil || string(got) != string(exe) {
		t.Fatalf("descarga válida rechazada: %v", err)
	}
	// Una firma de otra versión (un exe viejo presentado como nuevo) no sirve.
	rel.SigURL = srv.URL + "/old.sig"
	if _, err := Download(context.Background(), rel, "0.1.0"); err == nil {
		t.Fatal("aceptó una firma de otra versión")
	}
	// No se vuelve atrás.
	rel.SigURL = srv.URL + "/good.sig"
	if _, err := Download(context.Background(), rel, "0.3.0"); err == nil || !strings.Contains(err.Error(), "más nueva") {
		t.Fatalf("aceptó una versión más vieja: %v", err)
	}
	// Tamaño distinto al anunciado.
	rel.ExeSize = 999
	if _, err := Download(context.Background(), rel, "0.1.0"); err == nil {
		t.Fatal("aceptó una descarga incompleta")
	}
}

func TestSwapAndCleanup(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Tinybook.exe")
	os.WriteFile(target, []byte("viejo"), 0o755)
	if err := Swap(target, []byte("nuevo")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "nuevo" {
		t.Fatal("no quedó el nuevo")
	}
	if b, _ := os.ReadFile(target + ".old"); string(b) != "viejo" {
		t.Fatal("no quedó el viejo apartado")
	}
	Cleanup(target)
	if _, err := os.Stat(target + ".old"); !os.IsNotExist(err) {
		t.Fatal("no se borró el .old")
	}
}

func TestCompiledKeyIsValid(t *testing.T) {
	if b, err := base64.StdEncoding.DecodeString(PublicKey); err != nil || len(b) != ed25519.PublicKeySize {
		t.Fatal("la clave pública compilada no es una clave Ed25519")
	}
}
