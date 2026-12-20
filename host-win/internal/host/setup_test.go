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
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		u, err := AskServer("", func(p string) error { page <- p; return nil }, 10*time.Second)
		if err != nil {
			out <- res{err: err}
			return
		}
		out <- res{u: u.String()}
	}()
	p := <-page
	if r, err := http.Get(p); err != nil || r.StatusCode != 200 {
		t.Fatalf("GET página: %v", err)
	}
	if r, _ := http.Get(strings.TrimSuffix(p, p[strings.LastIndex(p, "/")+1:]) + "otra"); r.StatusCode != 404 {
		t.Fatal("la página responde sin el token")
	}
	post := func(u string) map[string]string {
		b, _ := json.Marshal(map[string]string{"URL": u})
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
	if m := post(worker.URL + "/"); m["ok"] != worker.URL {
		t.Fatalf("rechazó el servidor bueno: %v", m)
	}
	if r := <-out; r.err != nil || r.u != worker.URL {
		t.Fatalf("AskServer = %+v", r)
	}
}

func TestCheckServerLive(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	u, _ := ParseServer("macbook-duo.seba98-lepe.workers.dev")
	if err := CheckServer(t.Context(), u); err != nil {
		t.Fatal(err)
	}
}
