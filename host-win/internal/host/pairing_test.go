package host

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

// "Generar otro código" cambia el código en la misma página y el anterior deja de ser el vigente.
func TestPairingPageRenew(t *testing.T) {
	t.Setenv("DUO_STORE_DIR", t.TempDir())
	st, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	c := NewController(&url.URL{Scheme: "https", Host: "x.workers.dev"}, st)
	go c.Loop.Run()
	p := &pairingPage{Renew: c.renewCode}
	link, code, err := c.renewCode()
	if err != nil {
		t.Fatal(err)
	}
	page, err := p.Show(link, code)
	if err != nil {
		t.Fatal(err)
	}
	defer p.srv.Close()

	if r, _ := http.Get(page + "/new"); r.StatusCode != 404 {
		t.Fatal("GET no debe generar un código")
	}
	r, err := http.Post(page+"/new", "", nil)
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("POST /new: %v %v", r, err)
	}
	var out struct{ QR, Link string }
	if err := json.NewDecoder(r.Body).Decode(&out); err != nil || out.Link == link || !strings.HasPrefix(out.QR, "data:image/png") {
		t.Fatalf("respuesta: %v %+v", err, out)
	}
	if c.code == code || !c.code.Valid() {
		t.Fatal("el código vigente no cambió")
	}
	r, _ = http.Get(page)
	b, _ := io.ReadAll(r.Body)
	if !strings.Contains(string(b), "<title>Tinybook</title>") || !strings.Contains(string(b), strings.SplitN(out.Link, "#pair=", 2)[1]) {
		t.Fatal("al recargar, la misma página tiene que mostrar el código nuevo")
	}
}
