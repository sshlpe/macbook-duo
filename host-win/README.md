# host-win: Tinybook para Windows (Go)

El mismo host que `host-mac/`, para Windows. Habla el mismo protocolo (`docs/protocolo.md`) contra el mismo Worker, así que la PWA no cambia. Para instalarlo, ver [docs/instalar-windows.md](../docs/instalar-windows.md).

```
make windows   # dist/Tinybook.exe (x64), compilado desde el Mac: sin cgo ni toolchain de C
make test      # pruebas en el Mac (brew install openh264 ffmpeg)
go run ./cmd/tinybook -server https://… -pair   # el host completo en el Mac, con un patrón de prueba
```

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
| `internal/store` | Identidad y dispositivos, cifrados con DPAPI en `%AppData%\Tinybook` |

## Decisiones

- **Go sin cgo:** el .exe se compila desde el Mac (`GOOS=windows`). Las APIs nativas se llaman por `syscall` y COM por vtable. `dyn.Call` y `comCall` llevan `//go:uintptrescapes`: sin esa directiva, un puntero a una variable local podía quedar apuntando a la pila vieja si Go la movía, y el encoder fallaba al azar.
- **openh264 por software**, descargado de Cisco en el primer arranque (su licencia de patentes cubre el binario que distribuye Cisco), con hash fijo. Usa el modo SCREEN_CONTENT_REAL_TIME, 1 hilo por slice, sin keyframes periódicos y sin saltos internos de cuadros. Si en el PC real el encode es caro, el siguiente paso es Media Foundation por hardware.
- **Video directo por DataChannel** (el modo por defecto de la PWA): mismo formato de trozos y mismo control de tasa que `DirectVideo.swift`. La pista de WebRTC queda como respaldo, con bitrate fijo porque Pion no trae estimación de ancho de banda.
- **Captura y encode desacoplados:** cada cuadro se convierte y queda pendiente, y se codifica cuando el canal tiene lugar. Con la red lenta se saltan cuadros intermedios, pero el último siempre sale.
- **Sin pantalla virtual:** "A la medida" transmite el monitor principal escalado a los píxeles del teléfono. Una pantalla virtual de verdad necesitaría un driver IddCx firmado.
- **Pairing en el navegador:** el QR se sirve en `127.0.0.1` con una ruta aleatoria y nunca se escribe a disco. Así no hace falta una ventana nativa.

## Probado

- En el Mac: el encoder real (ffprobe decodifica la salida), la sesión completa contra un viewer en Go que hace lo mismo que `web/src/lib/session.ts` (pairing con firma ECDSA y fingerprints DTLS, display.state, input, keyframe directo), con `-race`, y la señalización y la página de pairing contra el Worker real.
- **Sin probar todavía en Windows real:** captura DXGI, SendInput, portapapeles, bandeja. `Tinybook.exe -selftest` prueba la captura y el encoder en el PC.
