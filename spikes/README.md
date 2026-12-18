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
