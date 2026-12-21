#!/bin/sh
# Arma build.noindex/Tinybook.app a partir del build de SwiftPM y lo firma.
# Firma con el certificado "Tinybook" si existe (los permisos de macOS persisten entre builds);
# si no, firma ad-hoc y macOS volverá a pedir los permisos en cada build. Ver host-mac/README.md.
set -eu
cd "$(dirname "$0")/.."

IDENTITY="${DUO_SIGN_IDENTITY:-Tinybook}"
APP="build.noindex/Tinybook.app"
BIN=".build/release"

swift build -c release --product DuoHost
rm -rf "$APP" "build.noindex/MacBook Duo.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Frameworks" "$APP/Contents/Resources"
cp "$BIN/DuoHost" "$APP/Contents/MacOS/DuoHost"
ditto "$BIN/WebRTC.framework" "$APP/Contents/Frameworks/WebRTC.framework"
cp Resources/AppIcon.icns Resources/MenuIcon.png "$APP/Contents/Resources/"   # salen de design/icon/generar.sh

VERSION="${DUO_VERSION:-0.2.2}"
BUILD="$(git rev-list --count HEAD 2>/dev/null || echo 1)"
# De qué commit sale y si había cambios sin commit en host-mac/: make publish solo publica una app instalada que salió
# de un commit limpio que ya está en GitHub.
COMMIT="$(git rev-parse HEAD 2>/dev/null || echo "")"
DIRTY="$([ -z "$(git status --porcelain --untracked-files=no -- . 2>/dev/null)" ] && echo false || echo true)"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleIdentifier</key><string>io.github.sshlpe.tinybook</string>
  <key>CFBundleName</key><string>Tinybook</string>
  <key>CFBundleDisplayName</key><string>Tinybook</string>
  <key>CFBundleExecutable</key><string>DuoHost</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$BUILD</string>
  <key>TinybookCommit</key><string>$COMMIT</string>
  <key>TinybookDirty</key><string>$DIRTY</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST

# Sin -v: un certificado autofirmado sale como CSSMERR_TP_NOT_TRUSTED, pero firma igual. Se usa su hash
# para que no haya ambigüedad si hay más de uno con el mismo nombre.
HASH="$(security find-identity -p codesigning | grep "\"$IDENTITY\"" | head -1 | awk '{print $2}')"
if [ -n "$HASH" ]; then
  SIGN="$HASH"
elif [ "${DUO_REQUIRE_CERT:-0}" = 1 ]; then
  # Un release firmado ad-hoc haría perder Grabación de pantalla y Accesibilidad en cada actualización.
  echo "error: no existe el certificado \"$IDENTITY\" y este build lo exige (ver host-mac/README.md)." >&2
  exit 1
else
  SIGN="-"
  echo "aviso: no existe el certificado \"$IDENTITY\"; firmo ad-hoc (macOS pedirá los permisos de nuevo en cada build)."
fi
codesign --force --sign "$SIGN" --timestamp=none "$APP/Contents/Frameworks/WebRTC.framework"
codesign --force --sign "$SIGN" --timestamp=none --identifier io.github.sshlpe.tinybook "$APP"
codesign --verify --deep --strict "$APP"
echo "listo: $APP (firma: ${HASH:+$IDENTITY }$SIGN)"
