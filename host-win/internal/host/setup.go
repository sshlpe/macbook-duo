package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/dcrypto"
)

// ParseServer valida la URL del Worker: https (o localhost para desarrollo), sin ruta ni barra final.
func ParseServer(raw string) (*url.URL, error) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	if s == "" {
		return nil, errors.New("falta la URL del servidor")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("esa URL no es válida")
	}
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"
	if !local && (!strings.Contains(u.Hostname(), ".") || strings.HasSuffix(u.Host, ":")) {
		return nil, fmt.Errorf("esa URL no es válida")
	}
	if u.Scheme != "https" && !local {
		return nil, fmt.Errorf("tiene que empezar con https://")
	}
	u.Path, u.RawQuery, u.Fragment = "", "", ""
	return u, nil
}

// CheckServer comprueba que en esa URL responde un servidor de Tinybook (la app web se llama así).
func CheckServer(ctx context.Context, u *url.URL) error {
	req, err := http.NewRequestWithContext(ctx, "GET", u.String()+"/", nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("no responde (%v)", errors.Unwrap(err))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != 200 || !strings.Contains(string(body), "Tinybook") {
		return fmt.Errorf("responde, pero no es un servidor de Tinybook (HTTP %d)", resp.StatusCode)
	}
	return nil
}

// AskServer muestra en el navegador una página para escribir la URL del Worker y espera a que se guarde una
// válida (o a que pase timeout). Igual que el QR, la página vive en 127.0.0.1 con una ruta aleatoria.
func AskServer(current string, open func(string) error, timeout time.Duration) (*url.URL, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	token := dcrypto.B64URL(dcrypto.RandomBytes(18))
	done := make(chan *url.URL, 1)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		switch {
		case r.URL.Path == "/"+token && r.Method == "GET":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_ = setupTmpl.Execute(w, map[string]string{"Current": current})
		case r.URL.Path == "/"+token+"/save" && r.Method == "POST":
			var in struct{ URL string }
			_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
			u, err := ParseServer(in.URL)
			if err == nil {
				err = CheckServer(r.Context(), u)
			}
			w.Header().Set("Content-Type", "application/json")
			if err != nil {
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"ok": u.String()})
			select {
			case done <- u:
			default:
			}
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		// Un momento para que la respuesta llegue al navegador antes de cerrar.
		time.Sleep(300 * time.Millisecond)
		_ = srv.Close()
	}()
	if err := open("http://" + ln.Addr().String() + "/" + token); err != nil {
		return nil, err
	}
	select {
	case u := <-done:
		return u, nil
	case <-time.After(timeout):
		return nil, errors.New("no se configuró el servidor a tiempo")
	}
}

var setupTmpl = template.Must(template.New("s").Parse(`<!doctype html>
<html lang="es"><head><meta charset="utf-8"><title>Configurar Tinybook</title>
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>
  :root { color-scheme: light dark; font-family: system-ui, "Segoe UI", sans-serif; }
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: Canvas; color: CanvasText; }
  main { max-width: 460px; padding: 32px; }
  h1 { font-size: 20px; margin: 0 0 8px; }
  p { line-height: 1.45; opacity: .8; }
  input { width: 100%; box-sizing: border-box; font: inherit; padding: 10px 12px; border-radius: 8px; border: 1px solid #8888; background: transparent; color: inherit; }
  button { margin-top: 12px; font: inherit; padding: 9px 16px; border-radius: 8px; border: 0; background: #d97757; color: #fff; cursor: pointer; }
  button:disabled { opacity: .5; }
  .err { color: #d95c4a; min-height: 1.4em; }
</style></head>
<body><main id="m">
  <h1>¿Cuál es tu servidor de Tinybook?</h1>
  <p>Pega la URL que te pasaron (por ejemplo <code>https://algo.workers.dev</code>). Se guarda en este PC y no se vuelve a pedir.</p>
  <form id="f">
    <input id="u" placeholder="https://…workers.dev" value="{{.Current}}" autofocus autocomplete="off" spellcheck="false">
    <p class="err" id="e"></p>
    <button id="b">Guardar</button>
  </form>
</main>
<script>
  const base = location.pathname;
  document.getElementById("f").onsubmit = async (ev) => {
    ev.preventDefault();
    const b = document.getElementById("b"), e = document.getElementById("e");
    b.disabled = true; b.textContent = "Comprobando…"; e.textContent = "";
    try {
      const r = await (await fetch(base + "/save", { method: "POST", body: JSON.stringify({ URL: document.getElementById("u").value }) })).json();
      if (r.ok) {
        document.getElementById("m").innerHTML = "<h1>Listo ✓</h1><p>Tinybook quedó conectado a <b></b>. Ya puedes cerrar esta pestaña; si es la primera vez, se abre otra con el código para emparejar el teléfono.</p>";
        document.querySelector("#m b").textContent = r.ok;
        return;
      }
      e.textContent = r.error;
    } catch { e.textContent = "Tinybook se cerró. Vuelve a abrirlo."; }
    b.disabled = false; b.textContent = "Guardar";
  };
</script>
</body></html>`))
