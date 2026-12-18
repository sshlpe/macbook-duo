# Spikes de la Fase 2

Son pruebas desechables para validar supuestos del diseño antes del MVP. No son código de producto.

## 1. `postura/`: APIs de plegado en la PWA

Es una página estática que muestra en vivo:
- si está instalada (standalone) y en contexto seguro;
- `navigator.devicePosture` y `window.viewport.segments`, con los segmentos dibujados sobre la pantalla;
- las media queries de plegado;
- el viewport, el DPR, los px físicos, la orientación y la safe area;
- un log de eventos;
- un campo para el **teclado físico** (spike 4): registra qué `keydown` con ⌘/⌥/⌃ llegan realmente.

**Requiere HTTPS**, porque las APIs de plegado probablemente exigen contexto seguro. Por eso se despliega en Workers:

```sh
cd spikes/postura
npx wrangler login     # una vez
npx wrangler deploy    # → https://duo-diag.seba98-lepe.workers.dev
```

**Protocolo de prueba en el Duo:**
1. Activa los flags en Ajustes → Apps → Safari → Avanzado → Feature Flags: *Device Posture API* y *Viewport Segments API*.
2. Abre la URL en una pestaña de Safari y pulsa **Guardar muestra**.
3. Compartir → **Agregar a pantalla de inicio**, y ábrela desde el ícono.
4. En cada postura, pulsa **Guardar muestra**:
   - cerrado, vertical;
   - abierto plano, vertical;
   - abierto plano, horizontal;
   - semi-plegado tipo laptop (vertical);
   - semi-plegado tipo libro (horizontal).
5. Con un teclado Bluetooth, toca el campo de teclado y prueba ⌘C, ⌘V, ⌘⇥, ⌘Espacio, ⌘⇧5, ⌘Q, ⌘W, ⌘H, ⌃↑ y F11.
6. Pulsa **Compartir** para enviar el JSON y guárdalo como `postura/resultados.json`.

### Resultados (2026-12-18, iPhone Duo, Safari 27.1, PWA instalada)

Capturas en `postura/resultados/` (exterior, abierto horizontal, abierto vertical, laptop, libro).

| Postura | `devicePosture` | Segmentos | Viewport CSS | Safe area (t r b l) |
|---|---|---|---|---|
| Cerrado (exterior) | continuous | 1 | 461 × 678 | — |
| Abierto horizontal | continuous | 1 | 951 × 669 | 0 · 84 · 34 · 0 |
| Abierto vertical | continuous | 1 | 669 × 951 | 82 · 0 · 34 · 0 |
| Laptop | folded | 2 apilados (vertical-viewport-segments) | 669 × 951 | 82 · 0 · 34 · 0 |
| Libro | folded | 2 lado a lado (horizontal-viewport-segments) | 951 × 669 | 82 · 0 · 34 · 0 |

- ✅ Las APIs funcionan en standalone, con eventos de cambio. El modo laptop puede activarse solo.
- DPR = 3 en las dos pantallas.
- ✅ El pliegue está al centro (475.5) en libro y en laptop, igual que la bisagra física. ⚠️ El extremo lejano de cada segmento se sale del viewport, y durante la transición de postura llegan lecturas erróneas (`4b-laptop-en-transicion.png`: pliegue en y≈700). Hay que recortar al viewport y esperar a que se estabilice (ver `docs/diseno.md`).
- ⚠️ `screen` reporta siempre 461×678, las medidas de la pantalla exterior.
- ⏸ Teclado físico (spike 4): pendiente, hace falta un teclado Bluetooth. No bloquea el MVP, porque el input principal son los teclados en pantalla.

**Preguntas que respondía:**
- ¿Funcionan las APIs en standalone o solo en una pestaña?
- ¿Cuál es el DPR real?
- ¿Cuánto mide cada segmento y cuánto la bisagra?
- ¿Qué atajos del teclado físico intercepta iOS?

## 2. `atajos/`: atajos de sistema publicados con CGEvent

```sh
cd spikes/atajos
make
./atajos check                     # permiso de Accesibilidad para la app de terminal
./atajos send cmd+shift+5          # 3 s de cuenta atrás y luego envía el atajo
./atajos send cmd+tab --hold 1500 --repeat 2
./atajos suite                     # batería interactiva → resultados-hid.md
./atajos suite --tap session       # misma batería en el tap de sesión, para comparar
```

La batería (`suite`) prueba ⌘⇧5, ⌘⇧4, ⌘⇧3, ⌘Espacio, ⌘⇥ (manteniendo ⌘), ⌃↑, ⌃↓, ⌃→, F11 y ⌥⌘Esc. Si corresponde, deshace cada acción sola y te pregunta si funcionó. `--include-lock` agrega ⌃⌘Q (bloquear pantalla).

### Resultados preliminares (2026-12-18, macOS 26.6.2, tap HID)

| Atajo | Resultado | Cómo se verificó |
|---|---|---|
| ⌘⇧5 | ✅ Funciona | Al enviarlo se lanzó el proceso `screencaptureui`, la barra de captura, que no estaba corriendo antes |

El resto de la batería lo corrió Sebastián mirando la pantalla y reportó que funcionó; la corrida se interrumpió antes de guardar `resultados-hid.md`, así que no hay detalle por atajo.

## 3. `latencia/`: latencia WebRTC Mac → Duo

Desplegado en https://duo-lat.seba98-lepe.workers.dev (señalización: un Durable Object por sala, plan gratis).

Es una prueba desechable: el emisor es Chrome en el Mac (`getDisplayMedia` → WebRTC), no el Host en Swift. libwebrtc y el encoder por hardware (VideoToolbox) son los mismos que usará el Host, así que la cifra es representativa; si algo, el Host será un poco más rápido.

**Cómo se mide (sin sincronizar relojes):** el Duo envía un ping por el DataChannel y el Mac cambia toda la página de negro a blanco o al revés. El Duo revisa el centro de cada frame decodificado (`requestVideoFrameCallback`) y anota cuándo aparece el color esperado. Es exactamente lo que se siente al usarlo: toque → Mac → video → pantalla. El pong del DataChannel da la ida y vuelta de red, para separar cuánto pesa el video.

**Pasos:**
1. En el Mac, abre `https://duo-lat.seba98-lepe.workers.dev/mac` en **Chrome**, pulsa «Compartir esta pestaña» y elige esta pestaña. Déjala visible.
2. En el Duo, abre `https://duo-lat.seba98-lepe.workers.dev` en Safari, escribe el código de 6 letras y pulsa Conectar.
3. Pulsa «Medir 100» (~40 s) y luego «Copiar reporte».
4. Opcional: repite con `/mac?codec=vp8`, `/mac?codec=av1` o `/mac?mbps=4` para comparar.

**Lectura:** bajo 80 ms se siente local; 80–120 ms es bueno (similar a un buen escritorio remoto); sobre 150 ms se nota al arrastrar y escribir.

### Resultados

| Corrida | Contenido | Resolución recibida | Bitrate | p50 | p95 | Red (RTT) | Jitter buffer | Decode |
|---|---|---|---|---|---|---|---|---|
| 1 (2026-12-18) | Página casi estática, `hint=motion` | **394×190** | 0.09 Mbps | 76 ms | 96 ms | 10 ms (host→host, UDP) | 15 ms | 1.9 ms |
| 2 | Texto desplazándose en toda la pantalla, `detail`, `maintain-resolution` | 2634×1270 a **10 fps** | 2.5 Mbps | **302 ms** | 461 ms | 10 ms | **259 ms** | 6.4 ms |
| 3 | Scroll, nivel 5.2 forzado | 2634×1270 a 15 fps | 2.5 Mbps | 280 ms | 385 ms | 9 ms | 202 ms | 6.3 ms |
| 4 | Escritura (`load=type`), nivel 5.2 | 2634×1270 a 58 fps | 2.5 Mbps | 262 ms | **1056 ms** | 25 ms | **460 ms** | 5.3 ms |
| 5 | Scroll, + `x-google-max-bitrate` | 2634×1270 a 15 fps | 3.4 Mbps | 209 ms | 270 ms | 9 ms | 98 ms | 6.4 ms |
| 6 | Escritura, + `x-google-max-bitrate` | 2634×1270 a 59 fps | **0.25 Mbps** | 374 ms (luego estable en ~140) | 501 ms | 26 ms | 137 ms | 5.4 ms |
| 7 | Escritura, página del Duo sin caché (con estadísticas del emisor) | 2634×1270 a 53 fps | 0.33 Mbps | 475 ms (luego estable en ~190) | 743 ms | 24 ms | **400 ms** | 5.4 ms |

La corrida 1 es optimista: sin contenido, el encoder bajó la resolución a 394×190 y casi no envió datos. El emisor ahora dibuja texto denso que se desplaza (como una terminal), pide `contentHint=detail` y `maintain-resolution`. La corrida 2 mide el caso real.

**Diagnóstico de la corrida 2:** el cuello de botella es el **nivel H.264**. Safari anuncia `profile-level-id=42e01f` (nivel 3.1), que limita el encoder a 108 000 macrobloques/s. A 2634×1270 (13 200 MB por frame) eso da ~8 fps, lo mismo que se midió. Con frames enormes cada 100 ms, el jitter buffer de Safari creció a 259 ms. La red (10 ms) y la decodificación (6 ms) no son el problema.

**Corrección:** el emisor reescribe el nivel en la respuesta SDP a 5.2 (`…34`). El Host nativo hará lo mismo, porque controla su SDP. Nuevos parámetros: `level` (por defecto `34`; `off` para no tocarlo), `min` (piso de bitrate en Mbps con `x-google-min/start-bitrate`) y `load=scroll|type|off`.

**Diagnóstico de las corridas 3 y 4:** el nivel H.264 ayudó poco (de 10 a 15 fps). El síntoma común a las tres corridas con carga es un **bitrate clavado en ~2.5 Mbps**, aunque pedimos 10. Ese es el máximo que libwebrtc usa por defecto sobre 960×540 cuando el SDP no trae `x-google-max-bitrate`. En la corrida 4, la latencia sube 40 ms por muestra hasta 1.1 s y luego se reinicia, que es el patrón de una cola que se llena: el encoder produce más de lo que el tope deja enviar. Corrección: el emisor ahora agrega `x-google-max-bitrate` a la respuesta y reporta las estadísticas del encoder (implementación, `qualityLimitationReason`, bitrate objetivo, retardo de envío), para dejar de inferir.

**Diagnóstico de las corridas 5 y 6:** el ancho de banda no es la causa. En la corrida 6 pasan solo 0.25 Mbps y aun así la latencia sube hasta 540 ms, para luego caer a ~140 y quedarse ahí. Con el scroll, el encoder no pasa de 15 fps aunque ahora tiene margen de bitrate. Algo en el pipeline procesa frames de 2634×1270 más lento que en tiempo real: o el encoder de Chrome (posiblemente por software) o el pipeline de recepción de Safari. Las estadísticas del emisor no entraron en el reporte porque Safari sirvió la página vieja desde caché; ahora se sirve con `Cache-Control: no-store`. Nuevo parámetro `scale` (`scaleResolutionDownBy`) para aislar si el límite es el tamaño de frame.

**Corrida 7: estadísticas del emisor y conclusión**

| Emisor (Chrome) | Valor |
|---|---|
| Encoder | **OpenH264 (software)**, `powerEfficientEncoder: false` |
| Limitado por | `none` (74 s), `bandwidth` (6 s), `cpu` (0 s) |
| Bitrate objetivo / disponible | 9.6 / 10 Mbps |
| Encode por frame | 14.8 ms |
| Retardo de envío | 5.8 ms |

- **El emisor no acumula cola:** 15 ms de encode más 6 ms de envío. La cola está en el **jitter buffer de Safari (400 ms)**, y la decodificación (5 ms) no es el problema.
- La rampa (+40 ms por muestra hasta un reinicio) apunta a que Safari ajusta su buffer a una llegada irregular de frames. El encoder por software de Chrome entrega 53 fps con tiempos de encode variables, y frames "huge" cuando cambia mucho la imagen.
- **Chrome no usa el encoder por hardware (VideoToolbox) en este caso**, así que el emisor del navegador no representa al Host. Con contenido liviano (corrida 1), la cadena completa da 76 ms: red, WebRTC y el decodificador de Safari están bien.
- **Siguiente paso:** medir con un emisor nativo mínimo (ScreenCaptureKit + VideoToolbox), que es la base del Host del MVP, no código desechable. Plan B si el jitter buffer de Safari sigue creciendo: enviar los frames ya codificados por un DataChannel y decodificarlos con WebCodecs en la PWA. Así no hay jitter buffer y el control es total.

## 3b. Emisor nativo (`host-mac/`)

Es la base del Host del MVP: ScreenCaptureKit (NV12, 60 fps, resolución nativa) → libwebrtc M159 (paquete `stasel/WebRTC`, gratis) con el encoder H.264 de VideoToolbox. Usa la misma señalización y el mismo receptor del spike 3, y aplica los mismos ajustes de SDP (nivel 5.2 y `x-google-max-bitrate`). Muestra una ventana de prueba a pantalla completa con la carga (`--load scroll|type|off`) y el cuadro central que alterna con cada ping.

```sh
cd host-mac
make latency ARGS="--load type"  # o --load scroll; Esc para salir
```

Verificado en el Mac (2026-12-18), con el receptor en Chrome del mismo Mac: conecta host→host y el encoder es **VideoToolbox**, a 2940×1912.

### Resultados del emisor nativo

| Corrida | Contenido | Resolución | fps | p50 | p95 | Red (RTT) | Encode | Envío | Jitter buffer | Decode |
|---|---|---|---|---|---|---|---|---|---|---|
| N1 (2026-12-18) | Escritura (`--load type`) | 2940×1912 | 12 (solo frames con cambios) | **101 ms** | **135 ms** | 10 ms | 25 ms (VideoToolbox) | 8 ms | **37 ms** | 8.5 ms |
| N2 | Scroll en toda la pantalla (`--load scroll`) | 2940×1912 | **34–36** (limitado por `cpu`) | **102 ms** | **136 ms** (máx 158) | 34 ms | 35 ms (VideoToolbox) | 0.9 ms | 29 ms | 7.9 ms |

- **Estable:** no hay rampa como con Chrome (262–475 ms y subiendo). Hubo un solo valor atípico (1169 ms), que coincide con el único frame "huge" del reporte.
- El jitter buffer de Safari bajó de 400 a 37 ms: con frames parejos, Safari no acumula. **El plan B (WebCodecs) no hace falta por ahora.**
- Margen de mejora conocido: los 25 ms de encode son altos para VideoToolbox (el encoder de libwebrtc no activa el control de tasa de baja latencia de VT), y la captura y la composición suman ~20–30 ms.

**Conclusión del spike 3 (2026-12-18):** el camino del video queda decidido. Host nativo con ScreenCaptureKit, libwebrtc y H.264 por VideoToolbox, como pista de video WebRTC normal hacia Safari. **~100 ms p50 y ~135 ms p95 en los dos casos, estables**, a resolución nativa. No hace falta WebCodecs.

Pendiente para el MVP:
1. **El scroll a pantalla completa no llega a 60 fps (34–36):** el encode tarda 35 ms por frame a 2940×1912 y libwebrtc lo marca como `cpu`. Hay dos palancas: (a) la pantalla virtual al tamaño del Duo, que encoda bastantes menos píxeles que el Retina completo; (b) un encoder propio sobre VideoToolbox con `EnableLowLatencyRateControl`, que el encoder de libwebrtc no activa.
2. **Picos aislados por frames "huge"** (1 de 100 en N1, de 1.2 s): hay que vigilarlos. Si se repiten, conviene limitar el tamaño de los keyframes o usar intra-refresh.
3. **Datos móviles y TURN:** sin probar. Necesita el relevo de Cloudflare.
