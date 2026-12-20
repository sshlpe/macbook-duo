package host

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSplitInvite(t *testing.T) {
	s, i := SplitInvite(" https://x.workers.dev/#invite=ABCD-1234 ")
	if s != "https://x.workers.dev/" || i != "ABCD-1234" {
		t.Fatalf("%q %q", s, i)
	}
	if s, i := SplitInvite("https://x.workers.dev"); s != "https://x.workers.dev" || i != "" {
		t.Fatalf("%q %q", s, i)
	}
}

func TestParseServer(t *testing.T) {
	for in, want := range map[string]string{
		"algo.workers.dev":             "https://algo.workers.dev",
		" https://algo.workers.dev/ ":  "https://algo.workers.dev",
		"https://algo.workers.dev/x?y": "https://algo.workers.dev",
		"http://127.0.0.1:8787":        "http://127.0.0.1:8787",
	} {
		u, err := ParseServer(in)
		if err != nil || u.String() != want {
			t.Errorf("ParseServer(%q) = %v, %v", in, u, err)
		}
	}
	for _, bad := range []string{"", "http://algo.workers.dev", "https://"} {
		if _, err := ParseServer(bad); err == nil {
			t.Errorf("ParseServer(%q) aceptado", bad)
		}
	}
}

// La página rechaza lo que no es un servidor de Tinybook y devuelve la URL cuando sí lo es.
func TestAskServer(t *testing.T) {
	// Un Worker que pide el código "ABCD-1234" (como el real: sin mayúsculas, espacios ni guiones).
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/invite" {
			norm := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(r.Header.Get("X-Duo-Invite")))
			json.NewEncoder(w).Encode(map[string]bool{"required": true, "ok": norm == "ABCD1234"})
			return
		}
		io.WriteString(w, "<title>Tinybook</title>")
	}))
	defer worker.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hola") }))
	defer other.Close()

	page := make(chan string, 1)
	type res struct {
		u   string
		err error
	}
	out := make(chan res, 1)
	go func() {
		c, err := AskServer("", "", func(p string) error { page <- p; return nil }, 10*time.Second)
		if err != nil {
			out <- res{err: err}
			return
		}
		out <- res{u: c.URL.String() + "|" + c.Invite}
	}()
	p := <-page
	if r, err := http.Get(p); err != nil || r.StatusCode != 200 {
		t.Fatalf("GET página: %v", err)
	}
	if r, _ := http.Get(strings.TrimSuffix(p, p[strings.LastIndex(p, "/")+1:]) + "otra"); r.StatusCode != 404 {
		t.Fatal("la página responde sin el token")
	}
	post := func(u string, invite ...string) map[string]string {
		in := map[string]string{"URL": u}
		if len(invite) > 0 {
			in["Invite"] = invite[0]
		}
		b, _ := json.Marshal(in)
		r, err := http.Post(p+"/save", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]string
		json.NewDecoder(r.Body).Decode(&m)
		return m
	}
	if m := post(other.URL); m["error"] == "" {
		t.Fatalf("aceptó un servidor que no es Tinybook: %v", m)
	}
	if m := post("http://no-es-https.example"); m["error"] == "" {
		t.Fatalf("aceptó http: %v", m)
	}
	if m := post(worker.URL + "/"); !strings.Contains(m["error"], "código de invitación") {
		t.Fatalf("aceptó sin el código de invitación: %v", m)
	}
	if m := post(worker.URL, "otro"); !strings.Contains(m["error"], "no es correcto") {
		t.Fatalf("aceptó un código equivocado: %v", m)
	}
	if m := post(worker.URL + "/#invite=otro"); !strings.Contains(m["error"], "no es correcto") {
		t.Fatalf("aceptó un código equivocado dentro del enlace: %v", m)
	}
	if m := post(worker.URL+"/", " abcd-1234 "); m["ok"] != worker.URL {
		t.Fatalf("rechazó el servidor bueno con su código: %v", m)
	}
	if r := <-out; r.err != nil || r.u != worker.URL+"|abcd-1234" {
		t.Fatalf("AskServer = %+v", r)
	}
}

func TestCheckServerLive(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	u, _ := ParseServer("macbook-duo.seba98-lepe.workers.dev")
	// Sin el código: el Worker real lo pide, así que se comprueba solo que responda y que lo exija.
	if err := checkTinybook(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	if err := checkInvite(t.Context(), u, "NO-ES-EL-CODIGO"); err == nil || !strings.Contains(err.Error(), "no es correcto") {
		t.Fatal(err)
	}
}
