# Tinybook

Control remoto del computador desde el **iPhone**, diseñado para que se sienta como **usar un Mac**: con sus gestos, sus atajos y un teclado que no hay que volver a aprender. Pensado para el iPhone Duo (plegable), funciona en cualquier iPhone. El computador puede ser un **Mac** o un **PC con Windows** (en prueba). Es la alternativa a Chrome Remote Desktop: gratis, sin cuentas y open source.

> **Estado (2026-12-20):**
> - **Mac: instalable.** [Descargar Tinybook para Mac](https://github.com/sshlpe/macbook-duo/releases/latest) (DMG, Apple Silicon, macOS 14+). Video a la medida del teléfono, teclado Mac con atajos, trackpad, pantalla táctil, portapapeles, subir archivos, sonido y bloqueo con Face ID. Se actualiza sola.
> - **Windows: en prueba.** [Releases `win-v…`](https://github.com/sshlpe/macbook-duo/releases) (Windows 10/11, x64). Video, teclado, puntero y portapapeles; todavía sin sonido, archivos ni pantalla virtual. Se actualiza sola.
> - **Teléfono:** varios computadores por teléfono; al abrir la app eliges a cuál conectarte, viendo cuáles están prendidos.
>
> Lo pendiente está en [docs/plan-mvp.md](docs/plan-mvp.md#pendientes-al-2026-12-20).

Licencia [MIT](LICENSE).

## Cómo funciona

Son tres piezas:

```
  Mac o PC                    Servidor (Worker de Cloudflare)           iPhone
┌──────────────┐  señalización ┌─────────────────────────────┐ señalización ┌──────────────┐
│ App Tinybook │◄────────────►│ sirve la app del teléfono    │◄────────────►│ App web      │
│ (barra menú) │              │ y presenta PC ↔ teléfono     │              │ (Safari)     │
└──────┬───────┘              └─────────────────────────────┘              └──────┬───────┘
       └────────────── video, sonido, teclado y puntero: directo (WebRTC) ──────────┘
```

| Pieza | Qué hace | Tecnología |
|---|---|---|
| **App del Mac** | App de barra de menú. Captura la pantalla (o una pantalla virtual del tamaño del teléfono) e inyecta teclado, puntero, gestos y atajos. | Swift, ScreenCaptureKit, libwebrtc, CGEvent |
| **App de Windows** | Ícono en la bandeja. Captura el monitor e inyecta teclado y puntero; ⌘ funciona como Ctrl y los atajos de sistema se traducen (⌘⇥ → Alt+Tab). Un solo `.exe`, sin instalador. | Go (sin cgo), DXGI, openh264, Pion WebRTC, SendInput |
| **App del teléfono** | App web que se instala desde Safari en la pantalla de inicio. Video, trackpad, teclados y modos por postura (compacto, laptop, libro y tablet). | Svelte 5, TypeScript, WebRTC, APIs de plegado |
| **Servidor** | Un Worker de Cloudflare: sirve la app del teléfono y la página de descargas, y presenta al computador y al teléfono para que se conecten. El video **no** pasa por aquí. TURN como respaldo opcional. | Cloudflare Workers, Durable Objects, Realtime TURN |

- **No hay cuentas.** El computador y el teléfono se emparejan escaneando un QR, y el teléfono pide Face ID al elegir a qué computador conectarse. Detalle en [docs/seguridad.md](docs/seguridad.md).
- **Un teléfono, varios computadores.** Emparejas cada uno una vez; al abrir la app ves la lista con cuáles están prendidos y eliges.
- **Un servidor sirve a varios computadores.** Cada uno se registra solo la primera vez que se conecta, con una clave propia; nadie ve el computador de otro. Con un [código de invitación](#montar-tu-servidor), solo quien lo tenga puede registrar computadores nuevos. Así, una persona puede montar el servidor y compartir su URL con familia o amigos.
- **El servidor es la única parte que alguien tiene que montar**, y se hace una vez. Quien solo usa Tinybook no necesita Node, Cloudflare ni herramientas de desarrollo: solo la URL.

## Qué necesitas

**Para usarlo:**

- Un **Mac con chip Apple** (M1 o posterior) y macOS 14 o superior; en un Mac Intel hay que [compilar la app](#compilar). O un **PC con Windows 10 u 11** (x64), en prueba.
- Un **iPhone** con iOS reciente (probado en iOS 26). En Android la app web debería funcionar, pero todavía no se ha probado.
- La **URL de un servidor Tinybook**, por ejemplo `https://macbook-duo.alguien.workers.dev`: la tuya (ver [Montar tu servidor](#montar-tu-servidor)) o la de alguien de confianza. Si el servidor tiene código de invitación, también el código.

Sobre usar el servidor de otra persona: quien lo opera sirve la app del teléfono, así que en teoría podría modificarla. Úsalo solo si confías en esa persona. Además, la app del teléfono queda atada a esa URL: si el servidor cambia de dirección, hay que reinstalarla y volver a emparejar.

**Para montar el servidor** (una vez, lo hace una sola persona): Node 20 o superior y una cuenta gratis de Cloudflare.

## Instalar

**La forma fácil:** quien opera el servidor te manda un enlace a su página de descargas, `https://<servidor>/descargar#invite=<código>`. Ábrelo **en el computador**: detecta si es Mac o Windows, ofrece el instalador que corresponde y te muestra qué pegar cuando la app pida el servidor (la URL con el código ya incluido). El código va después del `#`, así que no llega al servidor ni queda en registros. Desde el menú de la app del Mac, *Instalar en otro computador…* abre esa misma página.

**1. App del computador: Mac**

1. Baja `Tinybook-<versión>.dmg` del [último release](https://github.com/sshlpe/macbook-duo/releases/latest), ábrelo y arrastra **Tinybook** a **Aplicaciones**. Ábrela desde Aplicaciones, no desde el DMG ni desde Descargas.
2. La app no está notarizada por Apple, así que macOS la bloquea la primera vez: cierra el aviso, ve a **Ajustes del Sistema → Privacidad y seguridad** y pulsa **Abrir de todas formas**. Detalle en [docs/instalar-mac.md](docs/instalar-mac.md).
3. La app aparece en la barra de menú y **pide la URL del servidor** (y el código de invitación, si el servidor lo usa; pegar el enlace con `#invite=` completa los dos). Se cambia después en el menú → *Cambiar servidor…*
4. Da los permisos que pide macOS: **Grabación de pantalla** (video y sonido) y **Accesibilidad** (teclado y puntero). El menú *Permisos* muestra el estado. Si el Llavero pregunta si la app puede leer sus datos, elige *Permitir siempre*.
5. Opcional: menú → *Abrir al iniciar sesión*.

**1. App del computador: Windows (en prueba)**

1. Baja `Tinybook.exe` del último release `win-v…` de [Releases](https://github.com/sshlpe/macbook-duo/releases) (o desde la página de descargas) y déjalo en una carpeta tuya, por ejemplo `Documentos\Tinybook`. No en *Archivos de programa*: desde ahí no se puede actualizar solo.
2. Al abrirlo, si aparece *Windows protegió tu PC*: **Más información → Ejecutar de todas formas** (no está firmado con un certificado de pago).
3. Se abre una página en el navegador que pide el servidor y el código de invitación. Después aparece el QR.
4. El ícono queda en la bandeja: gris esperando, naranja con el teléfono conectado, rojo sin servidor. Si algo falla, el registro está en `%AppData%\Tinybook\host.log`. Detalle en [docs/instalar-windows.md](docs/instalar-windows.md).

**2. App del teléfono y emparejar**

1. En el iPhone, abre la URL del servidor en **Safari** → Compartir → **Agregar a pantalla de inicio**, y ábrela desde ahí.
2. En el computador: menú de Tinybook → **Emparejar un teléfono…** Muestra un código QR.
3. En la app del teléfono, toca **Emparejar** y escanea el código desde la app (no con la Cámara: la app instalada no comparte datos con Safari). Después activa Face ID, que es obligatorio.
4. Para otro computador: en la lista *Tus computadores*, **+ Agregar otro computador** y escanea su QR. Desde un computador conectado, Ajustes → *Desconectar* vuelve a la lista. Para borrar uno: **⋯** a su derecha → *Olvidar*.

En el iPhone Duo, los modos por postura (laptop, libro, tablet) usan dos APIs que Safari trae detrás de flags: Ajustes → Apps → Safari → Avanzado → Feature Flags → activa las de **Device Posture** y **Viewport Segments**. Sin ellas funciona en modo tablet.

## Actualizar

Cada app se actualiza por separado:

- **App del teléfono:** se actualiza sola. La sirve el servidor, así que cuando quien lo opera despliega una versión nueva, el teléfono la carga la próxima vez que se abre la app.
- **App del Mac:** desde la 0.2.0, **se actualiza desde el menú**. Revisa GitHub al arrancar y una vez al día. Si hay una versión nueva, pregunta (*Actualizar / Más tarde / Saltar esta versión*), la descarga, comprueba que esté firmada con el mismo certificado que la instalada, reemplaza la app y la vuelve a abrir. No hace falta *Abrir de todas formas* otra vez, y se conservan los permisos, el servidor y los teléfonos emparejados. También está en el menú → *Buscar actualizaciones…*. Si no se puede (por ejemplo, un usuario sin permiso para escribir en Aplicaciones), abre la página del release para hacerlo a mano. La 0.1.0 no trae el actualizador: para pasar a la 0.2.x hay que bajar el DMG a mano una vez.
- **App de Windows:** igual que la del Mac. Revisa una vez al día (y desde el ícono → *Buscar actualizaciones*), comprueba la firma Ed25519 de la versión nueva, reemplaza el `.exe` y se reinicia.

Como el teléfono se actualiza al tiro y el computador una vez al día, pueden quedar desfasados (por ejemplo, un computador que lleva días prendido). Al conectar, el teléfono compara versiones: si la app del computador es anterior, lo avisa antes de usarlo y ofrece **actualizarla** desde el mismo teléfono. El computador se actualiza solo, sin preguntar en su pantalla (el permiso lo da el teléfono emparejado), y la conexión vuelve en unos segundos. Detalle en [docs/protocolo.md § Versionado](docs/protocolo.md#5-versionado).

## Montar tu servidor

Lo hace una persona, una vez. Todo cabe en el plan gratuito de Cloudflare (Workers + Durable Objects). Node y Wrangler se usan solo aquí: para desplegar en tu cuenta. La app del Mac y el teléfono no los necesitan.

```sh
git clone https://github.com/sshlpe/macbook-duo.git && cd macbook-duo
npm --prefix web install && npm --prefix cloud install
cd cloud
npx wrangler login      # abre el navegador para autorizar tu cuenta de Cloudflare
npm run deploy          # arma la app del teléfono y despliega; al final muestra la URL, p. ej. https://macbook-duo.tu-usuario.workers.dev
```

Si es tu primer Worker, Wrangler te pide elegir un subdominio de `workers.dev`. Esa URL es la que se pega en la app del Mac y se abre en el teléfono.

**Actualizar el servidor:** `git pull` y `npm run deploy` en `cloud/`. Así llega la versión nueva de la app del teléfono a todos los que usan tu servidor.

**Recomendado: código de invitación.** La URL de tu Worker no es secreta, y cualquiera que la tenga puede registrar su propio computador en ella y gastar tu cupo de TURN. Con un código, solo quien lo tenga puede registrar computadores **nuevos**; los ya registrados no cambian. La app lo pide junto con la URL la primera vez. No distingue mayúsculas, espacios ni guiones.

```sh
cd cloud
npx wrangler secret put INVITE_CODE   # por ejemplo ABCD-EFGH-JKLM; se lo das a quien quieras invitar
```

Para cambiarlo, vuelve a correr el comando: los computadores ya registrados siguen funcionando y el código viejo deja de servir para registrar nuevos.

**Opcional: relevo TURN.** Sin TURN, la conexión es directa entre el Mac y el teléfono, y funciona en la mayoría de las redes (wifi de casa, datos móviles). En redes que la bloquean (algunas wifi de oficinas, hoteles o universidades), el video tiene que pasar por un relevo. Cloudflare Realtime TURN cuesta $0,05/GB con 1.000 GB gratis al mes, y lo paga la cuenta del servidor. El Worker pone un tope por Mac (`TURN_MONTHLY_GB` en `cloud/wrangler.jsonc`, 20 por defecto) y por relevo el video baja a 3 Mbps.

1. En el panel de Cloudflare: **Realtime → TURN Server → Create**. Anota el **Key ID** y el **secreto** (se muestra una sola vez).
2. **My Profile → API Tokens → Create Token → Custom**, con el permiso **Account → Account Analytics → Read**. Sirve para medir el uso por Mac.
3. Carga los cuatro secretos (cada comando te pide el valor):

```sh
cd cloud
npx wrangler secret put TURN_KEY_ID
npx wrangler secret put TURN_KEY_API_TOKEN
npx wrangler secret put CF_ACCOUNT_ID        # el Account ID que aparece en el panel de Workers
npx wrangler secret put CF_ANALYTICS_TOKEN
```

En la app, *Ajustes → Detalles de conexión → Relevo* muestra si está disponible.

## Compilar

**App del Mac** (para un Mac Intel o para desarrollar). Requiere las herramientas de línea de comandos de Xcode (Swift 6: `xcode-select --install`).

1. Crea el certificado de firma (una vez, gratis): [host-mac/README.md → Certificado de firma](host-mac/README.md#certificado-de-firma-una-vez). Sin él funciona igual, pero macOS vuelve a pedir los permisos en cada build.
2. `cd host-mac && make install`.

**App de Windows:** se compila desde el Mac (o cualquier sistema con Go), sin un PC con Windows: `make -C host-win windows` deja `host-win/dist/Tinybook.exe`. Más en [host-win/README.md](host-win/README.md).

**Desarrollo:** `cd cloud && npx wrangler dev` levanta el Worker local y `DUO_SERVER=http://127.0.0.1:8787 make -C host-mac run` corre la app del Mac contra él sin tocar su configuración. Los íconos de todas las plataformas salen de `design/icon/generar.sh`.

**Publicar una versión** (el flujo del proyecto: cada cambio se instala y se prueba en el propio Mac antes de publicarlo):

- Mac: `make -C host-mac publish DUO_VERSION=x.y.z NOTES="…"` arma el DMG firmado y crea el release `mac-vx.y.z`, que es el *latest* del repo.
- Windows: `make -C host-win publish VERSION=x.y.z NOTES="…"` firma el `.exe` (necesita la clave privada de actualización) y crea `win-vx.y.z`, sin marcarlo como *latest*.
- Los dos exigen que el commit esté en GitHub y lo etiquetan. `NOTES` son las novedades que muestra el diálogo de actualización. Después de publicar, sube la versión por defecto del Makefile para que los builds locales no se confundan con el release.

## Prioridades de producto

1. **Diseño:** cada control es o el del iPhone o el del Mac, nunca un híbrido inventado como el teclado de Chrome Remote Desktop.
2. **Gestos:** todos los del trackpad del Mac, con inercia real.
3. **Comandos:** todos los atajos, incluidos los de sistema (**⌘⇧5**). Las capturas llegan al teléfono.
4. **Puntero:** trackpad o **pantalla táctil** (el dedo hace clic donde toca, desliza para el scroll en los dos ejes y acepta gestos de trackpad). Con el teclado abierto, la pantalla lo es todo.
5. **$0 de mantenimiento**, compartible y con camino para crecer.

## Documentos

| Doc | Contenido |
|---|---|
| [docs/opciones.md](docs/opciones.md) | **Pros y contras de cada decisión**: host, transporte, auth, infra, framework y distribución sin pagar a Apple |
| [docs/diseno.md](docs/diseno.md) | Principios, specs del Duo, modos por postura, **teclado** (4 opciones) y **puntero** (4 opciones) |
| [docs/gestos-y-comandos.md](docs/gestos-y-comandos.md) | Mapa completo de gestos, niveles de fidelidad de inyección, ⌘⇧5 y atajos de sistema |
| [docs/arquitectura.md](docs/arquitectura.md) | Componentes, flujo de conexión y riesgos |
| [docs/protocolo.md](docs/protocolo.md) | Señalización, canales WebRTC y mensajes |
| [docs/seguridad.md](docs/seguridad.md) | Modelo de amenazas, pairing y autenticación |
| [docs/plan-mvp.md](docs/plan-mvp.md) | Plan del MVP: etapas E1–E6, qué se prueba en cada una y decisiones pendientes |
| [Mockups de los 4 modos](https://claude.ai/artifact/5J5TZRd786EUedc1sMnN8h) | Canvas con laptop, tablet, libro y compacto a tamaño real de viewport (privado) |

## Fases

Es una herramienta personal y open source, no un producto: no hay servicio hospedado ni pagos, y cada quien monta su Worker ([decisión](docs/plan-mvp.md#después-del-mvp-anotado-el-2026-12-19-revisado-el-mismo-día)).

| Fase | Entregable | Estado |
|---|---|---|
| **1. Definiciones** | Docs + mockups de los 4 modos | ✅ |
| **2. Spikes + MVP** | APIs de plegado, ⌘⇧5 sintético, latencia WebRTC; video + trackpad | ✅ (~100 ms p50 a 2940×1912; detalle en [spikes/README.md](spikes/README.md)) |
| **3. Teclado y comandos** | Teclado Mac, fila de atajos, paleta de comandos, portapapeles, capturas al teléfono | ✅ |
| **4. Duo y gestos** | Pantalla virtual, modos por postura, gestos N2 | ✅ (N3 queda como experimento) |
| **5. Remoto y compartir** | TURN, pairing por QR, app del Mac descargable | ✅ DMG en [Releases](https://github.com/sshlpe/macbook-duo/releases) sin notarizar; falta probar una sesión completa por TURN |
| **6. Varios computadores y Windows** | Lista de computadores en el teléfono, actualizadores, página de descargas, código de invitación, app de Windows | 🟡 Hecho; falta probar Windows en un PC real, multipantalla en el Duo y Android |

Lo que sigue está en la [lista de pendientes](docs/plan-mvp.md#pendientes-al-2026-12-20).

## Decisiones tomadas

- Mac Host en **Swift nativo** ([opciones §1](docs/opciones.md#1-host-en-el-mac)). Host de Windows en **Go**, sin cgo: se compila desde el Mac y es un solo `.exe`.
- **WebRTC** P2P ([§2](docs/opciones.md#2-transporte-de-video-e-input)).
- **Sin cuentas**, con pairing por QR ([§3](docs/opciones.md#3-señalización-cuentas-y-autenticación)).
- Cloudflare **free** ([§4](docs/opciones.md#4-infraestructura-gratis-hoy-escalable-mañana)).
- **Servidor:** cada instalación usa su propio Worker en `*.workers.dev` (gratis); no hay un servidor central.
- **Teclado:** teclado Mac propio (español ISO) con fila de atajos, menú de caracteres al mantener una tecla y paleta de comandos. El teclado de iOS se quitó tras probarlo en el Duo (iOS 26 rompe el alto de la PWA con él abierto) ([diseno § Teclado](docs/diseno.md#teclado)).
- **Puntero:** pantalla táctil (P2) con el esquema de gestos definido, que es el modo por defecto con el teclado abierto; trackpad (P1) donde haya espacio ([diseno § Pantalla táctil](docs/diseno.md#pantalla-táctil-p2)).
- **Gestos continuos (N3):** se incluyen como opción **experimental** y desactivable, con caída automática a N2 ([gestos](docs/gestos-y-comandos.md)).
- **Distribución del Mac:** DMG en GitHub Releases, firmado con un certificado propio y sin notarizar (se abre una vez con *Abrir de todas formas*). Sin Developer ID ni Sparkle, para mantener el costo en $0 ([plan](docs/plan-mvp.md#pendientes-al-2026-12-20)).
- **Distribución de Windows:** `.exe` sin firma Authenticode (de pago); las actualizaciones se verifican con una firma Ed25519 propia. Releases separados por plataforma (`mac-v…` y `win-v…`) para que cada actualizador encuentre el suyo.
- **Código de invitación** en el servidor en vez de una URL secreta: la URL termina siendo pública, el código no.
- **Feature flags de Safari:** Device Posture y Viewport Segments se activan en el teléfono. El fallback manual del modo laptop se mantiene igual.
