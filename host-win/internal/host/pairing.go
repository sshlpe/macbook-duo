package host

import (
	"encoding/base64"
	"encoding/json"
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
// Se ve en una ventana propia que dibuja Edge (platform.OpenWindow): una nativa en Go sin cgo es mucho código. El secreto no se
// escribe a disco, y la ruta lleva un token aleatorio para que otro proceso del PC no la adivine.
type pairingPage struct {
	// Renew genera otro código (botón de la página): el anterior deja de valer.
	Renew func() (string, *store.PairingCode, error)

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
	case "/" + token + "/new":
		if r.Method != "POST" || p.Renew == nil {
			http.NotFound(w, r)
			return
		}
		link, code, err := p.Renew()
		var qr template.URL
		if err == nil {
			qr, err = qrURL(link)
		}
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		p.mu.Lock()
		if p.token == token { // si entretanto se abrió otra ventana, esa manda
			p.link, p.code, p.paired = link, code, ""
		}
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"qr": qr, "link": link})
	case "/" + token:
		qr, err := qrURL(link)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = pageTmpl.Execute(w, map[string]any{
			"QR":   qr,
			"Icon": iconURL,
			"Link": link,
			"Left": int(time.Until(code.Expires).Seconds()),
		})
	default:
		http.NotFound(w, r)
	}
}

func qrURL(link string) (template.URL, error) {
	png, err := qrcode.Encode(link, qrcode.Medium, 360)
	return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(png)), err
}

var pageTmpl = template.Must(template.New("p").Parse(`<!doctype html>
<html lang="es"><head><title>Tinybook</title>` + pageHead + `
<style>
  .qr { width: 280px; height: 280px; image-rendering: pixelated; border-radius: 16px; background: #fff; padding: 10px; margin: 14px 0 6px; }
  .left { font-variant-numeric: tabular-nums; }
  .small { font-size: 13px; color: #ebebf55c; }
  .gone .qr { opacity: .15; }
  .row { display: flex; gap: 10px; justify-content: center; }
</style></head>
<body><main id="m">
  <h1>Emparejar un teléfono</h1>
  <p>En el teléfono, abre <b>Tinybook</b> desde la pantalla de inicio y escanea este código desde la app.</p>
  <img class="qr" id="qr" src="{{.QR}}" alt="Código QR de emparejamiento">
  <p class="left" id="left">Vence en {{.Left}} s</p>
  <p class="row"><button id="copy">Copiar el enlace</button><button id="new">Generar otro código</button></p>
  <p class="small">¿No tienes la app? Abre el enlace en el navegador del teléfono, instálala (Compartir → Agregar a inicio, o el menú ⋮ → Instalar) y escanea desde ella.</p>
</main>
<script>
  let link = {{.Link}};
  const base = location.pathname, $ = (id) => document.getElementById(id);
  $("copy").onclick = async () => { await navigator.clipboard.writeText(link); $("copy").textContent = "Copiado"; };
  $("new").onclick = async () => {
    $("new").disabled = true;
    try {
      const r = await (await fetch(base + "/new", { method: "POST" })).json();
      $("qr").src = r.qr; link = r.link; $("copy").textContent = "Copiar el enlace";
      await status();
    } catch { $("left").textContent = "No se pudo generar otro código. ¿Sigue abierto Tinybook?"; }
    $("new").disabled = false;
  };
  async function status() {
    const s = await (await fetch(base + "/status")).json();
    if (s.paired) { finish("Listo", " quedó emparejado.", s.paired); return true; }
    const gone = s.left <= 0;
    $("left").textContent = gone ? "El código venció" : "Vence en " + s.left + " s";
    document.body.classList.toggle("gone", gone);
    $("copy").disabled = gone;
    $("new").classList.toggle("primary", gone);
  }
  async function tick() {
    try { if (await status()) return; } catch {}
    setTimeout(tick, 1000);
  }
  tick();
</script>
</body></html>`))
