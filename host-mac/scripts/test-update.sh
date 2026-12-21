#!/bin/sh
# Prueba del actualizador de punta a punta, sin publicar nada: arma un DMG <versión>.1, lo sirve en 127.0.0.1 con un
# JSON con la forma de /releases (uno de Windows y uno de Mac, para comprobar que elige el suyo) y reabre la app
# instalada apuntando ahí (DUO_UPDATE_API). Tú haces los clics: menú → Buscar actualizaciones… → Actualizar, o desde
# el teléfono conectado. Al terminar, `make install` vuelve a la versión normal.
set -eu
cd "$(dirname "$0")/.."

NEXT="${DUO_VERSION:-0.2.2}.1"
APP="$HOME/Applications/Tinybook.app"
[ -d "$APP" ] || APP="/Applications/Tinybook.app"
[ -d "$APP" ] || { echo "error: no encuentro Tinybook.app en ~/Applications ni en /Applications (make install)" >&2; exit 1; }
BEFORE="$(defaults read "$APP/Contents/Info" CFBundleShortVersionString)"

DIR="$(mktemp -d)"
# release.sh empaqueta una app ya armada: aquí se arma una versión de prueba aparte, sin tocar la instalada.
DUO_REQUIRE_CERT=1 DUO_VERSION="$NEXT" ./scripts/bundle.sh >/dev/null
./scripts/release.sh build.noindex/Tinybook.app >/dev/null
mv "dist/Tinybook-$NEXT.dmg" "$DIR/"
SIZE="$(stat -f%z "$DIR/Tinybook-$NEXT.dmg")"
cat > "$DIR/latest.json" <<JSON
[{"tag_name": "win-v99.0.0", "html_url": "https://github.com/sshlpe/macbook-duo/releases", "body": "Windows: no debe elegirse.",
  "assets": [{"name": "Tinybook.exe", "size": 1, "browser_download_url": "http://127.0.0.1:8799/nada.exe"}]},
 {"tag_name": "mac-v$NEXT", "html_url": "https://github.com/sshlpe/macbook-duo/releases",
  "body": "Versión de prueba local (make test-update).\n\n---\n\nInstrucciones que no deben verse en el diálogo.",
  "assets": [{"name": "Tinybook-$NEXT.dmg", "size": $SIZE, "browser_download_url": "http://127.0.0.1:8799/Tinybook-$NEXT.dmg"}]}]
JSON
python3 -m http.server 8799 --bind 127.0.0.1 --directory "$DIR" >/dev/null 2>&1 &
SRV=$!
trap 'kill $SRV 2>/dev/null; rm -rf "$DIR"' EXIT INT TERM

osascript -e 'tell application id "io.github.sshlpe.tinybook" to quit' 2>/dev/null || true
sleep 1
open --env DUO_UPDATE_API=http://127.0.0.1:8799/latest.json "$APP"
echo "Tinybook $BEFORE abierto contra el release de prueba $NEXT."
echo "En el menú de Tinybook: Buscar actualizaciones… → Actualizar, o conéctate desde el teléfono. (Ctrl-C para cancelar)"

for _ in $(seq 1 300); do
  sleep 1
  NOW="$(defaults read "$APP/Contents/Info" CFBundleShortVersionString 2>/dev/null || echo ?)"
  if [ "$NOW" = "$NEXT" ]; then
    sleep 2
    pgrep -f "$APP/Contents/MacOS/DuoHost" >/dev/null && RUN="y se reabrió" || RUN="pero NO está corriendo"
    echo "ok: $APP pasó de $BEFORE a $NOW $RUN."
    echo "Revisa que los permisos sigan concedidos (menú → Permisos) y luego: make install"
    exit 0
  fi
done
echo "error: después de 5 minutos sigue en $BEFORE. Revisa ~/Library/Logs/Tinybook o el aviso de la app." >&2
exit 1
