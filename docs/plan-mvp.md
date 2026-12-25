# Plan del MVP (fases 2–4)

> Estado: **aprobado** (2026-12-18), con las 5 decisiones del final. El MVP es de uso personal: se aceptan atajos (dominio `workers.dev`, configuración a mano, poco pulido) siempre que no condicionen la arquitectura final. El protocolo, el pairing y la conexión P2P se construyen como en la versión final desde el inicio.

## Qué significa "MVP terminado"

Una sesión de trabajo completa usando el Mac desde el Duo en **modo laptop**, sin volver a Chrome Remote Desktop:
- escribir cómodo (teclado Mac propio o el de iOS), con autocorrector cuando conviene;
- ⌘⇧5 y el resto de los atajos;
- trackpad y pantalla táctil con scroll en ambos ejes, clic derecho y arrastre;
- abrir y cerrar la PWA, o plegar el teléfono, sin perder la sesión.

## Lo que ya está validado (spikes de la fase 2)

| Supuesto | Resultado |
|---|---|
| APIs de plegado en la PWA instalada | ✅ Funcionan. Regla de detección en [diseno.md](diseno.md#specs-del-duo-referencia-de-diseño) |
| Atajos de sistema publicados desde una app | ✅ ⌘⇧5 y la batería, por el tap HID |
| Video Mac → Safari por WebRTC | ✅ ~100 ms p50, ~135 ms p95, estables, a 2940×1912 (VideoToolbox) |
| Teclado físico en la PWA | ⏸ Sin probar (falta un teclado Bluetooth). No bloquea el MVP |

## Etapas

Cada etapa termina en algo que se prueba en el Duo. El orden pone primero lo que más se usa (video, puntero, teclado) y deja para después lo que pule.

### E1. Cimientos conectados: ver el Mac en la PWA, con pairing

> **Estado (2026-12-18): completo, probado en el Duo** (PWA instalada, pairing por QR desde la app, video del Mac en el teléfono). Antes se probó de punta a punta en el Mac con Chrome como viewer: pairing, reconexión sin código y video a 2940×1912. También se probaron tres rechazos: código usado, clave falsa con un deviceId conocido y dispositivo desconocido. Señalización: 14 pruebas automáticas contra el Worker desplegado (`cloud/test`). Cambio respecto del diseño: el QR se escanea desde la PWA, no con la Cámara (ver [seguridad.md](seguridad.md#pairing-una-vez-por-dispositivo)).

**Se construye**
- `shared/protocol/`: JSON Schema de los mensajes de [protocolo.md](protocolo.md), con tipos generados para TS y Swift.
- `cloud/`: el Worker final, con el Durable Object `Room`, firma HMAC en la señalización y WebSocket Hibernation ([seguridad.md](seguridad.md#cloudflare)). Reemplaza al Worker del spike.
- `host-mac/`: pasa de CLI a **app de barra de menú** (`.app`), con estado de conexión, el QR de pairing y la gestión de permisos. Reutiliza la captura y el peer del spike.
- `web/`: PWA en Svelte 5 + Vite + TS, con manifest, la pantalla de pairing (escanear el QR con la cámara de iOS abre la PWA con el fragmento `#`) y el video a pantalla completa.
- Pairing y autenticación por conexión: clave ECDSA no extraíble en el teléfono y firma ligada a los fingerprints DTLS.

**Se prueba:** instalar la PWA, escanear el QR del Mac, ver la pantalla; cerrar y abrir la PWA y que reconecte sola; que un segundo teléfono sin emparejar no pueda conectarse.

**Por qué el pairing va en E1:** desde E2 la conexión controla el Mac. Una sala con un código adivinable, como la del spike, no basta ni para uso personal.

### E2. Puntero: trackpad y pantalla táctil

> **Estado (2026-12-18): completo, probado en el Duo.** Cambios respecto del plan: el modo táctil se rediseñó tras probarlo (un dedo mueve la vista, dos dedos hacen scroll; ver [diseno.md](diseno.md#pantalla-táctil-p2)); se agregó zoom local con pellizco; la vista sigue a la postura (adelanto de E4); el cursor lo dibuja el teléfono.

**Se construye**
- Host: `InputInjector` con mouse relativo y absoluto, `pointer.sync` antes de cada botón, clic, doble clic, clic derecho, arrastre, y scroll con fases e inercia (N1).
- PWA: `trackpad.ts` (P1) y la pantalla táctil (P2) según [diseno.md § Pantalla táctil](diseno.md#pantalla-táctil-p2): tap = clic inmediato, arrastre = scroll con bloqueo de eje, mantener = lupa, doble tap y mantener = arrastrar, dos dedos = clic derecho o scroll.
- Canal `motion` no confiable para los movimientos; `input` confiable para botones.
- Layout fijo de **modo laptop** (pantalla arriba, trackpad abajo), con un selector manual para probar los demás.

**Se prueba:** navegar en Finder y Safari, scroll vertical y horizontal con inercia, clic derecho, arrastrar un archivo, seleccionar texto.

### E3. Teclado

> **Estado (2026-12-18): completo, probado en el Duo.** Ajustes tras la prueba: favoritos a pedido (★), trackpad activable con ambos teclados (franja de 96 px con el teclado del iPhone), símbolos dobles en las teclas, modificadores que se sueltan si iOS cancela el toque y red de seguridad de 15 s en el Mac. Pendiente: probar teclado físico Bluetooth.

**Se construye**
- K2, el teclado Mac propio (layout ES-ISO, fila de función), con modificadores en tres estados (fijo, bloqueado, mantenido) y repetición de teclas.
- K1, el teclado de iOS con la fila Mac, en modo Composición (texto Unicode al confirmar) y modo Directo (tecla a tecla).
- El botón para alternar K1/K2, que se recuerda por modo.
- Host: teclas por keycode en el tap HID, texto con `CGEventKeyboardSetUnicodeString`, y atajos de sistema (⌘⇧5, ⌘⇥ manteniendo ⌘, ⌃↑…).
- K3, la paleta de comandos, con la lista de [gestos-y-comandos.md](gestos-y-comandos.md).

**Se prueba:** escribir un correo largo con K1, usar la terminal y un editor con K2, ⌘⇧5 y ⌘⇥, tildes y ñ.

**Hito: con E1–E3 el MVP ya se puede usar a diario en modo laptop.**

### E4. Modos del Duo y pantalla virtual

**Se construye**
- `layout.ts`: la detección de postura validada (postura + cantidad de segmentos, pliegue leído ~300 ms después del último cambio), con los 4 layouts de los mockups. Compacto mide 461 px de ancho, no 382.
- Host: `VirtualDisplayManager` con `CGVirtualDisplay` al tamaño del área de video y recreación al cambiar de postura. Respaldo: espejar la pantalla real.
- Esto también ataca los 35 fps del scroll medidos en el spike, porque se encodan menos píxeles que el Retina completo.

**Se prueba:** pasar de cerrado a laptop, a libro y a tablet sin cortar la sesión; scroll a 60 fps en modo laptop.

**Estado (2026-12-18): terminado y probado en el Duo.**
- Host: `VirtualDisplay` (API privada `CGVirtualDisplay`, puente en `CGVirtualDisplayBridge/`) a 2× con espejo de las pantallas reales (`.forAppOnly`); `HostController` atiende `display.request` en una cola donde gana el último pedido, cambia la captura al `displayID` nuevo y cae al espejo de la pantalla real si la virtual falla; `InputInjector.retarget`. Al cerrar la sesión la virtual se elimina y el Mac vuelve a su pantalla.
- Lo que se midió con `DuoDisplayProbe` (macOS 26.6), y que cambia el diseño:
  - Hay un **mínimo de 800×540 pt** (lado largo × lado corto) para el modo 2×. Con menos, la pantalla no queda online o macOS rechaza el modo (error 1001). `VirtualDisplay.fit` agranda el área sin cambiar el aspecto.
  - Reaplicar settings no redimensiona bien: cada tamaño es una pantalla nueva (otro `displayID`), que se crea antes de soltar la anterior. Un cambio tarda ~650 ms.
  - El modo 2× se elige a mano cuando la pantalla ya está online, porque macOS a veces elige el de 1×.
- PWA: `layout.ts` (los 4 modos), `coords.ts` (en compacto vertical el escenario se gira 90°). `display.request` mide el área nominal del video. Vista siempre apilada; controles = teclado Mac + trackpad o nada; escala de la interfaz 0,65 / **0,8** / 1. Detalle de las decisiones en diseno.md (bloques "Revisado tras probar E4").
- iOS 26: la web app instalada abre con la ventana más corta que la pantalla (el alto de la barra de estado) y no dibuja nada debajo. Se arregla con `html { min-height: min(100lvh, calc(100% + env(safe-area-inset-top))) }` en vertical y `100lvh` en horizontal (WebKit 301108). Por lo mismo se quitó el teclado de iOS (K1).
- El viewer manda `bye` al desconectarse (sin él, el Mac quedaba ~25 s con el escritorio encogido).
- Pendiente fuera de etapa: el sonido de tecla no se escucha en el Duo y la vibración no es posible desde la web. La latencia al cambiar de escritorio se nota: va a E6 (encoder propio).

**Pedidos del usuario para el modo cerrado (pantalla exterior):**
1. Siempre horizontal: iOS no permite bloquear la orientación desde una web app, así que con el teléfono cerrado y en vertical la interfaz se dibuja girada 90° (hay que transformar las coordenadas de todos los gestos).
2. Aprovechar la franja negra: la pantalla virtual con la forma exacta del área la elimina; los controles flotan encima.

### E5. Gestos y extras

**Se construye**
- Gestos N2 (3 y 4 dedos → Mission Control, Exposé, escritorios, Launchpad) por los atajos resueltos de `com.apple.symbolichotkeys`.
- **Archivos del teléfono al Mac** (pedido tras E4): botón "Subir" con el selector de iOS (Fotos, Archivos), llegan a `~/Downloads` sin sobreescribir. Comparte el canal `file` troceado con lo siguiente.
- Capturas al teléfono: el Host vigila la carpeta de capturas y la PWA ofrece compartirlas (Web Share API).
- Portapapeles de texto en los dos sentidos.
- K4, el compositor de textos largos y el dictado.

**Se prueba:** cambiar de escritorio con 3 dedos, ⌘⇧5 y compartir la captura desde el teléfono, copiar en el Mac y pegar en el teléfono.

### E6. Robustez y rendimiento

**Se construye**
- Reconexión cuando iOS suspende la PWA (ICE restart y estado de la sesión en el DO).
- Encoder propio sobre VideoToolbox con control de tasa de baja latencia (meta: −10 a −20 ms) y control de los keyframes grandes (los picos aislados del spike).
- TURN de Cloudflare para usarlo con datos móviles.
- Overlay de estadísticas (latencia, fps, ruta) y arranque al iniciar sesión en el Mac.

**Se prueba:** una hora de uso con datos móviles y bloqueos del teléfono de por medio.

### Estado al cerrar la primera versión (2026-12-19)

**E5, hecho:** subir fotos y archivos a `~/Downloads`, portapapeles de texto en los dos sentidos. **Descartado:** capturas al teléfono (no hacían falta) y K4 (dependía del teclado de iOS, que se quitó). **Parcial:** gestos de 3 dedos con atajos fijos; falta leer `com.apple.symbolichotkeys` y los de 4 dedos.

**E6, hecho:** reconexión automática (latido por los stats de control), encode a la resolución del teléfono y tope al jitter buffer con playout-delay (buffer de 150–230 ms a 15–50 ms con movimiento), sonido del Mac (ADM propio + Opus estéreo), Mac despierto durante la sesión, bloqueo con Face ID (WebAuthn local), arranque al iniciar sesión. **No hace falta por ahora:** encoder propio (encode medido en 8–13 ms).

**Pendiente para después:**
- TURN de Cloudflare (redes que bloquean la conexión directa; con wifi de casa y datos móviles conecta directo).
- Gestos de 3/4 dedos con los atajos configurados del Mac.
- Silenciar los parlantes del Mac mientras el teléfono recibe el sonido; bloquear el Mac al terminar la sesión.
- Vibración al tocar: hecha (2026-12-19), con ajuste propio separado del sonido. En la PWA instalada (iOS 26) solo vibra un `<input switch>` tocado por el dedo, no uno cambiado desde código; cada tecla lleva un interruptor invisible encima.
- La passkey del bloqueo se perdió una vez (iOS dijo que no había llave para el sitio); causa sin confirmar. La salida es volver a emparejar.

Los gestos N3 (que siguen al dedo, con API privada) quedan para después del MVP, como experimento opcional.

## Decisiones de esta etapa

| # | Decisión | Recomendación | Por qué |
|---|---|---|---|
| 1 | Cómo se construye la `.app` | **SwiftPM + un script que arma el bundle**, sin proyecto de Xcode | Ya funciona así el emisor. Se compila desde la terminal, no hay `.pbxproj` que mantener, y el script firma con un certificado propio. |
| 2 | Firma de la app | **Certificado autofirmado propio**, creado una vez en Acceso a Llaveros | macOS ata los permisos de Grabación de pantalla y Accesibilidad a la firma. Con una firma estable, no hay que volver a darlos en cada compilación. Gratis. |
| 3 | Pairing desde E1 | **Sí** | Desde E2 la conexión controla el Mac (ver E1). |
| 4 | Modo con el que se empieza | **Laptop** | Es la razón del proyecto y donde más importa escribir cómodo. Las posturas ya están validadas, así que E4 es solo layout. |
| 5 | Worker | **Uno nuevo (`macbook-duo`) en `workers.dev`** | El del spike queda como herramienta de medición. El origen ata la PWA y sus claves; si después cambia el dominio, se reinstala y se re-empareja una vez. |

Costo: $0. Todo cabe en el plan gratuito de Cloudflare, y la única dependencia pesada (libwebrtc) es gratuita.

## Pendientes (al 2026-12-20)

La lista viva de lo que falta. Las secciones de abajo quedan como historia.

**Distribución del Mac (hecho el 2026-12-20, falta una prueba):** la app se instala desde un DMG en GitHub Releases (`make release` / `make publish`, ver [host-mac/README.md](../host-mac/README.md)), sin Developer ID ni notarización: se abre una vez con *Abrir de todas formas*. Revierte el descarte del DMG anotado abajo; Developer ID, notarización y Sparkle siguen descartados. La app ya se renombró a Tinybook (bundle id `io.github.sshlpe.tinybook`, certificado "Tinybook", con migración desde `dev.macbookduo.host`).
- [ ] **Probar la descarga como otra persona:** bajar `Tinybook-0.1.0.dmg` del release desde el navegador, arrastrar a Aplicaciones y comprobar que aparece el bloqueo, el botón *Abrir de todas formas* en Ajustes, y que la app arranca y conserva los permisos. Simulado con cuarentena (Gatekeeper la rechaza, como se espera), pero no visto con clics reales.
- [ ] Respaldar el certificado `Tinybook.p12` fuera del Mac (gestor de contraseñas o nube). Si se pierde, todos vuelven a dar los permisos una vez.
- [x] Subir `5502c3f` (`make publish` siempre rearma el DMG) con el próximo cambio.
- [ ] **Actualizador en la app (hecho el 2026-12-20, falta probarlo con clics):** revisa GitHub, pregunta, verifica la firma contra el certificado de la app instalada y reemplaza ([host-mac/README.md § Actualizador](../host-mac/README.md#uso)). Verificado: rechaza DMGs ad-hoc, con el binario adulterado o con archivos agregados; el script de reemplazo restaura la versión anterior si falla. Desde el teléfono: si la app del computador es anterior (revisión del protocolo), la PWA avisa y ofrece actualizarla a distancia (`host.update`); el host de Windows también responde. Publicadas `mac-v0.2.0` y `mac-v0.2.1`. Falta: ver una actualización real con clics (de 0.2.1 a la siguiente) y si macOS pide el permiso de **Gestión de apps** al reemplazar una app con certificado propio, sin Team ID.

**Funciones:**
- [x] **Varios computadores por teléfono** (2026-12-20): la PWA guarda varios emparejamientos (cada uno con su clave de dispositivo). Al abrirla muestra la lista con cuál está prendido o en uso (`GET /status`, firmado con "macId|status|ts", sin abrir sesión) y Face ID se pide al elegir uno, no al abrir. Desde Ajustes → *Desconectar* se vuelve a la lista; *Olvidar* está en la lista (⋯, con confirmación). El emparejamiento anterior se migra solo.
- [ ] **Multipantalla** (rehecho el 2026-12-20, falta probarlo en el Duo y con el Samsung): el teléfono *reemplaza* a un monitor; los demás siguen extendidos con su escritorio (antes todos espejaban la virtual y se veían iguales). El monitor se elige en un carrusel de tarjetas con una miniatura fija de cada uno, en el orden del escritorio; "A la medida" / "Tal cual" es un ajuste aparte. Medido con `DuoDisplayProbe --multi` (monitor falso = otra `CGVirtualDisplay`), macOS 26.6:
  - Si el monitor reemplazado es el **principal**, macOS le pasa su escritorio a la virtual solo.
  - Si es **secundario**, la virtual estrena un escritorio vacío y el del monitor queda oculto. Cambiar cuál es la principal no sirve (el escritorio principal sigue a la principal e intercambia ventanas). Lo que funciona: sacar las ventanas del monitor a la principal *antes* del espejo y llevarlas a la virtual *después*; al soltarlo, deshacer el espejo (la virtual sigue extendida con las ventanas) y devolverlas. Lo hace `WindowMover` por Accesibilidad. Solo el escritorio visible del monitor; las apps en pantalla completa no.
  - La posición de la virtual en la disposición se ignora si va en la misma configuración que el espejo: se pone después. La disposición se corre cuando la virtual cambia de ancho, así que el lugar de las ventanas se guarda relativo al monitor.
  - Miniaturas: `SCScreenshotManager` a 360 px en 30–50 ms. El monitor que espeja no se puede capturar: su tarjeta es la virtual.
  - Prueba de punta a punta sin el Duo ni un segundo monitor: `node bench/multi.mjs` (11 comprobaciones).
- [ ] **Mac lento en acomodarse** al rotar, plegar o cerrar la sesión (~1,6 s medido en el host). Hipótesis sin confirmar: el monitor Samsung externo espeja la pantalla virtual y se resincroniza en cada cambio. Prueba propuesta con DuoDisplayProbe; arreglos baratos: seguir transmitiendo la pantalla vieja hasta que la nueva esté lista, debounce 250 → 100 ms.
- [ ] **Host para Windows** (reactivado el 2026-12-20, en Go: `host-win/`, ver su README): primera versión hecha y probada en el Mac (encoder real, sesión completa contra un viewer en Go, señalización contra el Worker real). Falta probarla en el PC de mi hermano: captura DXGI, SendInput, portapapeles y bandeja (`Tinybook.exe -selftest` primero). Después: la PWA en Android, encoder por hardware si openh264 queda corto, archivos y sonido.
  - **2026-12-21: primera sesión real iPhone ↔ Windows, funciona** (`win-v0.1.1`).
- [ ] **Teclado de Windows** (hecho el 2026-12-21, falta probarlo en el PC con la 0.1.4): Ctrl · ⊞ · Alt · AltGr · Supr, paleta y gestos de Windows, sin traducción en el host (`raw`, revisión 3). Tocar ⊞ abre Inicio; para ⊞ E se mantiene ⊞ y se toca E. En Ajustes se puede volver al de Mac, por computador.
- [ ] **Naranja = en uso** (hecho el 2026-12-21): ícono de la bandeja (Windows) y de la barra de menú (Mac) con un teléfono conectado. El del Mac falta instalarlo y publicarlo.
- [x] **Escritura** en la lista de computadores (2026-12-21): ayuda al escribir y palabras, que no son de un computador. La lista va en orden de emparejamiento.
- [ ] **"A la medida" en Windows:** necesita un driver de pantalla virtual. Mientras tanto, con un PC solo existe "tal cual" y el selector no se muestra.
- [x] **Nombres propios** (2026-12-21). En ⋯ se le puede cambiar el nombre a cada uno.
- [ ] **Windows, apariencia:** la configuración y el QR se ven en ventana propia (modo app de Edge; hecho el 2026-12-21, falta verlo en el PC). Falta el ícono incrustado en `Tinybook.exe`.
- [ ] **Cortes repentinos** (hecho el 2026-12-24, publicado en Mac 0.2.3 sin prueba larga): falta usarlo un buen rato por wifi, con la pantalla quieta y tras dormir y despertar el Mac. Si se corta, buscar `teléfono:` en el registro. La parte de Windows (stats cada segundo) va en la 0.1.8.
- [ ] **Windows 0.1.8, VPS** (publicado el 2026-12-25 sin probar en un PC): al cerrar Escritorio remoto (Windows App) la sesión queda con un monitor ficticio que no se puede capturar, y el teléfono quedaba en negro reconectando. Ahora el latido sigue, el teléfono explica el motivo (`stats.problem`) y el video sigue a la pantalla nueva sin cortar. Falta probarlo en la VPS.
- [ ] **Windows 0.2.0, "modo VPS"** (publicado el 2026-12-25): servicio opcional que devuelve el escritorio a la consola al cerrar Escritorio remoto, arranca con Windows y muestra la pantalla de contraseña. Probado en Windows Server 2025 con un teléfono simulado (`.github/workflows/modo-vps.yml`, corre al subir a la rama `modo-vps`). Falta en una VPS real: activarlo desde el menú, cerrar Windows App y reiniciar. Pendiente: emparejar otro teléfono sin desactivarlo.
- [ ] **Windows 0.2.1** (no publicar sin firma: Defender marcó la 0.2.0 como `Trojan:Win32/Bearfoos.A!ml` en 1 de 3 equipos y borró el programa; el publicado es idéntico al compilado desde el código):
  - [x] Bloquear a los 5 minutos sin uso (rama `modo-vps`, probado en Windows Server).
  - [ ] Botón **Desbloquear** con la contraseña guardada en el teléfono (rama `modo-vps`): falta probar en un Android y un iPhone reales que el administrador de contraseñas la ofrezca y la guarde. Necesita desplegar la web.
  - [ ] Reportar la 0.2.0 a Microsoft como falso positivo (microsoft.com/wdsi/filesubmission).
  - [ ] Certificado Open Source de Certum en la nube (49 €, solo uso no comercial). Preguntar antes la vigencia y si aceptan documentos de fuera de la UE. Firmar el `.exe` antes de generar el `.sig` de actualización.
  - [ ] Ícono **"Reparar Tinybook"** en el escritorio, creado al activar el modo VPS: un script aparte (no una opción del menú, que se borra con la app) que descarga Tinybook, comprueba el certificado, la repone en `%ProgramFiles%\Tinybook` y enciende el servicio. Conserva teléfonos y opciones. No toca el antivirus ni corre de fondo. Probarlo en GitHub borrando el programa.
  - Descartado: que se reinstale sola, que se excluya sola del antivirus, o un reparador remoto siempre encendido (se comportan como malware).
- [ ] **Pantalla como trackpad** (2026-12-24, opción en Ajustes y en la fila de atajos): falta afinar la velocidad del cursor en el Duo y probarla en el PC.
- [ ] **Selector de pantallas en Windows** (publicado en 0.1.7): miniaturas y orden de los monitores; falta verlo en un PC con dos monitores en modo Extender.
- [ ] Pendientes chicos de antes: gestos de 3 y 4 dedos con los atajos reales del Mac, silenciar los parlantes del Mac mientras suena en el teléfono, bloquear el Mac al desconectar, sesión completa por TURN.

## Después del MVP (anotado el 2026-12-19, revisado el mismo día)

**Decisión (2026-12-19): queda como herramienta personal, no como producto.** Hay muchas apps de escritorio remoto y la ventaja de esta es que cubre exactamente lo que uso para trabajar sin pagar otra. Sigue siendo open source (MIT) para quien quiera montar su propio Worker, pero no hay servicio hospedado, pagos ni distribución firmada. Se descartan: Apple Developer + notarización + DMG + Sparkle y servicio hospedado/pagos. Android y Windows se descartaron ese día y se reactivaron el 2026-12-20, solo para mi hermano (ver pendientes). El costo sigue en $0/mes.

Lo que queda, por utilidad:

1. **Multipantalla:** hecho (2026-12-19), falta probar con dos monitores. Selector único: "A la medida" junta todo en la virtual; cada monitor real se ve tal cual.
2. **Optimizar el streaming** (se siente algo lento): al final, cuando las funciones estén cerradas.
3. **Varios Macs por teléfono**, solo si llega a hacer falta.

**Teclado: precisión al escribir sin mirar** (hecho el 2026-12-19). Los toques en los huecos entre teclas ya van a la tecla más cercana; lo que queda son errores de tecla vecina (r por t, p por o):
- **Corrección de puntería:** registrar dónde cae el dedo dentro de cada tecla mientras se escribe normal y compensar el desvío promedio (por tecla o por zona del teclado). Sin diccionario.
- **Teclas que cambian de tamaño por dentro:** con la palabra en curso (lo escrito desde el último espacio, clic, flecha o Enter) y listas de palabras con frecuencia, un toque en el borde entre dos teclas va a la que forma palabra; un toque claro en una tecla sigue escribiendo esa tecla. Sin cambios visibles y con opción para apagarlo.
- **Descartado por ahora:** autocorrección que reemplaza al apretar espacio (borra y reescribe en el Mac: rompe la terminal, el código y las contraseñas). Si hace falta, más adelante una barra de sugerencias que solo cambia la palabra cuando se toca.

Pendientes chicos: gestos de 3 y 4 dedos con los atajos reales del Mac, silenciar los parlantes del Mac mientras suena en el teléfono, bloquear el Mac al desconectar, y probar una sesión completa por relevo TURN.

**Costo de uso personal (solo yo): $0/mes.** Todo cabe en los planes gratuitos: Workers y Durable Objects (SQLite) gratis con tope diario holgado, Rate Limiting y la analítica GraphQL sin costo, y TURN con 1.000 GB gratis al mes (el tope del Worker es 20 GB por Mac). Si algún día se pasara un tope diario gratuito, el servicio se detiene hasta el día siguiente en vez de cobrar.
