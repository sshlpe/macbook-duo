#!/bin/sh
# Arma dist/Tinybook-<versión>.dmg con la app INSTALADA en este Mac (no compila): lo que se publica es
# exactamente lo que se probó aquí. Sin Developer ID ni notarización; firmada con el certificado propio.
# Quien la descarga la abre una vez con Ajustes → Privacidad y seguridad → "Abrir de todas formas".
#   scripts/release.sh [ruta de Tinybook.app]   (por defecto ~/Applications o /Applications)
set -eu
cd "$(dirname "$0")/.."

APP="${1:-}"
if [ -z "$APP" ]; then
  for a in "$HOME/Applications/Tinybook.app" "/Applications/Tinybook.app"; do [ -d "$a" ] && { APP="$a"; break; }; done
fi
[ -n "$APP" ] && [ -d "$APP" ] || { echo "error: no hay Tinybook.app instalada (make install)" >&2; exit 1; }
PLIST="$APP/Contents/Info.plist"
VERSION="$(plutil -extract CFBundleShortVersionString raw "$PLIST")"
DMG="dist/Tinybook-$VERSION.dmg"
STAGE="build.noindex/dmg"

# Firmada con el certificado (no ad-hoc): si no, macOS olvidaría los permisos en cada actualización.
codesign --verify --deep --strict "$APP"
codesign -d -r- "$APP" 2>&1 | grep -q 'certificate leaf' || { echo "error: $APP no está firmada con el certificado Tinybook" >&2; exit 1; }

rm -rf "$STAGE" && mkdir -p "$STAGE" dist
ditto "$APP" "$STAGE/Tinybook.app"
ln -s /Applications "$STAGE/Aplicaciones"
rm -f "$DMG"
hdiutil create -quiet -volname "Tinybook $VERSION" -srcfolder "$STAGE" -fs HFS+ -format UDZO -ov "$DMG"
rm -rf "$STAGE"

# Comprobación: la app dentro del DMG es la misma (mismo cdhash) y conserva la firma.
MNT="$(mktemp -d)"
hdiutil attach -quiet -nobrowse -readonly -mountpoint "$MNT" "$DMG"
cdhash() { codesign -dvvv "$1" 2>&1 | sed -n 's/^CDHash=//p'; }
if codesign --verify --deep --strict "$MNT/Tinybook.app" && [ "$(cdhash "$MNT/Tinybook.app")" = "$(cdhash "$APP")" ]; then STATUS=ok; else STATUS=falla; fi
hdiutil detach -quiet "$MNT"; rmdir "$MNT"
[ "$STATUS" = ok ] || { echo "error: la app dentro del DMG no es la instalada o su firma no verifica" >&2; exit 1; }

echo "listo: $DMG (la app instalada: $VERSION build $(plutil -extract CFBundleVersion raw "$PLIST"), sha256 $(shasum -a 256 "$DMG" | cut -c1-16)…)"
