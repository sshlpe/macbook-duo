# Seguridad

El Mac Host **da control total del Mac** a quien conecte, así que la seguridad no es opcional. El diseño es en capas, y la tabla dice qué capa frena cada amenaza y cuál no tiene ninguna.

## Modelo de amenazas

| Amenaza | Capa que la frena |
|---|---|
| Un tercero encuentra la URL de la PWA o de `/signal` | No le sirve: para entrar a un Room necesita `macId` (128 bits aleatorios) más un token derivado de `roomSecret`, y aun así el Mac exige la firma de un dispositivo emparejado. En tu instancia, Access puede añadirse como capa extra. |
| Se filtra `roomSecret` | Permite hacer ruido en la señalización, pero **no da control**: sigue faltando la clave privada del dispositivo. Se regenera desde el menú del Host, lo que obliga a re-escanear el QR. |
| Un bug en el Worker, o alguien que lee o altera la señalización | **Pairing de dispositivo**: el Host solo acepta viewers cuya clave tiene registrada en su Keychain |
| Alguien con control del Worker (la cuenta de Cloudflare, o quien opera el servidor) cambia la app del teléfono que este sirve | Ninguna capa técnica. La app del teléfono se carga desde el Worker, y la clave del dispositivo no se puede exportar, pero cualquier código servido desde ese mismo origen puede usarla para firmar. Una app modificada podría conectarse a los computadores emparejados y ver lo que se escribe en ella. Lo que protege aquí es la cuenta (2FA) y usar solo servidores de alguien de confianza. |
| Alguien intercepta el tráfico | WebRTC cifra siempre (DTLS-SRTP), y la señalización va por WSS |
| MITM en la señalización (por ejemplo, un Worker comprometido que cambia el SDP) | Se verifica el **fingerprint DTLS** dentro del handshake de pairing (ver abajo) |
| Una sesión queda abierta y olvidada | Timeout por inactividad, indicador visible en la barra de menú y "Desconectar" con un click |

## Pairing (una vez por dispositivo)

1. En el Mac Host: **"Emparejar dispositivo"** muestra un QR con el enlace `https://<origen>/#pair=<base64url({v, m: macId, s: roomSecret, c: código, n: nombre del Mac})>`. El código es de un solo uso, vence a los 2 minutos y se invalida al cerrar la ventana. Los datos van en el fragmento `#`, que nunca llega al servidor.
2. **El QR se escanea desde dentro de la PWA instalada** (cámara con `getUserMedia` + jsQR), o se pega el enlace. En iOS, la app instalada en la pantalla de inicio **no comparte almacenamiento con Safari**: si se escaneara con la app Cámara, el enlace se abriría en Safari y el emparejamiento quedaría allí, no en la app. Al leer el enlace, la PWA borra el fragmento de la URL para que el secreto no quede en el historial.
3. La PWA genera un par de claves **WebCrypto ECDSA P-256 no extraíble** y lo guarda en IndexedDB (la `CryptoKey` se guarda por structured clone; nunca se exporta la privada).
4. En la primera conexión, la PWA envía `pair.register { deviceId, name, publicKey (SPKI), code }` justo después de `hello`. El Host valida el código en tiempo constante y guarda la clave pública en el Keychain. Si recibe un `pair.register` de un dispositivo que ya conoce con la misma clave (el teléfono no alcanzó a guardar el `pair.ok`), no consume ningún código y pasa directo al desafío.

## Autenticación en cada conexión

1. El Host envía `pair.challenge { nonce }`.
2. La PWA firma `"duo-auth-v1|<nonce>|<fingerprint del viewer>|<fingerprint del host>"` (ECDSA P-256, firma `r||s` de 64 bytes) y responde `pair.response`. Los fingerprints se nombran por rol, no como local/remoto, para que los dos extremos armen el mismo mensaje. Cada uno lee el suyo de su propia descripción local y el del otro de la remota.
3. El Host verifica la firma con la clave registrada **y** que los fingerprints coincidan con los de su propia `RTCPeerConnection`. Esta comprobación es la que impide que un intermediario en la señalización se haga pasar por alguno de los extremos.
4. Hasta recibir `pair.ok`, el Host **no envía video ni procesa input**. La captura de pantalla ni siquiera arranca hasta autenticar.
5. **Un rechazo es definitivo:** después de `pair.denied`, la sesión no procesa ningún otro mensaje y se cierra. Un dispositivo desconocido que no envía `pair.register` se rechaza a los 3 s, y toda la verificación tiene un límite de 30 s.

> Riesgo conocido: Safari puede borrar el almacenamiento de una web que no se usa durante mucho tiempo. En una PWA instalada en la pantalla de inicio ese riesgo es menor, pero si ocurre basta con volver a emparejar. El Mac permite revocar dispositivos desde su menú.

## Reglas del Host

- Solo **un viewer** a la vez.
- Notificación de macOS al iniciar cada sesión, con el nombre del dispositivo, y un ícono de la barra de menú que cambia de color mientras hay alguien conectado.
- Timeout configurable (por defecto 30 min sin input) y "Desconectar" desde la barra de menú.
- No se guarda nada del video ni del input. Los logs no incluyen el contenido de `text.insert` ni del portapapeles.
- Opcional: modo "solo ver", que no inyecta input.

## Modo VPS (Windows)

El agente corre como SYSTEM para poder mostrar la pantalla de contraseña, así que una falla suya compromete el equipo entero. Por eso es opcional, y:
- El `.exe` y los datos están en `%ProgramFiles%\Tinybook`; los datos (secreto y teléfonos) solo los leen SYSTEM y los administradores.
- El servicio no habla con la red. Entre él y el agente solo hay un evento sin nombre, heredado, para Ctrl+Alt+Supr.
- El agente no empareja teléfonos ni abre ventanas. Olvidar un teléfono pide permiso de administrador.
- Si no puede bloquear la sesión que lleva a la consola, la desconecta.
- Opcional: bloquea la sesión tras 5 minutos sin teléfono y sin mouse ni teclado (nunca con Escritorio remoto abierto).
- Botón **Desbloquear**: el teléfono manda la contraseña por el canal cifrado (`unlock`). El agente solo la escribe si está en la pantalla de contraseña (no en un permiso de administrador ni en una ventana), un intento por toque. Cómo se guarda: ver *Desbloquear el Mac*.
- El registro no guarda lo escrito ni su largo.
- Cambia la política `SoftwareSASGeneration` y la restaura al desactivarse.
- **Reparar Tinybook** es un script en `%ProgramFiles%\Tinybook`, donde solo escriben los administradores. Corre solo cuando alguien lo abre. Instala únicamente un archivo con el mismo SHA-256 que la copia que lo escribió. Solo si Windows Defender bloquea esa copia, y después de preguntar (la respuesta por defecto es No), excluye ese archivo, no la carpeta: Defender deja de revisarlo, también tras las actualizaciones, que verifica la firma Ed25519. El permiso se retira al desactivar el modo VPS.

## Desbloquear el Mac

- El teléfono manda la contraseña por el canal cifrado (`unlock`). El Mac solo la escribe si está bloqueado y es la sesión visible; lo comprueba otra vez justo antes. No la guarda ni la registra (tampoco su largo).
- Después de desbloquearlo a mano, el teléfono ofrece guardar la contraseña. Con ella guardada, el computador se desbloquea solo al entrar: la huella o Face ID ya se pidió al elegirlo. Una vez por entrada; si se bloquea a mitad de la sesión, no.
- Queda en IndexedDB de ese teléfono, cifrada (AES-GCM) con una clave que sale de la llave de acceso (WebAuthn PRF): sin la huella no se puede leer. Sin PRF en el navegador, con una clave no extraíble. Nunca pasa por el servidor. Olvidar el computador la borra.
- Si la guardada falla se borra, para no gastar intentos en cada entrada.
- Quien controle el servidor podría publicar una web que la lea después de la huella, igual que podría usar el emparejamiento.
- Desbloqueado a distancia, el Mac queda abierto para quien esté al lado. Menú → *Bloquear el Mac un minuto después de desconectar* (apagado por defecto).

## Cloudflare

- `/signal` exige `sig = HMAC-SHA256(signalKey, "macId|role|ts")` con una ventana de ±60 s, donde `signalKey = HKDF-SHA256(roomSecret, salt vacío, info "duo-signal-v1")`. El DO la recibe del Host en su primer registro por la cabecera `X-Duo-Signal-Key` (TOFU) y nunca ve `roomSecret`. Un host que después presente otra clave recibe 409: para cambiar de clave, el Mac regenera su identidad (`macId` nuevo).
- **Código de invitación** (`INVITE_CODE`, secreto opcional). La URL del Worker no es secreta, así que con el código configurado el primer registro de una sala exige `X-Duo-Invite`; si no lo trae o no coincide, responde 403. Las salas ya registradas, y los teléfonos, no lo necesitan. El código se normaliza (mayúsculas, sin espacios ni guiones) y se compara en tiempo constante. Los intentos van después del límite de salas nuevas por IP (5/min), igual que `POST /invite`, que usan las apps para validarlo al configurarse, así que adivinarlo por fuerza bruta no es práctico. No protege el acceso a los computadores (eso lo hacen el pairing y las firmas); protege el Worker y su cupo de TURN.
- **Límites contra abuso.** No hay cuentas, así que cualquiera puede crear su propia sala; sin límites, dos sockets propios en una sala convierten el Worker en un túnel de datos gratis para el atacante y pagado por quien lo hospeda. La señalización real son ~25 mensajes y ~15 KB por conexión, así que los topes no tocan el uso legítimo:

  | Límite | Valor | Al pasarlo |
  |---|---|---|
  | Conexiones a `/signal` por IP | 60/min (binding Rate Limiting) | 429 |
  | Salas nuevas (registro de un Mac) por IP | 5/min (binding Rate Limiting) | 429 |
  | Conexiones a una misma sala | 30/min | 429 |
  | Mensajes por socket | 200/min y 512 KB/min | `bye` `rate-limited`, cierre 4008 y ese rol queda fuera de la sala 60 s (429) |
  | Tamaño por tipo | `sdp` 16 KB, `ice` 2 KB, `join`/`bye` 1 KB | se descarta |

  Solo se reenvían `join`, `sdp`, `ice` y `bye`. Los contadores por sala viven en memoria del Durable Object: se pierden al hibernar, y no importa, porque un objeto hibernado no genera costo. Los bindings de Rate Limiting son opcionales en el código: un despliegue sin ellos sigue funcionando, solo sin los topes por IP.
- **Opcional en tu instancia:** Cloudflare Access delante de todo, con policy de solo tu email. Es una capa extra, no un reemplazo del pairing.
- **TURN con tope por Mac.** El Durable Object genera las credenciales (Cloudflare Realtime, TTL de 4 h, reutilizadas mientras les quede más de 1 h) con `customIdentifier = macId`, y las entrega por el WebSocket ya autenticado justo antes de reenviar el `join`. Antes de darlas consulta el relevo usado por ese Mac en el mes (GraphQL `callsTurnUsageAdaptiveGroups`, `egressBytes`, que es lo que se cobra; caché de 10 min). Pasado el tope (`TURN_MONTHLY_GB`, 20 por defecto) solo entrega STUN. Mientras haya credenciales vivas, una alarma revisa cada 15 min y, si se pasó, las revoca. Si no se puede leer el uso, no da TURN (falla cerrado). `turn` lo emite solo el DO: un cliente no puede reenviárselo al otro. Por relevo, el Mac limita el video a 3 Mbps. Las credenciales nunca están en el código de la PWA.
- Secretos con `wrangler secret` y nunca en el repo.
