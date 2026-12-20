#!/bin/sh
# Arma dist/Tinybook-<versión>.dmg para descargar desde GitHub Releases, sin Developer ID ni notarización.
# La app va firmada con el certificado autofirmado (obligatorio): así los permisos de macOS sobreviven a las
# actualizaciones. Quien la descarga la abre una vez con Ajustes → Privacidad y seguridad → "Abrir de todas formas".
set -eu
cd "$(dirname "$0")/.."

VERSION="${DUO_VERSION:-0.1.0}"
APP="build.noindex/MacBook Duo.app"
DMG="dist/Tinybook-$VERSION.dmg"
STAGE="build.noindex/dmg"

DUO_REQUIRE_CERT=1 DUO_VERSION="$VERSION" ./scripts/bundle.sh

rm -rf "$STAGE" && mkdir -p "$STAGE" dist
ditto "$APP" "$STAGE/$(basename "$APP")"
ln -s /Applications "$STAGE/Aplicaciones"
rm -f "$DMG"
hdiutil create -quiet -volname "Tinybook $VERSION" -srcfolder "$STAGE" -fs HFS+ -format UDZO -ov "$DMG"
rm -rf "$STAGE"

# Comprobación: la app dentro del DMG conserva la firma completa.
MNT="$(mktemp -d)"
hdiutil attach -quiet -nobrowse -readonly -mountpoint "$MNT" "$DMG"
codesign --verify --deep --strict "$MNT/$(basename "$APP")" && STATUS=ok || STATUS=falla
hdiutil detach -quiet "$MNT"; rmdir "$MNT"
[ "$STATUS" = ok ] || { echo "error: la firma de la app dentro del DMG no verifica" >&2; exit 1; }

echo "listo: $DMG ($(du -h "$DMG" | cut -f1 | tr -d ' '), sha256 $(shasum -a 256 "$DMG" | cut -c1-16)…)"
echo "para publicarlo: make publish DUO_VERSION=$VERSION"
