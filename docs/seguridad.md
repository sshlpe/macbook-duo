# Seguridad

El Mac Host **da control total del Mac** a quien conecte, así que la seguridad no es opcional. El diseño es en capas: si una falla, las demás siguen protegiendo.

## Modelo de amenazas

| Amenaza | Capa que la frena |
|---|---|
| Un tercero encuentra la URL de la PWA o de `/signal` | No le sirve: para entrar a un Room necesita `macId` (128 bits aleatorios) más un token derivado de `roomSecret`, y aun así el Mac exige la firma de un dispositivo emparejado. En tu instancia, Access puede añadirse como capa extra. |
| Se filtra `roomSecret` | Permite hacer ruido en la señalización, pero **no da control**: sigue faltando la clave privada del dispositivo. Se regenera desde el menú del Host, lo que obliga a re-escanear el QR. |
| Se compromete la cuenta de Cloudflare o hay un bug en el Worker | **Pairing de dispositivo**: el Host solo acepta viewers cuya clave tiene registrada en su Keychain |
| Alguien intercepta el tráfico | WebRTC cifra siempre (DTLS-SRTP), y la señalización va por WSS |
| MITM en la señalización (por ejemplo, un Worker comprometido que cambia el SDP) | Se verifica el **fingerprint DTLS** dentro del handshake de pairing (ver abajo) |
| Una sesión queda abierta y olvidada | Timeout por inactividad, indicador visible en la barra de menú y "Desconectar" con un click |

## Pairing (una vez por dispositivo)

1. En el Mac Host: **"Emparejar dispositivo"** muestra un QR con `{url, macId, roomSecret, código de un solo uso}`, válido por 2 minutos. Al escanearlo con la cámara del iPhone se abre la PWA con esos datos en el fragmento `#` de la URL, que nunca llega al servidor.
2. La PWA genera un par de claves **WebCrypto ECDSA P-256 no extraíble** y lo guarda en IndexedDB.
3. La PWA envía `pair.register { deviceId, publicKey, code }` por el DataChannel `control`. El Host valida el código y guarda la clave pública en el Keychain.

## Autenticación en cada conexión

1. El Host envía `pair.challenge { nonce }`.
2. La PWA firma `nonce || fingerprint DTLS local || fingerprint DTLS remoto` y responde `pair.response`.
3. El Host verifica la firma con la clave registrada **y** que los fingerprints coincidan con los de su propia `RTCPeerConnection`. Esta comprobación es la que impide que un intermediario en la señalización se haga pasar por alguno de los extremos.
4. Hasta recibir `pair.ok`, el Host **no envía video ni procesa input**.

> Riesgo conocido: Safari puede borrar el almacenamiento de una web que no se usa durante mucho tiempo. En una PWA instalada en la pantalla de inicio ese riesgo es menor, pero si ocurre basta con volver a emparejar. El Mac permite revocar dispositivos desde su menú.

## Reglas del Host

- Solo **un viewer** a la vez.
- Notificación de macOS al iniciar cada sesión, con el nombre del dispositivo, y un ícono de la barra de menú que cambia de color mientras hay alguien conectado.
- Timeout configurable (por defecto 30 min sin input) y "Desconectar" desde la barra de menú.
- No se guarda nada del video ni del input. Los logs no incluyen el contenido de `text.insert` ni del portapapeles.
- Opcional: modo "solo ver", que no inyecta input.

## Cloudflare

- `/signal` exige `HMAC(roomSecret, macId || role || timestamp)` con una ventana de ±60 s. La clave HMAC es `signalKey = HKDF(roomSecret, "signal")`. El DO la recibe del Host en su primer registro (TOFU) y nunca ve `roomSecret`. Además hay rate limiting por IP en el Worker.
- **Opcional en tu instancia:** Cloudflare Access delante de todo, con policy de solo tu email. Es una capa extra, no un reemplazo del pairing.
- Las credenciales TURN son efímeras (TTL de 1 h) y las genera el Worker. Nunca se incluyen en el código de la PWA.
- Secretos con `wrangler secret` y nunca en el repo.
