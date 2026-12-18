# Opciones y trade-offs

Para cada decisión se listan las alternativas reales, sus pros y contras, y una recomendación. Las restricciones que gobiernan todo son estas:

1. **$0 de mantenimiento** hoy, con la posibilidad de crecer si el proyecto se comparte.
2. **Compartible:** otras personas deberían poder instalarlo sin pagar ni pedir permiso.
3. **Sin apps nativas en el teléfono**, y por lo tanto sin Apple Developer Program ($99/año).
4. Prioridades de producto: **diseño**, **gestos**, **todos los comandos** (⌘⇧5 incluido) y **trackpad + touch**.

---

## 1. Host en el Mac

La restricción dura es que **ningún navegador puede inyectar mouse ni teclado en macOS**. Sea cual sea la opción, hace falta código nativo con permiso de Accesibilidad. Lo que cambia entre alternativas es cuánto código nativo hay y en qué lenguaje está.

| Opción | Pros | Contras |
|---|---|---|
| **A. Swift nativo** (menu bar) ⭐ | Acceso directo a todo lo que importa: ScreenCaptureKit, CGEvent a nivel HID (⌘⇧5 y atajos de sistema), eventos de scroll con fases (inercia real), gestos privados, `CGVirtualDisplay`. Pesa unos 15 MB y consume muy poca CPU, que importa porque queda corriendo siempre. | Solo funciona en Mac. libwebrtc es un binario grande (~10 MB). Para compartirlo hay que resolver Gatekeeper (ver §6). |
| **B. Electron** | WebRTC y la captura vienen gratis con Chromium. La UI se escribe en web y se puede compartir con la PWA. Abre la puerta a Windows y Linux. | ~150 MB y ~200 MB de RAM para una app residente. La inyección de input, los gestos y la pantalla virtual **siguen requiriendo módulos nativos**, así que el código difícil se escribe igual. Hay menos control sobre el encoder. |
| **C. Tauri (Rust)** | Binario chico. Rust en el core (webrtc-rs, crate screencapturekit, enigo). Puede ser multiplataforma. | WKWebView no sirve para emitir WebRTC, así que todo el pipeline va en Rust con crates menos maduros. Gestos y pantalla virtual igual por FFI a APIs de Apple. Es lo más lento de construir. |
| **D. Go + Pion** (daemon CLI) | Pion es una implementación WebRTC excelente. Un solo binario que se distribuye compilando desde el código fuente con Homebrew, sin Gatekeeper. | Las APIs de captura, input y pantalla virtual van por cgo/ObjC. Los permisos TCC de un CLI se asignan a Terminal o a launchd, lo que confunde al usuario. |
| **E. Navegador como host + helper** | "Es una web app": la captura y WebRTC corren en una pestaña de Chrome. | Necesita el helper nativo para el input de todas formas. Chrome pide permiso de captura **en cada sesión**. Si la pestaña se cierra, se cae todo. No puede crear una pantalla virtual. |
| **F. Compartir pantalla de macOS (VNC)** | No hay nada que instalar: viene en macOS. | VNC no tiene gestos, fases de scroll ni tamaño de pantalla a medida, y su latencia es mala. Choca con las prioridades 2 y 4. Descartada, aunque queda como referencia mínima. |

**Recomendación: A (Swift).** Tres de las cuatro prioridades (gestos, comandos de sistema, pantalla virtual) dependen de APIs profundas de macOS, y con cualquier otra opción las terminas escribiendo en Swift u ObjC igual, solo que detrás de un puente. La interfaz del Host será mínima: un ícono en la barra de menú con un QR de pairing. Toda la UI rica vive en la PWA.

**Puerta al crecimiento:** el contrato entre las piezas es [protocolo.md](protocolo.md), no el código. Si algún día se quiere un host para Windows, se escribe otro host que hable el mismo protocolo, y la PWA no cambia.

---

## 2. Transporte de video e input

| Opción | Pros | Contras |
|---|---|---|
| **WebRTC** ⭐ | Decode por hardware en Safari, jitter buffer, control de congestión, NAT traversal (P2P directo en la LAN), cifrado obligatorio y DataChannels no confiables para el movimiento. Es lo que usan Chrome Remote Desktop, Parsec y GeForce NOW. | libwebrtc en el Host es pesado. Hay menos control fino sobre el playout delay. |
| **WebSocket + WebCodecs** | Control total del pipeline. Simple. | TCP: un paquete perdido congela todo (head-of-line blocking). El tráfico pasa por Cloudflare, lo que suma latencia y consume cuota. Desde una PWA HTTPS no se puede ir directo a la LAN (mixed content). |
| **WebTransport + WebCodecs** | QUIC con datagramas: lo mejor de los dos mundos. | El soporte en Safari 27.1 no está confirmado. Necesita un servidor HTTP/3 alcanzable con certificado válido, y P2P no existe: siempre hay un relay. |
| **LL-HLS / MSE** | Trivial de servir. | Más de 1 s de latencia. Inviable. |

**Recomendación: WebRTC.** Es la única opción que da P2P desde una web en iOS. La alternativa con WebTransport queda anotada por si la latencia de WebRTC en Safari decepciona.

---

## 3. Señalización, cuentas y autenticación

Esta decisión es la que más afecta a que el proyecto sea compartible y gratis.

| Opción | Pros | Contras |
|---|---|---|
| **A. Cloudflare Access** (Zero Trust) | Login con OTP por email sin escribir código. Muy seguro. | El plan gratuito llega a 50 usuarios y queda atado a **tu** cuenta de Cloudflare. Para compartirlo tendrías que agregar a cada persona a tu allowlist. No escala y te hace responsable del acceso de otros. |
| **B. Cuentas propias** (passkeys/WebAuthn en un Worker) | Escala sin límite y es gratis. Las passkeys funcionan muy bien en iOS. | Hay que construir y mantener la gestión de cuentas y su recuperación. Es un sistema más que asegurar. |
| **C. Sin cuentas: pairing con QR** ⭐ | El Mac genera un `macId` aleatorio y una clave. El teléfono escanea un QR y guarda las credenciales. La "cuenta" es el par Mac↔dispositivo. No hay base de usuarios, contraseñas ni emails, así que tampoco hay datos personales que proteger. | Si borras los datos de la PWA, tienes que volver a escanear el QR. No hay "ver mis Macs desde cualquier dispositivo" sin emparejar cada uno. |

**Recomendación: C, y opcionalmente A como capa extra solo para tu instancia.** El Worker nunca decide quién controla un Mac: lo decide el Mac, verificando la firma del dispositivo emparejado, ligada al fingerprint DTLS (ver [seguridad.md](seguridad.md)). Por eso el Worker puede ser público y "tonto". Además, compartir no cuesta nada por usuario: cada Mac es un Durable Object que hiberna mientras está ocioso.

---

## 4. Infraestructura (gratis hoy, escalable mañana)

| Pieza | Gratis | Si crece |
|---|---|---|
| PWA (assets estáticos) | Workers Static Assets: los requests de assets estáticos no cuentan | Igual |
| Señalización | Workers + Durable Objects (SQLite) con WebSocket Hibernation | Workers Paid ($5/mes) da márgenes enormes |
| TURN (respaldo cuando P2P falla) | Cloudflare Realtime TURN tiene una cuota gratuita mensual | **Es el único costo que escala con el uso.** Mitigación: TURN solo cuando ICE falla, bitrate más bajo sobre el relay y un límite por Mac |
| Repo, CI y releases | GitHub (Actions en repo público y Releases) | Igual |

Arquitectónicamente, el costo por usuario es prácticamente cero porque **el video no pasa por nuestros servidores** (P2P). Esto escala mucho mejor que un relay propio.

> ⚠️ Antes de la Fase 2 hay que verificar los límites actuales del plan gratuito: requests/día de Workers, duración y almacenamiento de Durable Objects y GB/mes de Realtime TURN. No los cito de memoria a propósito.

**Self-host:** como el repo será open source, cualquiera puede desplegar su propio Worker con un botón "Deploy to Cloudflare". Eso protege el proyecto: si algún día tu instancia se queda corta, los demás no dependen de ti.

---

## 5. PWA: framework y UI

| Opción | Pros | Contras |
|---|---|---|
| Vanilla TS | Cero runtime y control total del hot path. | La UI con estado (ajustes, paleta de comandos, modos) se vuelve un enredo. |
| **Svelte 5** ⭐ | Se compila (runtime muy pequeño), tiene transiciones y animaciones de primera para una UI pulida y la reactividad es fina sin VDOM. | Ecosistema más chico que React. |
| Preact | 3 kB, API de React. | Las animaciones finas requieren más trabajo manual. |
| React | Ecosistema enorme. | El runtime y el VDOM son innecesarios para esta escala. |

**Recomendación: Svelte 5 + Vite + TypeScript** para la UI. El **hot path de input** (Pointer Events → DataChannel) va fuera del framework, en módulos TS puros que escriben directo en el canal, para que el render de la UI nunca añada latencia al puntero.

Límites de una PWA en iOS que condicionan el diseño:
- **No hay Vibration API**, así que el feedback háptico es limitado o nulo. Hay que compensarlo con feedback visual y sonido corto opcional.
- **Los bordes pertenecen a iOS**: el swipe inferior va al home y el superior al centro de control. Ningún gesto propio debe empezar a menos de ~24 px de un borde.
- El teclado del sistema solo se abre como respuesta a un toque del usuario (focus en un input), no por código.
- No se puede bloquear la orientación desde JS. El layout tiene que responder a cualquier orientación.

---

## 6. Distribución del Host sin pagar Apple

Sin Apple Developer Program no hay notarización, así que Gatekeeper avisará al abrir la app por primera vez.

| Opción | Pros | Contras |
|---|---|---|
| **.app en GitHub Releases, firmada con un certificado propio** ⭐ | Es gratis y el usuario descarga y abre. Con un certificado autofirmado **estable**, los permisos de Accesibilidad y Grabación **sobreviven a las actualizaciones**. | La primera vez hay que ir a Ajustes → Privacidad y seguridad → "Abrir igualmente". Se explica con una guía de un paso. |
| Firma ad-hoc | Es lo más simple. | **Cada actualización pierde los permisos de TCC**, porque cambia el hash. Es una mala experiencia. |
| Compilar desde el código (`make install`) | Sin cuarentena, así que no hay aviso de Gatekeeper. | Requiere Xcode CLT, por lo que solo sirve a gente técnica. |
| Pagar $99/año y notarizar | Instalación limpia y actualizaciones sin fricción. | Cuesta dinero. Es **el camino a seguir si crece**, y no requiere cambiar la arquitectura. |

**Recomendación:** .app con certificado propio en GitHub Releases, más `make install` para desarrolladores. Actualizaciones con **Sparkle**, que es gratis y firma con claves EdDSA propias, sin depender de Apple. Si el proyecto crece, se paga la notarización.

---

## 7. Teclado: ver [diseno.md](diseno.md#teclado)

## 8. Puntero (trackpad vs touch): ver [diseno.md](diseno.md#puntero)

## 9. Gestos y comandos: ver [gestos-y-comandos.md](gestos-y-comandos.md)
