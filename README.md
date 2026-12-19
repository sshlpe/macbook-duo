# MacBook Duo

Control remoto del Mac desde el **iPhone Duo**, diseñado para que se sienta como **usar un Mac**: con sus gestos, sus atajos y un teclado que no hay que volver a aprender. Es la alternativa a Chrome Remote Desktop: gratis, compartible y open source.

> **Estado: primera versión usable (2026-12-19).** Video del Mac a la medida del teléfono, teclado Mac con atajos, trackpad, pantalla táctil, portapapeles, subir archivos, sonido del Mac y bloqueo con Face ID. Lo pendiente está en [docs/plan-mvp.md](docs/plan-mvp.md#estado-al-cerrar-la-primera-versión-2026-12-19).

Licencia [MIT](LICENSE).

## Instalar

Cada quien usa **su propio servidor**: un Worker gratis en su cuenta de Cloudflare. Ahí se sirve la app del teléfono y se hace la señalización; el video va directo entre el Mac y el teléfono, no pasa por Cloudflare.

**Necesitas:** un Mac con macOS 14 o superior y las herramientas de línea de comandos de Xcode (Swift 6: `xcode-select --install`), Node 20 o superior, una cuenta gratis de Cloudflare y un iPhone con iOS reciente (probado en iOS 26; pensado para el iPhone Duo, pero funciona en cualquier iPhone).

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

1. Crea el certificado de firma (una vez, gratis): [host-mac/README.md → Certificado de firma](host-mac/README.md#certificado-de-firma-una-vez). Sin él funciona igual, pero macOS vuelve a pedir los permisos en cada build.
2. `cd host-mac && make install`. La app aparece en la barra de menú y, la primera vez, **pide la URL de tu Worker** (la del paso 1). Se cambia después en el menú → *Cambiar servidor…*
3. Da los permisos que pide macOS: **Grabación de pantalla** (video y sonido) y **Accesibilidad** (teclado y puntero). El menú *Permisos* muestra el estado. Al instalar una versión nueva, el Llavero pregunta si la app puede leer sus datos: elige *Permitir siempre*.
4. Opcional: menú → *Abrir al iniciar sesión*.

**3. Instala la app del teléfono y empareja:**

1. En el iPhone, abre la URL de tu Worker en **Safari** → Compartir → **Agregar a pantalla de inicio**, y ábrela desde ahí.
2. En el Mac: menú de MacBook Duo → **Emparejar dispositivo…** Muestra un código QR.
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

**Desarrollo:** `cd cloud && npx wrangler dev` levanta el Worker local y `DUO_SERVER=http://127.0.0.1:8787 make -C host-mac run` corre la app del Mac contra él sin tocar su configuración. Más en [host-mac/README.md](host-mac/README.md).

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

> **MVP (Fases 2–4) = solo para uso personal.** Se aceptan atajos, como el dominio `workers.dev` o configuraciones a mano, siempre que no comprometan la arquitectura final: el protocolo, el pairing y P2P se construyen como en la versión final desde el inicio.

| Fase | Entregable | Criterio de salida |
|---|---|---|
| **1. Definiciones** ✅ | Docs + mockups navegables de los 4 modos | Decisiones cerradas y mockups revisados |
| **2. Spikes + MVP** (siguiente) | Spikes: APIs de plegado en la PWA, ⌘⇧5 sintético, latencia WebRTC en Safari. MVP: video + trackpad en LAN. | Latencia < 80 ms en LAN, lista de atajos verificada |
| **3. Teclado y comandos** | Teclado Mac, fila de modificadores, paleta de comandos, portapapeles y capturas al teléfono | Escribir y usar ⌘⇧5 sin fricción |
| **4. Duo y gestos** | Pantalla virtual, modos por postura, gestos N2 y experimento N3 | Cambio de postura en < 1 s |
| **5. Remoto y compartir** | TURN, QR pairing pulido, releases firmadas y Sparkle | Una persona externa lo instala siguiendo solo el README |

## Decisiones tomadas

- Mac Host en **Swift nativo** ([opciones §1](docs/opciones.md#1-host-en-el-mac)).
- **WebRTC** P2P ([§2](docs/opciones.md#2-transporte-de-video-e-input)).
- **Sin cuentas**, con pairing por QR ([§3](docs/opciones.md#3-señalización-cuentas-y-autenticación)).
- Cloudflare **free** ([§4](docs/opciones.md#4-infraestructura-gratis-hoy-escalable-mañana)).
- **Servidor:** cada instalación usa su propio Worker en `*.workers.dev` (gratis); no hay un servidor central.
- **Teclado:** teclado Mac propio (español ISO) con fila de atajos, menú de caracteres al mantener una tecla y paleta de comandos. El teclado de iOS se quitó tras probarlo en el Duo (iOS 26 rompe el alto de la PWA con él abierto) ([diseno § Teclado](docs/diseno.md#teclado)).
- **Puntero:** pantalla táctil (P2) con el esquema de gestos definido, que es el modo por defecto con el teclado abierto; trackpad (P1) donde haya espacio ([diseno § Pantalla táctil](docs/diseno.md#pantalla-táctil-p2)).
- **Gestos continuos (N3):** se incluyen como opción **experimental** y desactivable, con caída automática a N2 ([gestos](docs/gestos-y-comandos.md)).
- **Feature flags de Safari:** Device Posture y Viewport Segments se activan en el teléfono. El fallback manual del modo laptop se mantiene igual.

## Primer paso de la Fase 2: spikes

Antes de construir el MVP, cuatro pruebas cortas validan los supuestos de los que depende el diseño:

1. **APIs de plegado en la PWA standalone:** ✅ funcionan; la regla de detección de modo está en `docs/diseno.md`.
2. **Atajos sintéticos:** ✅ ⌘⇧5 y la batería funcionan por el tap HID (`spikes/atajos/`).
3. **Latencia WebRTC Mac → Safari:** ✅ con el emisor nativo (`host-mac/`), ~100 ms p50 y ~135 ms p95, estables, a 2940×1912. El emisor en Chrome no sirvió de referencia porque comprime por software. Detalle en `spikes/README.md`.
4. **Teclado físico en la PWA:** ⏸ pendiente; requiere un teclado Bluetooth y no bloquea el MVP.
