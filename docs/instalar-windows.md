# Tinybook en Windows (versión de prueba)

> **La forma fácil:** quien te invitó te manda un enlace a la página `/descargar` de su servidor, que trae estos mismos pasos y el texto para pegar con el código ya incluido.

1. **Descarga `Tinybook.exe`** desde [los releases de GitHub](https://github.com/sshlpe/macbook-duo/releases) (el más nuevo que diga *Tinybook para Windows*) y déjalo en una carpeta fija (por ejemplo `Documentos\Tinybook`). No necesita instalación.
2. **Ábrelo.** Windows va a mostrar "Windows protegió tu PC" porque la app no está firmada: **Más información → Ejecutar de todas formas**. Si el antivirus lo bloquea, agrégalo como excepción: la app captura la pantalla y mueve el mouse, que es justo lo que miran los antivirus.
3. La primera vez descarga el códec de video (openh264, ~1 MB, del sitio de Cisco) y **abre una ventana que pide la URL del servidor y el código de invitación**: pega los que te pasaron (la URL termina en `workers.dev`) y dale *Guardar*. Se guardan y no se vuelven a pedir.
4. Enseguida se abre **otra ventana con un código QR**.
5. **En el teléfono:** abre la app web en la misma URL del servidor, instálala en la pantalla de inicio y, **desde la app instalada**, escanea el QR (o copia el enlace que está debajo del QR). El código vence en 2 minutos; si vence, pide uno nuevo desde el ícono.
6. Listo: el ícono de Tinybook (dos paneles) queda en la bandeja, junto al reloj. **Gris** significa que está listo, **naranja** que hay un teléfono conectado y **rojo** que no hay conexión con el servidor.

Desde el ícono se puede: emparejar otro teléfono, desconectar, cambiar el servidor (hay que volver a emparejar los teléfonos), elegir si arranca con Windows (viene activado), abrir el registro y, en *Dispositivos*, ver los teléfonos emparejados con su última conexión y olvidar uno o todos.

**Actualizaciones:** Tinybook revisa una vez al día y pregunta antes de actualizar (nunca con el teléfono conectado). También se puede revisar desde el ícono → *Buscar actualizaciones*. Para que pueda reemplazarse solo, el .exe tiene que estar en una carpeta tuya, como `Documentos\Tinybook`, no en `Archivos de programa`.

## Modo VPS (opcional)

Para equipos sin monitor a los que se entra por Escritorio remoto (Windows App). Sin él, al cerrar Escritorio remoto el equipo queda sin pantalla que mostrar.

1. Con el teléfono ya emparejado: ícono → **Activar el modo VPS…** y elige si bloquear el equipo al cerrar Escritorio remoto y a los 5 minutos sin uso (recomendado; tus programas siguen funcionando). Las dos opciones se cambian después en el ícono. Pide permiso de administrador.
2. Cierra Escritorio remoto normalmente. En el teléfono aparece la pantalla de bloqueo: **Desbloquear** (o **Más → Ctrl+Alt+Supr** y escribe la contraseña). También sirve después de reiniciar.

Tinybook queda como servicio de Windows, en `C:\Program Files\Tinybook`. **Los teléfonos emparejados pueden ver y controlar el equipo siempre**, también antes de iniciar sesión: si pierdes uno, ícono → **Olvidar un teléfono…**. Para emparejar otro hay que desactivar el modo, emparejarlo y activarlo de nuevo.

**Si el antivirus borra Tinybook:** abre **Reparar Tinybook** en el escritorio y acepta el permiso de administrador. Baja la misma versión que tenías, comprueba que sea idéntica y enciende el servicio. Tus teléfonos siguen emparejados. Si Windows Defender la vuelve a bloquear, te pregunta si permitir solo ese archivo. Como Tinybook no está funcionando, ábrelo con Escritorio remoto.

## Si algo falla

- **Mándame el registro:** ícono → *Abrir el registro (log)*. Está en `%AppData%\Tinybook\host.log`.
- **Autoprueba de video:** abre una terminal en la carpeta del .exe y corre `Tinybook.exe -selftest`. Prueba los monitores, la captura y el encoder, y muestra el resultado (también queda en el registro).

## Qué funciona y qué no (todavía)

| Funciona | No todavía |
|---|---|
| Ver la pantalla (cualquier monitor; "A la medida" muestra el principal escalado al teléfono) | Pantalla virtual del tamaño del teléfono (en Windows necesita un driver) |
| Trackpad, clics, arrastre y scroll | Gestos con inercia "real" (el scroll va como rueda fina) |
| Teclado, texto con tildes y emoji, atajos (⌘ funciona como Ctrl) | Sonido del PC en el teléfono |
| Portapapeles en los dos sentidos | Enviar archivos del teléfono al PC |
| Cursor dibujado en el teléfono | La prueba de latencia (solo mide la red) |

Atajos del Mac traducidos: ⌘⇥ → Alt+Tab · ⌘Q → Alt+F4 · ⌘Espacio → buscar · ⌘⇧4 / ⌘⇧5 → Recortes · ⌃↑ → Vista de tareas · ⌃← / ⌃→ → cambiar de escritorio · ⌃⌘Q → bloquear · ⌘[ / ⌘] → atrás y adelante.

Límite de Windows (salvo en el modo VPS): si la ventana en primer plano es de administrador, o aparece el aviso de UAC, el teléfono puede verla pero no controlarla.
