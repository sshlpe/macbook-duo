#!/bin/sh
# Regenera todos los íconos desde generar.py: los de la PWA (web/public), el de la app del Mac
# (host-mac/Resources/AppIcon.icns) y la silueta de la bandeja de Windows (host-win/cmd/tinybook/tray.png).
# Necesita Google Chrome (dibuja los SVG) e ImageMagick (brew install imagemagick).
set -eu
cd "$(dirname "$0")"
ROOT="$(cd ../.. && pwd)"
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
python3 generar.py "$T"
cp "$T/icon.svg" "$T/icon-maskable.svg" .   # quedan en el repo como referencia
render() {  # render <svg> <png de 1024>
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --headless=new --disable-gpu --hide-scrollbars \
    --default-background-color=00000000 --window-size=1024,1024 --screenshot="$2" "file://$T/$1" 2>/dev/null
}
render icon.svg "$T/icon.png"
render icon-maskable.svg "$T/maskable.png"
render icon-mac.svg "$T/mac.png"
render tray.svg "$T/tray.png"

P="$ROOT/web/public"
magick "$T/icon.png" -resize 180x180 -background "#ff6572" -alpha remove "$P/apple-touch-icon.png"
magick "$T/icon.png" -resize 180x180 "$P/icon-180.png"
magick "$T/icon.png" -resize 192x192 "$P/icon-192.png"
magick "$T/icon.png" -resize 512x512 "$P/icon-512.png"
magick "$T/maskable.png" -resize 512x512 "$P/icon-maskable-512.png"

# macOS: sombra suave bajo el cuadrado redondeado, como los íconos del sistema.
magick "$T/mac.png" \( +clone -background black -shadow 35x12+0+10 \) +swap -background none -layers merge +repage \
  -gravity center -crop 1024x1024+0+0 +repage "$T/mac-s.png"
mkdir -p "$T/AppIcon.iconset" "$ROOT/host-mac/Resources"
for s in 16 32 128 256 512; do
  magick "$T/mac-s.png" -resize ${s}x${s} "$T/AppIcon.iconset/icon_${s}x${s}.png"
  magick "$T/mac-s.png" -resize $((s*2))x$((s*2)) "$T/AppIcon.iconset/icon_${s}x${s}@2x.png"
done
iconutil -c icns "$T/AppIcon.iconset" -o "$ROOT/host-mac/Resources/AppIcon.icns"

# Windows: máscara blanca de 32 px; icons.go la tiñe con el color de cada estado.
magick "$T/tray.png" -trim +repage -resize 30x30 -background none -gravity center -extent 32x32 \
  "$ROOT/host-win/cmd/tinybook/tray.png"
# Barra de menú del Mac: la misma silueta en negro (imagen plantilla: macOS la pinta según el tema). 36 px = 18 pt @2x.
magick "$T/tray.png" -trim +repage -resize 34x34 -background none -gravity center -extent 36x36 \
  -channel RGB -evaluate set 0 +channel "$ROOT/host-mac/Resources/MenuIcon.png"
echo "listo: web/public, host-mac/Resources (AppIcon.icns, MenuIcon.png), host-win/cmd/tinybook/tray.png"
