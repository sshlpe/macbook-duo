# Protocolo

Versión: **`v1`**. La fuente de verdad es [`shared/protocol/schema.json`](../shared/protocol/schema.json). `node shared/protocol/gen.mjs` genera `web/src/lib/protocol.gen.ts`, `cloud/src/protocol.gen.ts` y `host-mac/Sources/DuoCore/Protocol.gen.swift`, con las constantes compartidas (versión, info de HKDF, contexto de autenticación, ids de canales). El build de la web falla si los generados están desactualizados. Este documento explica el porqué; el schema manda en los detalles.

## 1. Señalización (WebSocket ⇄ Durable Object `Room`)

Endpoint: `wss://<dominio>/signal?role=host|viewer&mac=<macId>&ts=<unix>&sig=<HMAC(signalKey, macId|role|ts)>`. El host agrega la cabecera `X-Duo-Signal-Key` (ver [seguridad.md](seguridad.md#cloudflare)). No hay cuentas: el conocimiento de `roomSecret`, obtenido por el QR, autoriza a entrar al Room. El control real lo autoriza el pairing (ver [seguridad.md](seguridad.md)).

El DO **no interpreta** SDP ni ICE; solo reenvía mensajes y gestiona la presencia. Formato JSON:

```jsonc
// Presencia (DO → cliente)
{ "t": "presence", "host": true, "viewer": false }

// Servidores ICE (DO → los dos, justo antes de reenviar cada join). Solo si el servidor tiene TURN configurado.
// relay=false: solo STUN; reason = "quota" (tope del mes) | "usage-unavailable" | "error".
{ "t": "turn", "iceServers": [{ "urls": ["turn:…"], "username": "…", "credential": "…" }], "relay": true }

// Host ↔ Viewer, reenviados tal cual por el DO
{ "t": "sdp",  "sdp": { "type": "offer" | "answer", "sdp": "..." } }
{ "t": "ice",  "candidate": { /* RTCIceCandidateInit */ } }
{ "t": "bye",  "reason": "string" }

// Viewer → DO (el DO lo reenvía al host). El viewer lo envía cuando recibe presence con host:true y no
// tiene una sesión en curso: es la única señal para que el Host cree una oferta (una sola por conexión).
{ "t": "join", "viewerId": "uuid" }

// Cliente → Worker (HTTP): credenciales TURN efímeras
// GET /turn → { "iceServers": [ ... ], "ttl": 3600 }
```

Reglas:
- Un solo viewer activo por Room. Un segundo `join` desplaza al anterior, que recibe `bye`. Esto permite pasar de la pestaña de Safari a la PWA sin bloquearse.
- El host mantiene un heartbeat (ping/pong de WebSocket) y reconecta si un ping no vuelve en 10 s. Si se cae, el DO marca `host:false`.
- Con la sesión abierta, el latido es `stats` por `control`, cada segundo aunque no salga video. El teléfono reconecta tras 10 s sin él (7 s si no llega ningún paquete, 4 s al volver de segundo plano) y al reconectar manda `client.log` con lo que anotó del corte.

## 2. Canales WebRTC

| Canal | Tipo | Config | Uso |
|---|---|---|---|
| Video | Media track | H.264, `maintainResolution` | Pantalla, Host → Viewer |
| `control` | DataChannel | Confiable y ordenado | Handshake, configuración de pantalla, estadísticas, portapapeles |
| `input` | DataChannel | Confiable y ordenado | Teclas, texto, clicks y botones |
| `motion` | DataChannel | **No confiable y desordenado** (`maxRetransmits: 0`) | Movimiento del puntero y scroll continuo |

**Por qué hay un canal `motion` separado:** si se pierde un delta de movimiento, el siguiente lo compensa. Retransmitirlo solo añade latencia y bloquea los clicks que vienen detrás. En cambio, un click o una tecla perdidos sí son un bug, por eso van por un canal confiable.

**Regla de consistencia:** antes de un `button` en `input`, el viewer envía `pointer.sync` con la posición acumulada esperada. Así un click nunca cae en una posición desfasada por un delta perdido.

## 3. Mensajes `control`

```jsonc
// Viewer → Host, inmediatamente tras abrir el canal. deviceId permite al Host decidir si desafía
// directo (dispositivo conocido) o espera pair.register.
{ "t": "hello", "v": 1, "deviceId": "uuid",
  "client": { "viewport": { "w": 669, "h": 902 }, "dpr": 2.8,
              "posture": "folded" | "continuous" | "unknown",
              "segments": [ { "x":0,"y":0,"w":669,"h":440 }, ... ] } }

// Pairing (ver seguridad.md)
{ "t": "pair.register",  "deviceId": "uuid", "name": "iPhone Duo",
  "publicKey": "b64url (SPKI DER)", "code": "123456" }     // Viewer → Host, solo la 1ª vez, justo tras hello
{ "t": "pair.challenge", "nonce": "b64" }                 // Host → Viewer
{ "t": "pair.response",  "deviceId": "uuid", "sig": "b64" } // Viewer → Host
{ "t": "pair.ok", "hostName": "MacBook de …" }
{ "t": "pair.denied", "reason": "version" | "unknown-device" | "bad-code" | "bad-signature" | "fingerprint" | "timeout" }

// Configuración de pantalla
{ "t": "display.request", "mode": "virtual" | "mirror",
  "px": { "w": 1878, "h": 1232 }, "uiScale": 1.25, "fps": 60 }
{ "t": "display.state", "mode": "virtual", "px": { "w": 1878, "h": 1232 },
  "pt": { "w": 751, "h": 493 }, "displayId": 42, "replaces": 1 }
// Multipantalla: el teléfono toma un monitor. virtual + "replace": la virtual reemplaza ese monitor (solo él
// la espeja; los demás siguen extendidos). mirror + "target": ese monitor tal cual. Sin ellos, la principal.
{ "t": "display.list", "displays": [ { "id": 1, "name": "MacBook", "pt": {…}, "main": true, "builtin": true,
  "frame": { "x": 0, "y": 0, "w": 1470, "h": 956 } } ] }   // Host → Viewer, al conectar y al cambiar
{ "t": "display.thumbs.get" }                               // Viewer → Host, al abrir el selector
{ "t": "display.thumbs", "thumbs": [ { "id": 1, "jpeg": "b64", "w": 360, "h": 234 } ] }  // ~20 KB cada una

// Calidad
{ "t": "stream.keyframe" }                                  // Viewer → Host
{ "t": "stats", "rttMs": 12, "fps": 60, "kbps": 8000, "jitterMs": 30, "decodeMs": 6, "dropped": 0 }  // Viewer → Host, cada 1 s (el Host lo registra)
{ "t": "stats", "fps": 60, "encodeMs": 12, "limitedBy": "none", "encoder": "…" }  // Host → Viewer, cada 1 s. Sin imagen lleva "problem": "no-display" | "blocked" | "capture" y el teléfono lo explica

// Capacidades: el Host informa qué acciones o gestos están disponibles (según symbolic hotkeys y soporte N3)
{ "t": "capabilities", "actions": ["missionControl", ...], "gestures": { "continuous": false } }

// Capturas de pantalla nuevas (⌘⇧5, etc.)
{ "t": "screenshot.new", "id": "uuid", "thumb": "b64 jpeg", "bytes": 812345 }
{ "t": "screenshot.get", "id": "uuid" }   // Viewer → Host; el archivo se envía troceado por un DataChannel temporal `file`

// Sonido del Mac (E6): la pista de audio (Opus estéreo) siempre va negociada; el Host solo entrega audio
// del sistema cuando el Viewer lo pide.
{ "t": "audio.set", "on": true }                            // Viewer → Host

// Archivos del teléfono al Mac (E5). El Viewer abre un DataChannel por archivo, label "file:<id>", confiable
// y ordenado. En él: 1) texto {"name","size","mime"}; 2) los bytes en mensajes binarios de 64 KiB; 3) texto "end".
// El Host lo guarda en ~/Downloads (sin sobreescribir: "foto 2.jpg") y responde por control:
{ "t": "file.saved", "id": "uuid", "name": "foto 2.jpg" }   // Host → Viewer
{ "t": "file.error", "id": "uuid", "reason": "..." }        // Host → Viewer

// Portapapeles (solo texto en v1)
{ "t": "clipboard.changed", "text": "..." }                 // Host → Viewer: al conectar y cada vez que cambia (máx. 256 KiB)
{ "t": "clipboard.set", "text": "...", "paste": true }      // Viewer → Host; paste: además pulsa ⌘V

// Cursor (el Host envía la forma y la posición para dibujarlo en el cliente, sin esperar al video)
{ "t": "cursor", "x": 0.42, "y": 0.18, "shape": "arrow" | "ibeam" | "hand" | ... }
```

`cursor` es una optimización de latencia percibida: la PWA dibuja el cursor localmente con predicción (posición acumulada) y lo reconcilia con la posición real que reporta el Host. El cursor **no** se captura en el video (`showsCursor = false` en ScreenCaptureKit).

## 4. Mensajes `input` y `motion`

Coordenadas absolutas normalizadas `[0,1]` relativas a la pantalla transmitida. Los deltas van en **puntos de la pantalla del Mac**, porque el viewer conoce `display.state.pt`.

```jsonc
// motion (no confiable)
{ "t": "move",   "dx": 3.5, "dy": -1.2 }                            // trackpad relativo
{ "t": "moveTo", "x": 0.5, "y": 0.5 }                               // touch directo
{ "t": "scroll", "dx": 0, "dy": -24, "phase": "began"|"changed"|"ended"|"momentum" }

// input (confiable)
{ "t": "pointer.sync", "x": 0.512, "y": 0.334 }
{ "t": "button", "b": "left"|"right"|"middle", "down": true, "clicks": 1 }
{ "t": "key",    "code": "KeyA", "down": true, "mods": ["meta","shift"] }   // code = KeyboardEvent.code
{ "t": "text.insert", "text": "Hola, ¿qué tal? ñandú 🙂", "then": null | "enter" }
{ "t": "shortcut", "keys": ["meta","tab"] }                          // atajo atómico (down+up)
{ "t": "sysKey", "key": "brightnessUp"|"volumeDown"|"play"|"missionControl"|"spotlight"|"dictation"|..., "down": true }
{ "t": "gesture", "kind": "magnify"|"rotate"|"smartMagnify"|"swipe"|"dockSwipe",
  "phase": "began"|"changed"|"ended", "value": 0.1, "fingers": 3, "dir": "left"|"right"|"up"|"down" }
{ "t": "action", "id": "missionControl"|"appExpose"|"showDesktop"|"notificationCenter"|"apps"|... } // el Host resuelve el atajo real (N2)
{ "t": "release.all" }  // al perder el foco o desconectar: suelta teclas y botones pegados
```

Reglas del Host:
- `text.insert` se inyecta en bloques de ≤ 20 caracteres UTF-16 por `CGEvent`, con una pequeña pausa entre bloques. `then: "enter"` añade ⏎ al final.
- Al cerrarse el canal o recibir `release.all`, el Host libera todas las teclas y botones que tenga presionados. Así se evitan ⌘ o el click "pegados".
- Si el `code` es desconocido, se ignora y se registra en el log. Nunca se lanza un error.

## 5. Versionado

- `hello.v` indica la versión mayor. Si el Host no la soporta, responde `pair.denied { reason: "version" }`.
- Los campos nuevos siempre son opcionales y los receptores ignoran los campos que no conocen.
- **Revisión** (`PROTOCOL_REVISION`, en `shared/protocol/gen.mjs`): un entero que sube cada vez que el schema agrega mensajes o campos que el host tiene que entender. No rompe la compatibilidad, pero sirve para saber si el host está atrasado. Hay que subirla a mano al cambiar el schema; si no, el teléfono no se entera de que el host necesita la versión nueva.
- **Host atrasado.** La app del teléfono se actualiza sola con cada deploy del Worker y la del host no, así que pueden quedar desfasadas (por ejemplo, un Mac que lleva días prendido). Para eso:
  1. El teléfono manda su revisión en `hello.rev` y el host contesta con la suya en `pair.ok.host` (`HostInfo`: plataforma, versión de la app, revisión y si se puede actualizar a distancia). Un host sin `pair.ok.host` es anterior a la revisión 2.
  2. Si la revisión del host es menor, el teléfono exige actualizarlo antes de usarlo (*Usar igual* solo aparece si no se puede actualizar a distancia) y, si `canUpdate`, manda `host.update { action: "check" }`.
  3. El host contesta con `host.update.state`: `checking`, `available` (con la versión), `current` (no hay nada publicado más nuevo), `unsupported` o `failed` (con el motivo).
  4. Con *Actualizar*, el teléfono manda `host.update { action: "install" }`. El host no pregunta en su pantalla: el permiso lo da el dispositivo emparejado y autenticado. Manda `downloading` e `installing`, se reinicia con la versión nueva y el teléfono reconecta solo. El aviso desaparece cuando llega un `pair.ok` con la revisión al día.
- **La revisión mínima es por plataforma** (`MIN_REV` en `web/src/components/HostUpdate.svelte`). Subirla obliga a actualizar esos computadores; la revisión 3 (`raw`: teclado de Windows sin traducir) solo se exige en Windows. Por eso, primero se publican las apps del Mac y de Windows, y después se despliega el Worker.
- **Versión nueva compatible.** El teléfono manda `host.update { action: "check" }` en cada conexión. Con la revisión al día y `available`, ofrece *Actualizar / Después* (*Después* calla esa versión un día).
- Releases por plataforma: el Mac publica `mac-v<versión>` (con DMG) y Windows `win-v<versión>` (con `Tinybook.exe` y su firma). Cada actualizador lista los releases y toma el más nuevo de su prefijo.
