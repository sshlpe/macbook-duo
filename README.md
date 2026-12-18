# MacBook Duo

Control remoto del Mac desde el **iPhone Duo**, diseñado para que se sienta como **usar un Mac**: con sus gestos, sus atajos y un teclado que no hay que volver a aprender. Es la alternativa a Chrome Remote Desktop: gratis, compartible y open source.

> **Estado: Fase 1 cerrada (2026-12-18).** Todas las decisiones están tomadas. Lo siguiente es la Fase 2: spikes + MVP.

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
- **Dominio:** `*.workers.dev` (gratis). El MVP es de uso exclusivamente personal, así que migrar a un dominio propio más adelante (antes de compartir) no afecta a nadie.
- **Teclado:** el teclado Mac propio y el de iOS + fila Mac están disponibles en todos los modos, con un botón para alternar y la elección recordada por modo. Por defecto: teclado Mac en laptop, iOS + fila Mac en tablet, libro y compacto; paleta de comandos y compositor en todos ([diseno § Teclado](docs/diseno.md#teclado)).
- **Puntero:** pantalla táctil (P2) con el esquema de gestos definido, que es el modo por defecto con el teclado abierto; trackpad (P1) donde haya espacio ([diseno § Pantalla táctil](docs/diseno.md#pantalla-táctil-p2)).
- **Gestos continuos (N3):** se incluyen como opción **experimental** y desactivable, con caída automática a N2 ([gestos](docs/gestos-y-comandos.md)).
- **Feature flags de Safari:** Device Posture y Viewport Segments se activan en el teléfono. El fallback manual del modo laptop se mantiene igual.

## Primer paso de la Fase 2: spikes

Antes de construir el MVP, cuatro pruebas cortas validan los supuestos de los que depende el diseño:

1. **APIs de plegado en la PWA standalone:** ✅ funcionan; la regla de detección de modo está en `docs/diseno.md`.
2. **Atajos sintéticos:** ✅ ⌘⇧5 y la batería funcionan por el tap HID (`spikes/atajos/`).
3. **Latencia WebRTC Mac → Safari:** ✅ con el emisor nativo (`host-mac/`), ~100 ms p50 y ~135 ms p95, estables, a 2940×1912. El emisor en Chrome no sirvió de referencia porque comprime por software. Detalle en `spikes/README.md`.
4. **Teclado físico en la PWA:** ⏸ pendiente; requiere un teclado Bluetooth y no bloquea el MVP.
