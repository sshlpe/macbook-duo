# Diseño

## Principios

1. **Se siente como usar un Mac, no como manejar un control remoto.** Los gestos, el teclado y la inercia del scroll deben comportarse como en un MacBook. Si una interacción requiere pensar "¿cómo se hacía esto en la app?", el diseño falló.
2. **Lo familiar gana.** Chrome Remote Desktop falla porque su teclado no es ni el de un Mac ni el del iPhone. Aquí cada control es **o el del iPhone o el del Mac**, nunca un híbrido inventado.
3. **La pantalla es del Mac.** Los controles propios aparecen cuando se necesitan y desaparecen cuando no. No hay barras fijas en el modo tablet.
4. **Los bordes son de iOS.** Ningún gesto propio empieza a menos de ~24 px de un borde, ni hay controles críticos pegados al indicador de inicio.
5. **El hardware manda el layout.** Plegado, semi-plegado y abierto son productos distintos y no se escalan unos a otros (ver [Modos](#modos)).
6. **Lenguaje visual de Apple:** tipografía del sistema (`-apple-system`, SF Pro), materiales translúcidos (`backdrop-filter`), modo claro u oscuro según el sistema y animaciones con física de muelle. Los controles flotantes deberían parecer de macOS o iOS, no de una web.

## Specs del Duo (referencia de diseño)

| | Interior | Exterior |
|---|---|---|
| Pantalla | 7.6", 1878×2670 px, 430 ppi | 5.4", 1398×2034 px, 460 ppi |
| Viewport PWA standalone (medido) | 669 × 951 / 951 × 669 CSS px | 461 × 678 |
| Viewport Safari vertical (pestaña) | 669 × 867–902 CSS px | 382 × 580–618 |
| Viewport Safari horizontal | 951 × 585–620 | 594 × 368–406 |
| Bisagra | En horizontal es **vertical** (segmentos lado a lado). En vertical es **horizontal** (segmentos apilados). | Sin bisagra |

**Nunca se hardcodea:** en runtime se miden `innerWidth`/`innerHeight`, `devicePixelRatio` (medido: **3**, escalado lógico: el panel interior real es 1878×2670, menos que 669×951 ×3), `window.viewport.segments` y `navigator.devicePosture`.

**APIs de plegado** (Safari 27.1, detrás de flags: Ajustes → Apps → Safari → Avanzado → Feature Flags):
- `navigator.devicePosture.type` vale `folded` o `continuous`, con un evento `change`. Ojo: cerrado y totalmente abierto dan ambos `continuous`; se distinguen por el ancho.
- `window.viewport.segments` devuelve un `DOMRect` por segmento.
- CSS: `@media (device-posture: folded)`, `(vertical-viewport-segments: 2)` y `env(viewport-segment-*)`.
- ✅ **Verificado en el Duo (2026-12-18):** funcionan en la PWA instalada (standalone) y emiten eventos al cambiar de postura. Capturas en `spikes/postura/resultados/`.

**Detección de modo (regla validada):**

| Señal | Modo |
|---|---|
| `folded` + `(vertical-viewport-segments: 2)` | Laptop |
| `folded` + `(horizontal-viewport-segments: 2)` | Libro |
| `continuous` + ancho ≥ 600 | Tablet |
| `continuous` + ancho < 600 | Compacto (exterior, 461 px) |

**Hallazgos que cambian la implementación:**
- **La geometría de los segmentos es confiable solo en el eje del pliegue.** El pliegue está al centro en las dos posturas: x=475.5 en libro e y=475.5 en laptop, coincidiendo con la bisagra física, que confirmamos en el teléfono. El otro extremo de cada segmento se sale del viewport: en libro miden 1076 de alto sobre 669, y en laptop el segundo termina en 1323 sobre 951. Además, durante la animación de cambio de postura llegan lecturas intermedias erróneas (una muestra dio el pliegue en y≈700). Regla: tomar la posición del pliegue del inicio del segundo segmento, recortar los rectángulos al viewport y leerlos ~300 ms después del último evento de cambio. Si el valor no cuadra, usar el centro del viewport.
- **`screen` siempre reporta 461×678**, las medidas de la pantalla exterior, incluso en la interior. No sirve para nada; se usa el viewport.
- **El modo compacto mide 461×678 en standalone**, no 382 como en una pestaña de Safari: hay un 20% más de ancho del que asumían los mockups.

## Modos

| Postura | Modo | Layout |
|---|---|---|
| Cerrado (exterior) | **Compacto** | El video ocupa la pantalla con **zoom que sigue al cursor** (como el "Zoom" de accesibilidad), porque un escritorio a 382 px de ancho es ilegible. Por defecto se usa la pantalla táctil (P2), con el pellizco como zoom local. El teclado y la paleta de comandos son hojas inferiores. |
| Semi-plegado, vertical | **Laptop** ⭐ | **Arriba:** la pantalla del Mac, con una pantalla virtual del tamaño exacto del segmento. **Abajo:** el teclado Mac completo y el trackpad, en la proporción de un MacBook. Es literalmente un MacBook en miniatura. |
| Semi-plegado, horizontal | **Libro** | Izquierda: pantalla. Derecha: trackpad grande con una barra de comandos. Para apoyar sobre la mesa y hacer clicks y scroll. |
| Abierto plano | **Tablet** | Video a pantalla completa. El trackpad es transparente y va encima del video. Una "píldora" flotante y arrastrable abre el teclado, la paleta y los ajustes. |
| Sin APIs de plegado | Fallback | Se elige por ancho y el modo laptop se activa con un toggle manual. |

Cada modo pide al Host una **pantalla virtual** con el tamaño del área de video en px físicos y una escala de UI (1×, 1.25× o 1.5×), para que macOS dibuje la interfaz para esa área y no haya bandas negras.

## Teclado

El problema de Chrome Remote Desktop es que su teclado no es ni el del iPhone ni el de un Mac. Hay cuatro formas de resolverlo:

| Opción | Pros | Contras |
|---|---|---|
| **K1. Teclado de iOS + fila de modificadores Mac** encima | Es el teclado que ya sabes usar: autocorrector, dictado, swipe, tildes, emoji. Cero curva de aprendizaje. | iOS no tiene ⌘, ⌥, ⌃ ni F-keys, así que esas teclas viven en la fila extra. Ocupa casi la mitad de la pantalla. |
| **K2. Teclado Mac completo dibujado en la web** (layout real del MacBook, con fn/🌐 y fila de funciones) | Todas las combinaciones son posibles y el layout es idéntico al del Mac. ⌘⇧5 se hace como en el Mac. | No hay autocorrector ni dictado. Sin haptics en la web de iOS, teclear en vidrio sin feedback es peor que el teclado de iOS. Hay que dibujar bien los popups de teclas, la repetición, etc. |
| **K3. Paleta de comandos** (buscable, con favoritos) | Ejecuta cualquier atajo sin memorizarlo ("captura de pantalla" → ⌘⇧5). Muy rápida para los atajos frecuentes. | No sirve para escribir. Es un complemento. |
| **K4. Compositor de texto** | Escribes con calma en una caja nativa y envías el texto completo. Es perfecto para mensajes, emails y prompts. | No sirve para la terminal ni para editar caracter a caracter. Es otro complemento. |

**Decisión (2026-12-18): K1 y K2 están disponibles en todos los modos.** Un botón en la barra del teclado alterna entre los dos, y la app recuerda la última elección de cada modo. K2 es un solo componente que se adapta al ancho disponible. La razón: el teclado del iPhone rinde mejor para escribir prosa (precisión, autocorrector, dictado) y el teclado Mac rinde mejor para usar el Mac (atajos, terminal, código). Quien escribe decide según la tarea, no el modo.

| Modo | Teclado por defecto | Alternativa | Además |
|---|---|---|---|
| Laptop | **K2 (teclado Mac)** en la mitad inferior, junto al trackpad. Con 669 px, las teclas tienen el ancho de las del iPhone. | K1 | Un botón 🎤/✍️ abre K4 para dictado o textos largos. |
| Tablet | **K1** (iOS + fila Mac) | K2 en la franja inferior, con ~951 px: las teclas quedan más anchas que en un MacBook a escala. | K3 desde la píldora flotante. |
| Libro | **K1** | K2 en el segmento derecho (~475 px), junto al trackpad. | K3 desde la píldora. |
| Compacto | **K1** | K2 a 461 px: las teclas quedan de ~29 pt, más chicas que las del iPhone (~35 pt). Usable para atajos, justo para texto largo. | K3 a pantalla completa. |

**Al cambiar de teclado**, el modo de texto acompaña: K1 pasa a Composición y K2 a Directo, salvo que se haya fijado a mano. Con K2 abierto, el teclado de iOS no aparece: el foco no queda en un `<input>` y las teclas se capturan con `pointer` events.

### Detalles del teclado

- **Modificadores con tres estados** (como en Blink Shell o el teclado de accesibilidad de macOS):
  - **Un toque:** sticky. Se aplica a la siguiente tecla y se suelta solo. Así, ⌘⇧5 se hace tocando ⌘ ⇧ 5.
  - **Doble toque:** bloqueado hasta volver a tocarlo.
  - **Mantener presionado:** se mantiene físicamente. Esto permite ⌘⇥ ⇥ ⇥ para el selector de apps, o ⌘ + click.
- **Texto en dos modos, conmutables con un toque:**
  - **Composición** (por defecto con K1): autocorrector activo. El texto se envía como Unicode al confirmar cada palabra o frase. No hay basura porque iOS ya terminó de componer.
  - **Directo** (por defecto con K2 y en la terminal): tecla a tecla, sin autocorrector.
- **Todo texto viaja como Unicode**, no como keycodes, así que ñ, tildes y emoji funcionan con cualquier layout del Mac. Las combinaciones con modificadores sí viajan como keycode físico, para que ⌘Z sea siempre ⌘Z.
- **Atajos favoritos** en la fila Mac, editables: ⌘⇧5, ⌘C, ⌘V, ⌘Z, ⌘⇥, ⌘Espacio, Esc.

## Puntero

| Opción | Cómo funciona | Pros | Contras |
|---|---|---|---|
| **P1. Trackpad** (relativo) | El dedo mueve el cursor como en un MacBook: aceleración, tap = click y gestos multi-dedo. | Precisión de píxel y familiaridad total con el Mac. Funciona con el dedo fuera del video (modo laptop). | Llegar de una esquina a otra requiere varios arrastres en un trackpad pequeño. Se compensa con la aceleración. |
| **P2. Pantalla táctil** (absoluto + gestos) ⭐ | La pantalla misma es la superficie de input: el dedo hace click donde toca, desliza para hacer scroll y acepta gestos de trackpad con varios dedos. Ver la [especificación](#pantalla-táctil-p2). | Es la forma más directa y no necesita área de trackpad, así que funciona con el teclado abierto. Une las costumbres de iOS (tocar, deslizar) y de Mac (gestos con varios dedos). | Los controles de macOS miden 16–20 pt y el dedo tapa el objetivo. Se compensa con la lupa (mantener presionado) y el clic inteligente. |
| **P3. Mixto automático** | En el área de video es P2; en el área de trackpad, P1. | No hay que cambiar de modo. | Solo aplica a los modos con área dedicada (laptop y libro). |

**Recomendación por modo:**

| Modo | Puntero por defecto |
|---|---|
| Laptop y libro | P3: la pantalla funciona como P2 y el área inferior como trackpad |
| Tablet **con teclado abierto** | **P2**: no hay espacio para un trackpad, así que la pantalla lo es todo |
| Tablet sin teclado | P1 (trackpad sobre el video), con un toggle a P2 |
| Compacto | P2, con el pellizco reservado para el zoom local (ver abajo) |

En todos los modos el cambio está a un toque y se recuerda por modo.

### Pantalla táctil (P2)

Objetivo: que con el teclado abierto y sin trackpad se pueda hacer **todo** tocando la pantalla del Mac: clic, doble clic, clic secundario, arrastrar, scroll en los dos ejes y los gestos de trackpad.

**Un dedo** (lo que harías en un iPhone):

| Gesto | Acción en el Mac | Detalle |
|---|---|---|
| Tap | Clic en el punto tocado | El clic sale **de inmediato**. El doble clic no espera a confirmar el primero: el segundo tap envía `clicks: 2`, que es exactamente como macOS cuenta los dobles clics. Así no hay retraso de 300 ms. |
| Doble tap / triple tap | Doble / triple clic | Seleccionar una palabra o una línea, abrir archivos. Ventana de 300 ms y radio de 20 pt. |
| Deslizar | **Scroll vertical y horizontal** | Con fases e inercia real. Bloqueo de eje: si el ángulo inicial está a menos de ~20° de un eje, se fija ese eje (vertical u horizontal puro); si no, scroll libre en 2D. |
| Mantener (~350 ms) | **Lupa** + hover | El cursor se mueve con el dedo sin presionar (los menús y tooltips reaccionan al hover). Al soltar se hace clic. Para cancelar, se suelta en el borde de la pantalla. |
| Doble tap y mantener, luego mover | **Arrastrar** | Mover ventanas, seleccionar texto, drag & drop. Es el mismo gesto que el arrastre del trackpad. |

**Dos o más dedos** (los gestos del trackpad del Mac):

| Gesto | Acción en el Mac |
|---|---|
| Tap con 2 dedos | Clic secundario en el punto medio entre los dedos |
| Deslizar con 2 dedos | Scroll, igual que con 1 dedo. Es la costumbre de Mac, así que también funciona. El deslizamiento horizontal activa atrás/adelante en Safari y Finder. |
| Pellizcar con 2 dedos | Zoom en el Mac (magnify). En el modo compacto, en cambio, es zoom **local** de la vista, porque ahí la pantalla del Mac no cabe a tamaño real. |
| Tap con 3 dedos | Buscar / detectores de datos |
| Deslizar con 3 dedos ↑ / ↓ / ← → | Mission Control / Exposé / cambiar de escritorio |
| Pellizcar o separar 4 dedos | Apps / mostrar escritorio |

**Reglas para desambiguar:**
- Hasta que el dedo se mueva más de ~10 pt o pasen ~350 ms, el gesto no se decide. Moverse primero = scroll; quedarse quieto = lupa; levantar antes = tap.
- La cantidad de dedos se fija con los que tocan en los primeros ~80 ms. Así, un segundo dedo que llega tarde no convierte un scroll en un pellizco.
- Ningún gesto empieza a menos de ~24 pt de los bordes, porque ahí iOS tiene sus propios gestos (inicio, centro de control).

**Precisión sin trackpad:**
- **Anillo de toque:** al tocar, aparece un anillo en el punto exacto del clic. Así se aprende rápido dónde cae el dedo.
- **Clic inteligente** (Fase 4): si el tap cae a menos de ~6 pt de un control clicable, el Host lo corrige hacia ese control. Lo detecta con las APIs de accesibilidad de macOS (hit-test de `AXUIElement`). Es lo que más reduce los errores con controles chicos, y se puede desactivar.
- **Pantalla virtual a la medida:** como macOS dibuja para el tamaño del teléfono, los controles se ven más grandes que en un espejo escalado. Con la escala de UI en 1.25× o 1.5× crecen aún más.

**El cursor se dibuja en el teléfono** con predicción, en vez de esperar a verlo en el video. Así el puntero responde a 120 Hz aunque el video vaya a 60 fps con latencia. El Host reporta la forma y la posición reales del cursor y la PWA las reconcilia.

## Feedback sin haptics

Como iOS no expone vibración en la web, el feedback se compensa así:
- Un pulso visual en el punto del click, sutil, de 150 ms.
- Las teclas del teclado Mac se iluminan al presionarse, con un popup como en iOS.
- Sonido corto opcional de "tic", desactivado por defecto.
- Un indicador de modificadores activos siempre visible, sobre todo cuando un modificador está bloqueado, porque olvidar ⌘ bloqueado es el error clásico.

## Mockups

[Canvas con los 4 modos](https://claude.ai/artifact/5J5TZRd786EUedc1sMnN8h), a tamaño de viewport. El modo tablet muestra la pantalla táctil con el teclado abierto.
