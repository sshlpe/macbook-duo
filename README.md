# Tinybook

Control remoto del Mac desde el **iPhone Duo**, diseñado para que se sienta como **usar un Mac**: con sus gestos, sus atajos y un teclado que no hay que volver a aprender. Es la alternativa a Chrome Remote Desktop: gratis, compartible y open source.

> **Estado (2026-12-20): app del Mac instalable.** [**Descargar Tinybook para Mac**](https://github.com/sshlpe/macbook-duo/releases/latest) (DMG, Apple Silicon, macOS 14+). Video del Mac a la medida del teléfono, teclado Mac con atajos, trackpad, pantalla táctil, portapapeles, subir archivos, sonido del Mac y bloqueo con Face ID. Lo pendiente está en [docs/plan-mvp.md](docs/plan-mvp.md#pendientes-al-2026-12-20).

Licencia [MIT](LICENSE).

## Instalar

Cada quien usa **su propio servidor**: un Worker gratis en su cuenta de Cloudflare. Ahí se sirve la app del teléfono y se hace la señalización; el video va directo entre el Mac y el teléfono, no pasa por Cloudflare.

**Necesitas:** un Mac con macOS 14 o superior (para el DMG, con chip Apple: M1 o posterior), Node 20 o superior para desplegar el Worker, una cuenta gratis de Cloudflare y un iPhone con iOS reciente (probado en iOS 26; pensado para el iPhone Duo, pero funciona en cualquier iPhone).

**1. Despliega tu Worker** (una vez):

```sh
git clone https://github.com/sshlpe/macbook-duo.git && cd macbook-duo
npm --prefix web install && npm --prefix cloud install
cd cloud
npx wrangler login      # abre el navegador para autorizar tu cuenta de Cloudflare
npm run deploy          # arma la app web y despliega; al final muestra la URL, p. ej. https://macbook-duo.tu-usuario.workers.dev
```

Si es tu primer Worker, Wrangler te pide elegir un subdominio de `workers.dev`. Todo cabe en el plan gratuito (Workers + Durable Objects).

**2. Instala la app del Mac:**

**Opción A: descargar el DMG** (recomendada; Mac con chip Apple).

1. Baja `Tinybook-<versión>.dmg` del [último release](https://github.com/sshlpe/macbook-duo/releases/latest), ábrelo y arrastra **Tinybook** a **Aplicaciones**. Ábrela desde Aplicaciones, no desde el DMG ni desde Descargas.
2. La app no está notarizada por Apple, así que macOS la bloquea la primera vez: cierra el aviso, ve a **Ajustes del Sistema → Privacidad y seguridad** y pulsa **Abrir de todas formas**. Se repite una vez por versión. Detalle en [docs/instalar-mac.md](docs/instalar-mac.md).

**Opción B: compilar** (Mac Intel, o para desarrollar). Requiere las herramientas de línea de comandos de Xcode (Swift 6: `xcode-select --install`).

1. Crea el certificado de firma (una vez, gratis): [host-mac/README.md → Certificado de firma](host-mac/README.md#certificado-de-firma-una-vez). Sin él funciona igual, pero macOS vuelve a pedir los permisos en cada build.
2. `cd host-mac && make install`.

**En los dos casos:**

1. La app aparece en la barra de menú y, la primera vez, **pide la URL de tu Worker** (la del paso 1). Se cambia después en el menú → *Cambiar servidor…*
2. Da los permisos que pide macOS: **Grabación de pantalla** (video y sonido) y **Accesibilidad** (teclado y puntero). El menú *Permisos* muestra el estado. Al instalar una versión nueva, el Llavero pregunta si la app puede leer sus datos: elige *Permitir siempre*. Los permisos se conservan entre versiones.
3. Opcional: menú → *Abrir al iniciar sesión*.

**3. Instala la app del teléfono y empareja:**

1. En el iPhone, abre la URL de tu Worker en **Safari** → Compartir → **Agregar a pantalla de inicio**, y ábrela desde ahí.
2. En el Mac: menú de Tinybook → **Emparejar dispositivo…** Muestra un código QR.
3. En la app del teléfono, toca **Emparejar** y escanea el código desde la app (no con la Cámara: la app instalada no comparte datos con Safari). Después activa Face ID, que es obligatorio.

En el iPhone Duo, los modos por postura (laptop, libro, tablet) usan dos APIs que Safari trae detrás de flags: Ajustes → Apps → Safari → Avanzado → Feature Flags → activa las de **Device Posture** y **Viewport Segments**. Sin ellas funciona en modo tablet.

**4. Opcional: relevo TURN.** Sin TURN, la conexión es directa entre el Mac y el teléfono, y funciona en la mayoría de las redes (wifi de casa, datos móviles). En redes que la bloquean (algunas wifi de oficinas, hoteles o universidades), el video tiene que pasar por un relevo. Cloudflare Realtime TURN cuesta $0,05/GB con 1.000 GB gratis al mes; el Worker pone un tope por Mac (`TURN_MONTHLY_GB` en `cloud/wrangler.jsonc`, 20 por defecto) y por relevo el video baja a 3 Mbps.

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

**Desarrollo:** `cd cloud && npx wrangler dev` levanta el Worker local y `DUO_SERVER=http://127.0.0.1:8787 make -C host-mac run` corre la app del Mac contra él sin tocar su configuración. Para publicar una versión: `make -C host-mac publish DUO_VERSION=x.y.z` arma el DMG firmado y crea el release en GitHub. Más en [host-mac/README.md](host-mac/README.md).

## Prioridades de producto

1. **Diseño:** cada control es o el del iPhone o el del Mac, nunca un híbrido inventado como el teclado de Chrome Remote Desktop.
2. **Gestos:** todos los del trackpad del Mac, con inercia real.
3. **Comandos:** todos los atajos, incluidos los de sistema (**⌘⇧5**). Las capturas llegan al teléfono.
4. **Puntero:** trackpad o **pantalla táctil** (el dedo hace clic donde toca, desliza para el scroll en los dos ejes y acepta gestos de trackpad). Con el teclado abierto, la pantalla lo es todo.
5. **$0 de mantenimiento**, compartible y con camino para crecer.

## Piezas

| Componente | Qué hace | Tecnología |
|---|---|---|
| **Mac Host** | App de barra de menú. Captura la pantalla (o una pantalla virtual del tamaño del Duo) e inyecta input, gestos y atajos. | Swift, ScreenCaptureKit, libwebrtc, CGEvent |
| **Cliente** | PWA instalada desde Safari. Video, trackpad, teclados y modos por postura (compacto, laptop, libro y tablet). | Svelte 5, TypeScript, WebRTC, APIs de plegado |
| **Cloud** | Sirve la PWA y hace la señalización. TURN como respaldo. El video **no** pasa por aquí. | Cloudflare Workers, Durable Objects, Realtime TURN |

No hay cuentas: un Mac y un teléfono se emparejan escaneando un QR.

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

Lo que sigue (varios dispositivos, multipantalla, host para Windows) está en la [lista de pendientes](docs/plan-mvp.md#pendientes-al-2026-12-20).

## Decisiones tomadas

- Mac Host en **Swift nativo** ([opciones §1](docs/opciones.md#1-host-en-el-mac)).
- **WebRTC** P2P ([§2](docs/opciones.md#2-transporte-de-video-e-input)).
- **Sin cuentas**, con pairing por QR ([§3](docs/opciones.md#3-señalización-cuentas-y-autenticación)).
- Cloudflare **free** ([§4](docs/opciones.md#4-infraestructura-gratis-hoy-escalable-mañana)).
- **Servidor:** cada instalación usa su propio Worker en `*.workers.dev` (gratis); no hay un servidor central.
- **Teclado:** teclado Mac propio (español ISO) con fila de atajos, menú de caracteres al mantener una tecla y paleta de comandos. El teclado de iOS se quitó tras probarlo en el Duo (iOS 26 rompe el alto de la PWA con él abierto) ([diseno § Teclado](docs/diseno.md#teclado)).
- **Puntero:** pantalla táctil (P2) con el esquema de gestos definido, que es el modo por defecto con el teclado abierto; trackpad (P1) donde haya espacio ([diseno § Pantalla táctil](docs/diseno.md#pantalla-táctil-p2)).
- **Gestos continuos (N3):** se incluyen como opción **experimental** y desactivable, con caída automática a N2 ([gestos](docs/gestos-y-comandos.md)).
- **Distribución del Mac:** DMG en GitHub Releases, firmado con un certificado propio y sin notarizar (se abre una vez con *Abrir de todas formas*). Sin Developer ID ni Sparkle, para mantener el costo en $0 ([plan](docs/plan-mvp.md#pendientes-al-2026-12-20)).
- **Feature flags de Safari:** Device Posture y Viewport Segments se activan en el teléfono. El fallback manual del modo laptop se mantiene igual.
