# host-mac

App de barra de menú del Mac. Es un paquete SwiftPM, sin proyecto de Xcode:

| Target | Qué es |
|---|---|
| `DuoCore` | Captura de pantalla (ScreenCaptureKit), protocolo generado y utilidades compartidas |
| `DuoHost` | La app: señalización firmada, sesión WebRTC, pairing, Keychain y el menú |
| `DuoLatency` | El emisor del spike de latencia, para volver a medir ([spikes/README.md](../spikes/README.md) §3b) |

## Uso

```sh
make app       # arma y firma build.noindex/MacBook Duo.app
make install   # la copia a ~/Applications y la abre
make run       # la corre con los logs en la terminal
make latency ARGS="--load scroll"
```

La primera vez, macOS pide el permiso de **Grabación de pantalla** (y desde E2, **Accesibilidad**). El menú **Permisos** muestra el estado y abre los Ajustes.

## Certificado de firma (una vez)

macOS asocia los permisos y el acceso al Keychain a la firma de la app. Con la firma ad-hoc que usa SwiftPM por defecto, cada build parece una app nueva: hay que volver a dar los permisos y el Llavero pregunta cada vez. Con un certificado propio estable, eso no pasa. Es gratis y no requiere cuenta de Apple Developer.

1. Abre **Acceso a Llaveros** → menú **Acceso a Llaveros → Asistente para certificados → Crear un certificado…**
2. Nombre: **`MacBook Duo Dev`** (exacto). Tipo de identidad: **Raíz autofirmada**. Tipo de certificado: **Firma de código**.
3. Crear. `make app` lo detecta solo; si no existe, firma ad-hoc y lo avisa.

Para usar otro nombre: `DUO_SIGN_IDENTITY="Mi certificado" make app`.

## Variables de desarrollo

| Variable | Efecto |
|---|---|
| `DUO_SERVER=http://127.0.0.1:8787` | Usa el Worker local (`cd cloud && npx wrangler dev`) sin cambiar el servidor guardado. El servidor normal se pide al primer arranque y se guarda en `defaults` (`dev.macbookduo.host server`); se cambia en el menú → *Cambiar servidor…* |
| `DUO_STORE_DIR=/ruta` | Guarda identidad y dispositivos en archivos en vez del Keychain (solo para pruebas automáticas). Además escribe el enlace de pairing en el log. |
| `DUO_DEV_PAIR=1` | Abre la ventana de emparejamiento al arrancar |
