package host

import (
	_ "embed"
	"encoding/base64"
	"html/template"
)

// Lo común de las páginas locales (servidor y QR). Se ven en una ventana propia (platform.OpenWindow): el título y
// el ícono de la página son los de la ventana y los de la barra de tareas.

//go:embed icon.png
var iconPNG []byte

var iconURL = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(iconPNG))

const pageHead = `<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="icon" type="image/png" href="{{.Icon}}">
<style>
  :root { color-scheme: dark; font-family: "Segoe UI Variable Text", "Segoe UI", system-ui, sans-serif; }
  * { box-sizing: border-box; }
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #000; color: #fff; cursor: default; user-select: none; }
  main { width: 100%; max-width: 440px; padding: 28px 32px; text-align: center; }
  .logo { width: 64px; height: 64px; border-radius: 15px; }
  h1 { font-size: 22px; letter-spacing: -.01em; margin: 14px 0 6px; }
  p { line-height: 1.45; color: #ebebf5a8; margin: 8px 0; font-size: 14.5px; }
  p b { color: #fff; }
  button { font: inherit; font-weight: 600; padding: 11px 18px; border-radius: 10px; border: 0; background: #2c2c2e; color: #fff; cursor: pointer; }
  button:hover { filter: brightness(1.15); }
  button:disabled { opacity: .5; cursor: default; }
  button.primary { background: #d97757; }
  .ok { width: 56px; height: 56px; margin: 0 auto; border-radius: 50%; display: grid; place-items: center; background: #d97757; font-size: 28px; }
</style>
<script>
  // Centrada en la pantalla. En una pestaña normal (sin Edge ni Chrome) el navegador ignora las dos cosas.
  addEventListener("load", () => moveTo(Math.max(0, (screen.availWidth - outerWidth) / 2), Math.max(0, (screen.availHeight - outerHeight) / 2)));
  // Termina: muestra el mensaje y cierra la ventana.
  function finish(title, text, strong) {
    const m = document.getElementById("m");
    m.innerHTML = '<div class="ok">✓</div><h1></h1><p><b></b><span></span></p>';
    m.querySelector("h1").textContent = title;
    m.querySelector("b").textContent = strong;
    m.querySelector("span").textContent = text;
    setTimeout(() => { close(); m.querySelector("span").textContent = text + " Ya puedes cerrar esta ventana."; }, 2500);
  }
</script>`
