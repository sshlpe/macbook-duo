# Arquitectura

## Vista general

```
                     ┌──────────────── Cloudflare (free) ────────────────┐
                     │                                                   │
                     │  Worker (público; auth = pairing, no cuentas)     │
                     │                    ├─ Static Assets: PWA           │
                     │                    └─ /signal (WebSocket)          │
                     │                         └─ Durable Object "Room"   │
                     │                            (1 por Mac)             │
                     │  Realtime TURN  (solo si P2P falla)                │
                     └──────▲──────────────────────────────▲─────────────┘
                 señalización│(WSS)                          │(WSS) señalización
                            │                               │
┌───────────── Mac ─────────┴──┐                     ┌──────┴──── iPhone Duo ─────┐
│ Mac Host (Swift, menu bar)   │                     │ PWA (Safari standalone)    │
│                              │   WebRTC P2P (ICE)  │                            │
│ ScreenCaptureKit ─► libwebrtc├────── video H.264 ─►│ <video> (decode HW)        │
│  (pantalla real o virtual)   │                     │                            │
│                              │◄── DataChannels ────┤ Trackpad / teclado /       │
│ CGEvent ◄─ InputInjector     │   input + control   │ compositor / postura       │
│ NSPasteboard ◄─► Clipboard   │                     │                            │
│ CGVirtualDisplay (tamaño Duo)│                     │                            │
└──────────────────────────────┘                     └────────────────────────────┘
```

**Principio central:** Cloudflare solo coordina. El video y el input van **peer-to-peer**: directo por LAN cuando están en la misma red y por internet con NAT traversal cuando no. Solo pasan por Cloudflare TURN cuando no hay ruta directa. Así se minimiza la latencia y el consumo de la cuota gratuita.

## Componentes

### Mac Host (Swift)

| Módulo | Responsabilidad |
|---|---|
| `SignalingClient` | WebSocket hacia el Worker. Registra el Mac en su Room y negocia SDP/ICE. |
| `CaptureService` | ScreenCaptureKit (`SCStream`) entrega `CVPixelBuffer` a `RTCVideoSource`. Aplica el FPS objetivo y la región. |
| `PeerSession` | `RTCPeerConnection` (libwebrtc). Gestiona el track de video, los DataChannels y las estadísticas. |
| `InputInjector` | Traduce los mensajes de input a `CGEvent`: mouse, scroll, gestos, teclas y texto Unicode. |
| `VirtualDisplayManager` | Crea, redimensiona y destruye un `CGVirtualDisplay` con la resolución que pida el cliente. |
| `ClipboardBridge` | Sincroniza `NSPasteboard` con el cliente, solo para texto en v1. |
| `PairingStore` | Guarda en Keychain la identidad del Mac y los clientes autorizados. |
| UI | `MenuBarExtra`: estado, cliente conectado, botón de desconexión y permisos. |

Permisos de macOS que necesita: **Grabación de pantalla** y **Accesibilidad**. La app va sin sandbox y se distribuye solo para ti, firmada localmente o con Developer ID.

### Cliente web (PWA)

| Módulo | Responsabilidad |
|---|---|
| `signaling.ts` | WebSocket al Worker y negociación como peer "viewer". |
| `peer.ts` | `RTCPeerConnection`, `<video>`, DataChannels y estadísticas (RTT, fps, jitter). |
| `layout.ts` | Detecta la postura y los segmentos, elige el modo (ver [diseno.md](diseno.md#modos)) y pide al Host el tamaño de la pantalla virtual. |
| `trackpad.ts` | Pointer Events → deltas relativos, clicks, scroll, pinch y gestos. |
| `keyboard.ts` | Compositor de texto, modo "live", barra de modificadores y atajos. |
| `clipboard.ts` | Sincronización del portapapeles (Clipboard API, con gesto del usuario). |

Stack: **Svelte 5 + Vite + TypeScript** para la UI (ver [opciones.md §5](opciones.md#5-pwa-framework-y-ui)). El hot path de input (`trackpad.ts`, `keyboard.ts`) va en TS puro fuera del framework. La PWA se instala con un manifest `display: standalone` y un Service Worker que solo cachea el shell; no hay modo offline porque sin conexión no hay nada que mostrar.

### Cloud (Cloudflare, plan gratuito)

| Pieza | Uso |
|---|---|
| **Workers + Static Assets** | Sirve la PWA y el endpoint `/signal`. |
| **Durable Object `Room`** | Una instancia por Mac. Mantiene los WebSockets del Host y del viewer y reenvía mensajes de señalización. Usa WebSocket Hibernation para no consumir duración mientras está ocioso. |
| **Access (Zero Trust)** | *Opcional*, solo como capa extra en tu instancia personal. La autenticación real es el pairing por QR (ver [opciones.md §3](opciones.md#3-señalización-cuentas-y-autenticación)). |
| **Realtime TURN** | Las credenciales TURN efímeras las genera el Worker. Solo se usa como respaldo. |

> ⚠️ Antes de la Fase 2 hay que verificar los límites vigentes del plan gratuito: requests/día de Workers, Durable Objects en el plan free, cuota de Realtime TURN y usuarios de Access. Para un único usuario, el consumo de señalización es despreciable. El único costo potencial es TURN si se usa mucho fuera de casa.

## Flujo de conexión

0. **Una sola vez:** el Host genera `macId` (aleatorio, 128 bits) y `roomSecret`. El teléfono escanea el QR del Host y guarda en IndexedDB `{macId, roomSecret, nombre}`, y luego hace el pairing de su clave de dispositivo (ver [seguridad.md](seguridad.md)).
1. El Mac Host arranca y abre un WSS a `/signal?role=host&mac=<macId>` con un token derivado de `roomSecret`. El DO `Room(macId)` lo registra como online.
2. En el Duo, abres la PWA, que lista los Macs emparejados con su estado online, y eliges uno.
3. La PWA abre un WSS `role=viewer`. El DO avisa al Host.
4. Negociación WebRTC: **el Host crea la oferta** (es quien envía el video) y la PWA responde. Las ICE candidates se reenvían por el DO. ICE prueba primero host/LAN, luego srflx y por último TURN.
5. **Handshake de pairing** sobre el DataChannel `control` (ver [seguridad.md](seguridad.md)). Hasta que se completa, el Host no envía frames ni acepta input.
6. La PWA envía `hello` con su viewport, DPR y postura. El Host configura la pantalla virtual (o el espejo) y empieza a transmitir.
7. Si cambia la postura o el tamaño, la PWA envía `display.request` y el Host redimensiona la pantalla virtual. El track se adapta sin renegociar.

## Decisiones técnicas

### D1. WebRTC como transporte (no WebSocket + WebCodecs)
- **Razón:** Safari trae WebRTC estable con decode H.264 por hardware y jitter buffer. Además, WebRTC incluye control de congestión, NAT traversal (ICE) y cifrado (DTLS-SRTP). Con WebSocket todo pasaría por la red de Cloudflare sobre TCP, lo que suma latencia y head-of-line blocking. Además, una PWA servida por HTTPS no puede abrir `ws://` hacia la LAN (mixed content), así que sin WebRTC tampoco habría ruta directa.
- **Costo:** libwebrtc en el Mac es una dependencia grande (se usa un xcframework precompilado vía SPM) y deja menos control fino sobre el encoder.
- **Revisar si:** la latencia de WebRTC en Safari no baja de ~80 ms en LAN. La alternativa sería WebTransport + WebCodecs, pero primero hay que verificar si Safari 27.1 soporta WebTransport.

### D2. H.264 como codec
- Es el codec con soporte más seguro en Safari WebRTC y libwebrtc lo codifica con VideoToolbox. HEVC daría mejor calidad por bit, pero su soporte en WebRTC de Safari es menos predecible. Se evalúa en la Fase 2 con estadísticas reales.
- Para texto y UI nítidos conviene priorizar la resolución sobre los fps cuando la pantalla está quieta (`degradationPreference = maintainResolution`).

### D3. El Host crea la oferta
- Simplifica la negociación: el Host decide los codecs y la PWA solo responde. Además, permite que el Host rechace viewers no emparejados antes de gastar recursos.

### D4. Pantalla virtual con el tamaño del Duo
- `CGVirtualDisplay` es una API privada, la misma que usan DeskPad y BetterDisplay. Permite que macOS renderice nativamente al aspect y la densidad del segmento visible, sin letterbox ni escalado.
- **Riesgo:** al ser privada, puede romperse con una actualización de macOS. **Mitigación:** el modo espejo de la pantalla real siempre funciona como fallback.

### D5. Texto como Unicode, no como keycodes
- Es la clave para escribir cómodo. Ver [diseno.md § Teclado](diseno.md#teclado). `CGEventKeyboardSetUnicodeString` inyecta el texto final sin depender del layout del teclado del Mac, así que ñ, tildes y emoji funcionan igual.

### D6. Cloudflare solo para coordinación
- Mantiene el uso dentro del plan gratuito y la latencia fuera del camino crítico. El Worker es "tonto": no decide quién controla un Mac, lo decide el Mac.

### D7. Sin cuentas: pairing por QR
- No hay usuarios, contraseñas ni emails que guardar, así que compartir el proyecto cuesta $0 por usuario. Detalle en [opciones.md §3](opciones.md#3-señalización-cuentas-y-autenticación).

El detalle de todas las alternativas evaluadas está en [opciones.md](opciones.md).

## Estructura del repo (para la Fase 2)

```
macbook_duo/
├─ README.md
├─ docs/
├─ host-mac/            # Paquete SwiftPM: DuoCore, DuoHost (.app de barra de menú) y DuoLatency
├─ web/                 # PWA (Vite + TS)
├─ cloud/               # Worker + Durable Object (wrangler)
└─ shared/protocol/     # protocolo.md → tipos TS + Swift (fuente única: JSON Schema)
```

Los mensajes se definen en **JSON Schema** dentro de `shared/protocol/`, y de ahí se generan los tipos TS (`json-schema-to-typescript`) y Swift (quicktype). Así el Host y la PWA no divergen.

## Riesgos

| Riesgo | Impacto | Mitigación |
|---|---|---|
| Latencia WebRTC en Safari mayor de lo esperado | Alto | Medirla primero en la Fase 2. Ajustar el playout delay, desactivar B-frames y bajar el keyframe interval. Alternativa: D1. |
| Safari standalone suspende la PWA en segundo plano | Medio | Reconexión rápida al volver (ICE restart) y estado de sesión en el DO. |
| Safari intercepta atajos ⌘ de un teclado físico | Medio | Barra de atajos en pantalla y remapeo configurable (p. ej. Ctrl→⌘). |
| Las feature flags de Posture/Segments cambian o desaparecen | Bajo | Detección por features y fallback manual del modo. |
| API privada `CGVirtualDisplay` se rompe | Medio | Fallback al modo espejo. |
| Cuota gratuita de TURN | Bajo | TURN solo como último recurso y bitrate más bajo cuando se usa relay. |
