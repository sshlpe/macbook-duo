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
make install   # la copia a ~/Applications y la abre (se niega si DUO_VERSION no es mayor que la publicada)
make run       # la corre con los logs en la terminal
make latency ARGS="--load scroll"
make release   # arma dist/Tinybook-<versión>.dmg con la app instalada, sin compilar (para revisarlo)
make publish NOTES="qué trae"   # publica la app instalada como release mac-v<versión> (necesita gh)
make test-update  # prueba el actualizador con un release falso local, sin publicar nada
```

**Actualizador** (`Sources/DuoHost/Updater.swift`): la app busca el release `mac-v<versión>` más nuevo de este repo (los de Windows son `win-v`) al arrancar y cada 24 h, pregunta, baja el DMG y solo lo instala si la app nueva cumple el *designated requirement* de la que corre: mismo bundle id y mismo certificado (`certificate leaf = H"…"`). Publicar una actualización exige entonces el acceso al repo **y** el `.p12`. El DMG lo baja la app, sin cuarentena, así que Gatekeeper no vuelve a pedir *Abrir de todas formas*. El reemplazo lo hace un script después de que la app sale (dos `mv` en el mismo volumen; si el segundo falla, restaura la versión anterior) y el resultado se avisa al volver a abrir. Las notas del diálogo son el `NOTES` de `make publish`: lo que va antes del `---` del release. Un build ad-hoc no se actualiza. También se puede disparar desde el teléfono conectado cuando su app es más nueva que la del Mac (`host.update`, ver [protocolo § Versionado](../docs/protocolo.md#5-versionado)); ahí el Mac no pregunta, porque el permiso lo da el dispositivo emparejado. `DuoHost --verify-update <dmg>` comprueba un DMG contra la firma de la app sin instalarlo.

**Publicar una versión: lo que se sube es lo que se probó aquí.**

1. Commit y `git push` de los cambios.
2. `make install`: compila, instala en este Mac y graba en el Info.plist de qué commit salió (`TinybookCommit`) y si había cambios sin commit en `host-mac/` (`TinybookDirty`). Se niega si `DUO_VERSION` no es mayor que la última publicada, así este Mac nunca queda atrás de lo publicado.
3. Pruébala en este Mac.
4. `make publish NOTES="…"`: **no compila**. Empaqueta la app instalada en el DMG (comprueba que sea la misma, por cdhash) y la publica con `--target` en su commit. Se niega si la app salió de cambios sin commit, si su commit no está en GitHub, si la versión ya existe o si no es mayor que la publicada.
5. Al terminar sube `DUO_VERSION` (último número + 1) y hace commit de eso; falta el `git push`.

Antes, `make publish` volvía a compilar al publicar, y lo publicado (0.2.0 build 64, 0.2.1 build 70) no era lo instalado aquí (builds 62 y 69), aunque con el mismo número de versión. Las apps instaladas ofrecen la versión nueva en menos de un día, o al momento con *Buscar actualizaciones…*.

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
