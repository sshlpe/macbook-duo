package host

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/sshlpe/macbook-duo/host-win/internal/dcrypto"
	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

// PairLink: https://<worker>/#pair=<base64url({c, m, n, s, v})>, el mismo enlace que arma el host del Mac.
// Los datos van en el fragmento (#), que el navegador nunca envía al servidor.
func PairLink(server *url.URL, id store.Identity, code, hostName string) (string, error) {
	payload, err := json.Marshal(map[string]any{"v": 1, "m": id.MacID, "s": id.RoomSecret, "c": code, "n": hostName})
	if err != nil {
		return "", err
	}
	u := *server
	u.Path = "/"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String() + "#pair=" + dcrypto.B64URL(payload), nil
}

// pairingPage sirve el QR en http://127.0.0.1:<puerto>/<token> mientras el código está vigente.
// En vez de una ventana nativa (en Go sin cgo es mucho código) se usa el navegador del PC. El secreto no se
// escribe a disco, y la ruta lleva un token aleatorio para que otro proceso del PC no la adivine.
type pairingPage struct {
	mu     sync.Mutex
	srv    *http.Server
	addr   string
	token  string
	link   string
	code   *store.PairingCode
	paired string
}

// Show publica el enlace y devuelve la URL local de la página.
func (p *pairingPage) Show(link string, code *store.PairingCode) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.token = dcrypto.B64URL(dcrypto.RandomBytes(18))
	p.link, p.code, p.paired = link, code, ""
	if p.srv == nil {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
		p.addr = ln.Addr().String()
		p.srv = &http.Server{Handler: http.HandlerFunc(p.serve), ReadHeaderTimeout: 5 * time.Second}
		go func() { _ = p.srv.Serve(ln) }()
	}
	return "http://" + p.addr + "/" + p.token, nil
}

// Done: el teléfono se conectó (la página lo muestra en su próxima consulta).
func (p *pairingPage) Done(device string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.paired = device
}

func (p *pairingPage) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	token, link, code, paired := p.token, p.link, p.code, p.paired
	p.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	switch r.URL.Path {
	case "/" + token + "/status":
		w.Header().Set("Content-Type", "application/json")
		left := 0
		if code != nil && code.Valid() {
			left = int(time.Until(code.Expires).Seconds())
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"left": left, "paired": paired})
	case "/" + token:
		png, err := qrcode.Encode(link, qrcode.Medium, 360)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = pageTmpl.Execute(w, map[string]any{
			"QR":   template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(png)),
			"Link": link,
			"Left": int(time.Until(code.Expires).Seconds()),
		})
	default:
		http.NotFound(w, r)
	}
}

var pageTmpl = template.Must(template.New("p").Parse(fmt.Sprint(`<!doctype html>
<html lang="es"><head><meta charset="utf-8"><title>Emparejar teléfono · Tinybook</title>
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>
  :root { color-scheme: light dark; font-family: system-ui, "Segoe UI", sans-serif; }
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: Canvas; color: CanvasText; }
  main { max-width: 420px; padding: 32px; text-align: center; }
  h1 { font-size: 20px; margin: 0 0 8px; }
  p { line-height: 1.45; opacity: .8; margin: 8px 0; }
  img { width: 300px; height: 300px; image-rendering: pixelated; border-radius: 12px; background: #fff; padding: 12px; margin: 16px 0; }
  button { font: inherit; padding: 8px 14px; border-radius: 8px; border: 1px solid #8886; background: transparent; color: inherit; cursor: pointer; }
  .left { font-variant-numeric: tabular-nums; }
  .ok { font-size: 18px; }
  .gone img { opacity: .15; }
</style></head>
<body><main id="m">
  <h1>Emparejar un teléfono</h1>
  <p>En el teléfono, abre <b>Tinybook</b> (la app instalada en la pantalla de inicio) y escanea este código desde la app.</p>
  <img src="{{.QR}}" alt="Código QR de emparejamiento">
  <p class="left" id="left">Vence en {{.Left}} s</p>
  <p><button id="copy">Copiar el enlace</button></p>
  <p style="font-size:13px">Si no tienes la app: abre el enlace en el navegador del teléfono, instálala (Compartir → Agregar a inicio, o el menú ⋮ → Instalar) y vuelve a escanear desde ella.</p>
</main>
<script>
  const link = {{.Link}};
  document.getElementById("copy").onclick = async (e) => { await navigator.clipboard.writeText(link); e.target.textContent = "Copiado"; };
  const base = location.pathname;
  async function tick() {
    try {
      const s = await (await fetch(base + "/status")).json();
      if (s.paired) { document.getElementById("m").innerHTML = '<p class="ok">✓ ' + s.paired.replace(/[<>&]/g, "") + ' quedó emparejado. Ya puedes cerrar esta pestaña.</p>'; return; }
      document.getElementById("left").textContent = s.left > 0 ? "Vence en " + s.left + " s" : "El código venció: pide uno nuevo desde el ícono de Tinybook.";
      if (s.left <= 0) { document.body.classList.add("gone"); return; }
    } catch {}
    setTimeout(tick, 1000);
  }
  tick();
</script>
</body></html>`)))
