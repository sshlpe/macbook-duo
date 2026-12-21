# host-win: Tinybook para Windows (Go)

El mismo host que `host-mac/`, para Windows. Habla el mismo protocolo (`docs/protocolo.md`) contra el mismo Worker, así que la PWA no cambia. Para instalarlo, ver [docs/instalar-windows.md](../docs/instalar-windows.md).

```
make windows   # dist/Tinybook.exe (x64), compilado desde el Mac: sin cgo ni toolchain de C. Sin servidor: lo pide al abrirse
make windows SERVER=https://…workers.dev   # copia propia con el servidor ya puesto
make test      # pruebas en el Mac (brew install openh264 ffmpeg)
go run ./cmd/tinybook -server https://… -pair   # el host completo en el Mac, con un patrón de prueba
```

## Publicar una versión (se actualiza sola en los PC instalados)

```
make publish VERSION=0.2.0   # compila, firma y crea el release "win-v0.2.0" en GitHub
```

- Cada release de Windows lleva el tag `win-v<versión>` y se publica con `--latest=false`, así el "latest" del repo sigue siendo el del Mac (el enlace de descarga del README general). Los del Mac llevan el tag `mac-v<versión>` y su actualizador también lista los releases y toma el más nuevo de su prefijo. El de Windows lista los releases y toma el `win-v` más nuevo que traiga `Tinybook.exe` y `Tinybook.exe.sig`.
- **La firma:** Ed25519 sobre `tinybook-win-update-v1|<versión>|<sha256 del exe>`. La clave pública va compilada (`internal/update.PublicKey`). La privada está en `~/Library/Application Support/Tinybook/win-update.key`. **Respáldala junto al .p12 del Mac:** si se pierde, las copias instaladas dejan de aceptar actualizaciones y hay que reinstalar a mano con una clave nueva.
- **En el PC:** revisa una vez al día y desde el menú. Pregunta Sí (actualizar) / No (más tarde) / Cancelar (saltar esta versión). Nunca pregunta solo con un teléfono conectado; en ese caso la versión queda ofrecida en el menú. Baja el exe sin la marca de internet (no vuelve a aparecer SmartScreen), lo verifica, renombra el actual a `.old`, pone el nuevo y lo abre (`-updated <versión>`). El nuevo espera a que el viejo suelte el mutex y borra el `.old`. Si algo falla, deja todo como estaba y ofrece la página de descargas.
- **Desde el teléfono** (protocolo.md §5): `pair.ok.host` lleva plataforma, versión, revisión del protocolo y `canUpdate` (hay clave y la carpeta del exe deja escribir). Si la PWA es más nueva, manda `host.update`. El PC contesta con `host.update.state` e instala sin preguntar en su pantalla, porque el permiso lo da el teléfono emparejado. Usa el mismo camino de descarga, verificación y reemplazo que el diálogo del PC. La copia de desarrollo (`version` = dev) contesta `unsupported`.

## Servidor

El .exe público no trae servidor: el repo es público y cualquiera que lo bajara usaría tu Worker (y su tope de TURN, que es por sala). La primera vez se abre una ventana con una página local (127.0.0.1, ruta aleatoria, como la del QR) que pide la URL y el código de invitación. Comprueba que responda un servidor de Tinybook, valida el código con `POST /invite` y guarda los dos. El código viaja en `X-Duo-Invite` y solo cuenta en el primer registro de la sala (ver seguridad.md). *Cambiar servidor…* en el menú hace lo mismo y reinicia. El orden de precedencia es `-server` > `DUO_SERVER` > el guardado > el compilado.

## Piezas

| Paquete | Qué hace |
|---|---|
| `internal/proto` | Generado desde `shared/protocol/schema.json` (`node shared/protocol/gen.mjs`) |
| `internal/signal` | WebSocket firmado al Room (HMAC con signalKey, TOFU con `X-Duo-Signal-Key`) |
| `internal/host` | Sesión WebRTC (Pion), pairing y autenticación, pipeline de video, controlador y página del QR |
| `internal/h264` | openh264 por su vtable de C, cargado en tiempo de ejecución (`internal/dyn`) |
| `internal/yuv` | BGRA → I420 escalado (bilineal, en paralelo) |
| `internal/input` | Traducción de input del protocolo a Windows: ⌘→Ctrl, atajos del Mac, scancodes, Unicode |
| `internal/platform` | Lo nativo: DXGI Desktop Duplication, SendInput, portapapeles, monitores, energía. Fuera de Windows: patrón de prueba |
| `internal/update` | Actualizador: busca el release `win-v` más nuevo, verifica la firma y reemplaza el exe |
| `internal/store` | Identidad y dispositivos, cifrados con DPAPI en `%AppData%\Tinybook` |

## Decisiones

- **Go sin cgo:** el .exe se compila desde el Mac (`GOOS=windows`). Las APIs nativas se llaman por `syscall` y COM por vtable. `dyn.Call` y `comCall` llevan `//go:uintptrescapes`: sin esa directiva, un puntero a una variable local podía quedar apuntando a la pila vieja si Go la movía, y el encoder fallaba al azar.
- **openh264 por software**, descargado de Cisco en el primer arranque (su licencia de patentes cubre el binario que distribuye Cisco), con hash fijo. Usa el modo SCREEN_CONTENT_REAL_TIME, 1 hilo por slice, sin keyframes periódicos y sin saltos internos de cuadros. Si en el PC real el encode es caro, el siguiente paso es Media Foundation por hardware.
- **Video directo por DataChannel** (el modo por defecto de la PWA): mismo formato de trozos y mismo control de tasa que `DirectVideo.swift`. La pista de WebRTC queda como respaldo, con bitrate fijo porque Pion no trae estimación de ancho de banda.
- **Captura y encode desacoplados:** cada cuadro se convierte y queda pendiente, y se codifica cuando el canal tiene lugar. Con la red lenta se saltan cuadros intermedios, pero el último siempre sale.
- **Sin pantalla virtual:** "A la medida" transmite el monitor principal escalado a los píxeles del teléfono. Una pantalla virtual de verdad necesitaría un driver IddCx firmado.
- **Ventanas (servidor y QR):** páginas servidas en `127.0.0.1` con una ruta aleatoria, que Edge muestra en modo app (`--app`, sin barra de dirección, con perfil propio en `%LocalAppData%\Tinybook\ventana`). Se cierran solas al terminar. Sin Edge ni Chrome se abren en el navegador predeterminado. Se prefirió a WebView2 porque no agrega COM ni dependencias. El QR nunca se escribe a disco.

## Probado

- En el Mac: el encoder real (ffprobe decodifica la salida), la sesión completa contra un viewer en Go que hace lo mismo que `web/src/lib/session.ts` (pairing con firma ECDSA y fingerprints DTLS, display.state, input, keyframe directo), con `-race`, y la señalización y la página de pairing contra el Worker real.
- **Sin probar todavía en Windows real:** captura DXGI, SendInput, portapapeles, bandeja. `Tinybook.exe -selftest` prueba la captura y el encoder en el PC.
