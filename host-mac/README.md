# host-mac

App de barra de menú del Mac. Es un paquete SwiftPM, sin proyecto de Xcode:

| Target | Qué es |
|---|---|
| `DuoCore` | Captura de pantalla (ScreenCaptureKit), protocolo generado y utilidades compartidas |
| `DuoHost` | La app: señalización firmada, sesión WebRTC, pairing, Keychain y el menú |
| `DuoLatency` | El emisor del spike de latencia, para volver a medir ([spikes/README.md](../spikes/README.md) §3b) |

## Uso

```sh
make app       # arma y firma build.noindex/Tinybook.app
make install   # la copia a ~/Applications y la abre
make run       # la corre con los logs en la terminal
make latency ARGS="--load scroll"
make release   # arma dist/Tinybook-<versión>.dmg (exige el certificado; DUO_VERSION=0.2.0 para otra versión)
make publish   # lo sube como release v<versión> a GitHub (necesita gh)
```

Instalar desde el DMG, sin compilar: [docs/instalar-mac.md](../docs/instalar-mac.md). El DMG no lleva Developer ID ni notarización: la primera vez se abre con *Abrir de todas formas*. Va firmado con el certificado de abajo, nunca ad-hoc, porque con ad-hoc macOS olvidaría los permisos en cada actualización. Si el certificado cambia, todos tienen que volver a darlos una vez, así que guarda una copia exportada (.p12).

La primera vez, macOS pide el permiso de **Grabación de pantalla** (y desde E2, **Accesibilidad**). El menú **Permisos** muestra el estado y abre los Ajustes.

## Certificado de firma (una vez)

macOS asocia los permisos y el acceso al Keychain a la firma de la app. Con la firma ad-hoc que usa SwiftPM por defecto, cada build parece una app nueva: hay que volver a dar los permisos y el Llavero pregunta cada vez. Con un certificado propio estable, eso no pasa. Es gratis y no requiere cuenta de Apple Developer.

1. Abre **Acceso a Llaveros** → menú **Acceso a Llaveros → Asistente para certificados → Crear un certificado…**
2. Nombre: **`Tinybook`** (exacto). Tipo de identidad: **Raíz autofirmada**. Tipo de certificado: **Firma de código**.
3. Crear. `make app` lo detecta solo; si no existe, firma ad-hoc y lo avisa.
4. Exporta una copia (clic derecho → Exportar, formato .p12 con contraseña) y guárdala: el certificado es la identidad de la app para los permisos de macOS.

Hasta 2026-12 la app se llamaba "MacBook Duo" (bundle id `dev.macbookduo.host`, certificado "MacBook Duo Dev"). Al primer arranque, Tinybook copia las preferencias y lo guardado en el Llavero del nombre viejo; los permisos de Grabación de pantalla y Accesibilidad hay que darlos de nuevo una vez.

Para usar otro nombre: `DUO_SIGN_IDENTITY="Mi certificado" make app`.

## Variables de desarrollo

| Variable | Efecto |
|---|---|
| `DUO_SERVER=http://127.0.0.1:8787` | Usa el Worker local (`cd cloud && npx wrangler dev`) sin cambiar el servidor guardado. El servidor normal se pide al primer arranque y se guarda en `defaults` (`io.github.sshlpe.tinybook server`); se cambia en el menú → *Cambiar servidor…* |
| `DUO_STORE_DIR=/ruta` | Guarda identidad y dispositivos en archivos en vez del Keychain (solo para pruebas automáticas). Además escribe el enlace de pairing en el log. |
| `DUO_DEV_PAIR=1` | Abre la ventana de emparejamiento al arrancar |
