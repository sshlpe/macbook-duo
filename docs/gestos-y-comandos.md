# Gestos y comandos

Objetivo: **todos los gestos del trackpad de un Mac y todos los atajos de teclado**, incluidos los de sistema como ⌘⇧5.

## Cómo se inyecta en macOS: tres niveles de fidelidad

Este es el punto técnico más importante del documento, porque define qué se siente "nativo" y qué no.

| Nivel | Mecanismo | Qué permite | Estabilidad |
|---|---|---|---|
| **N1. Eventos públicos** | `CGEvent` de mouse, teclado y scroll **con fases** (`scrollPhase`, `momentumPhase`) | Clicks, drag, scroll con inercia real del sistema, swipe atrás/adelante en Safari y Finder (macOS lo deriva del scroll horizontal con fases), todas las teclas y combinaciones | API pública, estable |
| **N2. Atajo equivalente** | Gesto → combinación de teclas (Mission Control = ⌃↑, etc.) | Todos los gestos de sistema, como **acción discreta**: se dispara al terminar el gesto | Estable, pero la animación no sigue al dedo |
| **N3. Gestos sintéticos privados** | `CGEvent` de tipo gesto (magnify, rotate, dock swipe), con los campos privados que usan herramientas como BetterTouchTool | Gestos **continuos** que siguen al dedo: Mission Control a medias, cambiar de escritorio arrastrando, zoom suave | Privado, puede romperse entre versiones de macOS |

**Recomendación:** v1 = N1 + N2, que cubren el 100% de las funciones. N3 se implementa como experimento opcional en la Fase 4, desactivable, con caída automática a N2 si falla. Así nada depende de una API privada para funcionar, y lo privado solo mejora la sensación.

## Mapa de gestos

El "gesto en el Duo" se hace en el área de trackpad. En modo **pantalla táctil** (P2) se hace sobre el propio video, con algunas diferencias: 1 dedo hace clic donde toca y desliza para el scroll, mantener abre la lupa, y doble tap y mantener arrastra. La tabla completa está en [diseno.md § Pantalla táctil](diseno.md#pantalla-táctil-p2).

| Gesto en Mac | Gesto en el Duo | Implementación | Nivel |
|---|---|---|---|
| Mover el puntero | 1 dedo arrastra | `mouseMoved` con aceleración | N1 |
| Click | Tap 1 dedo | down/up | N1 |
| Click secundario | Tap 2 dedos / long press | right down/up | N1 |
| Arrastrar (o arrastrar con 3 dedos) | Doble tap y mantener, luego mover; o arrastrar con 3 dedos. Con el clic sostenido por un dedo, otro dedo "rema" en pasadas cortas para llegar lejos | `leftMouseDragged` | N1 |
| Scroll | 2 dedos arrastran | `scrollWheel` en píxeles con fases y **momentum propio** | N1 |
| Atrás/adelante entre páginas | 2 dedos horizontal | Scroll horizontal con fases; fallback ⌘[ / ⌘] | N1 / N2 |
| Smart zoom | Doble tap con 2 dedos | Gesto smart-magnify; fallback ⌘+ | N3 / N2 |
| Zoom | Pinch 2 dedos | Magnify continuo; fallback ⌘+ / ⌘− por umbral | N3 / N2 |
| Rotar | Rotar 2 dedos | Rotate | N3 (sin fallback útil) |
| Look up / detectores de datos | Tap 3 dedos | ⌃⌘D | N2 |
| Mission Control | Swipe 3 dedos ↑ | ⌃↑ (o dock swipe continuo) | N2 / N3 |
| App Exposé | Swipe 3 dedos ↓ | ⌃↓ | N2 / N3 |
| Cambiar de escritorio o app a pantalla completa | Swipe 3 dedos ← → | ⌃← / ⌃→ (o continuo) | N2 / N3 |
| Mostrar escritorio | Separar 4 dedos | F11 (configurable) | N2 |
| Apps / Launchpad | Pellizcar 4 dedos | Abrir la app correspondiente vía el Host | N2 |
| Centro de notificaciones | Botón en la barra (no hay gesto de borde, porque el borde es de iOS) | Click en el reloj de la barra de menús | N2 |

Notas:
- **El momentum del scroll** lo calcula la PWA, que sigue la velocidad del dedo y envía eventos con `momentumPhase` tras levantarlo. Así se ve como el trackpad real: las apps de macOS ven inercia "de sistema". Esto es N1.
- **Los atajos de N2 dependen de la configuración del Mac del usuario.** El Host lee los "symbolic hotkeys" del sistema (`com.apple.symbolichotkeys`) para usar el atajo real configurado, no uno supuesto. Si un atajo está desactivado, la acción se marca como no disponible en la UI.
- Los gestos de 4 dedos son cómodos en el interior de 7.6", pero apretados en la pantalla exterior. En el modo compacto se sustituyen por la paleta de comandos.

## Comandos de teclado

### Requisito: ⌘⇧5 y los atajos de sistema
- Los eventos se publican en el **tap HID** (`CGEventPost(.cghidEventTap)`), no a nivel de sesión ni hacia una app concreta. Así los atajos globales los procesa el sistema como si vinieran del teclado físico: ⌘⇧3/4/5, ⌘Espacio, ⌘⇥, ⌃⌘Q, ⌘⌥Esc, F-keys y teclas multimedia.
- **⌘⇥ con ⌘ mantenido:** el selector de apps necesita que ⌘ siga presionado mientras se pulsa ⇥ varias veces. Por eso los modificadores tienen tres estados (ver [diseno.md](diseno.md#teclado)) y el protocolo envía `down` y `up` por separado, no solo combinaciones atómicas.
- **Teclas especiales:** fn/🌐, brillo, volumen, Mission Control (F3), Dictado y Spotlight se envían como eventos `NSSystemDefined` (teclas multimedia), no como keycodes normales.

### Extra: capturas que llegan al teléfono
Si usas mucho ⌘⇧5, lo natural es querer la captura **en el teléfono**:
- El Host vigila la carpeta de destino de capturas (`com.apple.screencapture location`). Cuando aparece una nueva, envía una miniatura por `control`.
- La PWA muestra un chip con la miniatura y la opción **Compartir**: la hoja de compartir de iOS vía Web Share API, para guardar en Fotos, enviar por WhatsApp, etc.
- Opcional: si la captura se hizo al portapapeles (⌃⌘⇧4), se ofrece en el chip de portapapeles.

### Riesgos a validar en el spike de la Fase 2
| Riesgo | Validación |
|---|---|
| Alguna combinación de sistema no se dispara con eventos sintéticos | Probar la lista completa en el spike (⌘⇧5, ⌘⇥, ⌘Espacio, ⌃↑, F11, ⌃⌘Q) y documentar los resultados. Fallback por comando: `screencapture -i`, `open -a`, AppleScript. |
| Secure Input (campos de contraseña, Terminal con "Secure Keyboard Entry") | Afecta a quien *lee* eventos, no a quien los publica, pero hay que verificarlo. |
| Pantalla bloqueada o loginwindow | Comprobar si se puede escribir la contraseña de desbloqueo. Si no, documentarlo como limitación. |
| Teclado físico del Duo: Safari se come ⌘+X | Ver qué combinaciones llegan a `keydown` en la PWA standalone. Las que no lleguen se resuelven con remapeo (p. ej. "Ctrl del teclado físico = ⌘"). |
