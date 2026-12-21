#!/bin/sh
# make publish NOTES="…": publica como release mac-v<versión> la app INSTALADA en este Mac, la que se probó aquí.
# No compila. Exige que esa app haya salido de un commit limpio que ya está en GitHub, que su versión sea mayor
# que la última publicada y que no exista ya. Después sube la versión por defecto (Makefile y scripts) y hace
# commit de eso, para que la próxima build local no comparta número con lo publicado.
set -eu
cd "$(dirname "$0")/.."
fail() { echo "error: $*" >&2; exit 1; }

[ -n "${NOTES:-}" ] || fail 'falta NOTES="qué trae esta versión" (lo ve quien actualiza)'
APP="${DUO_APP:-}"   # DUO_APP: solo para probar este script con otra app
[ -n "$APP" ] || for a in "$HOME/Applications/Tinybook.app" "/Applications/Tinybook.app"; do [ -d "$a" ] && { APP="$a"; break; }; done
[ -n "$APP" ] || fail "no hay Tinybook.app instalada: make install y pruébala primero"
PLIST="$APP/Contents/Info.plist"
get() { plutil -extract "$1" raw "$PLIST" 2>/dev/null || true; }
VERSION="$(get CFBundleShortVersionString)"; BUILD="$(get CFBundleVersion)"
COMMIT="$(get TinybookCommit)"; DIRTY="$(get TinybookDirty)"

[ -n "$COMMIT" ] || fail "la app instalada ($VERSION build $BUILD) no dice de qué commit salió: make install con este Makefile"
[ "$DIRTY" = false ] || fail "la app instalada se compiló con cambios sin commit en host-mac/: commit, make install y pruébala"
git fetch -q origin
git merge-base --is-ancestor "$COMMIT" origin/main 2>/dev/null || fail "el commit de la app instalada ($COMMIT) no está en GitHub: git push"
gh release view "mac-v$VERSION" >/dev/null 2>&1 && fail "mac-v$VERSION ya existe: sube DUO_VERSION, make install y pruébala"
LATEST="$(./scripts/published.sh)"
if [ -n "$LATEST" ]; then
  TOP="$(printf '%s\n%s\n' "$VERSION" "$LATEST" | sort -t. -k1,1n -k2,2n -k3,3n -k4,4n | tail -1)"
  [ "$TOP" = "$VERSION" ] && [ "$VERSION" != "$LATEST" ] || fail "$VERSION no es mayor que la última publicada ($LATEST)"
fi

echo "publicando la app instalada: Tinybook $VERSION build $BUILD (commit ${COMMIT%"${COMMIT#???????}"})"
./scripts/release.sh "$APP"
printf '%s\n\n---\n\n' "$NOTES" | cat - ../docs/instalar-mac.md > "dist/notes-$VERSION.md"
# Es el "latest" del repo: los de Windows (win-v) van con --latest=false, así el enlace del README apunta al Mac.
gh release create "mac-v$VERSION" "dist/Tinybook-$VERSION.dmg" --target "$COMMIT" --latest \
  --title "Tinybook para Mac $VERSION" --notes-file "dist/notes-$VERSION.md"

# Siguiente versión de desarrollo: último número + 1.
NEXT="$(echo "$VERSION" | awk -F. -v OFS=. '{ $NF = $NF + 1; print }')"
sed -i '' "s/^DUO_VERSION ?= .*/DUO_VERSION ?= $NEXT/" Makefile
sed -i '' "s/DUO_VERSION:-[0-9.]*}/DUO_VERSION:-$NEXT}/" scripts/bundle.sh scripts/test-update.sh
git add Makefile scripts/bundle.sh scripts/test-update.sh
git commit -q -m "Mac: $NEXT por defecto tras publicar $VERSION" -m "Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
echo "publicada mac-v$VERSION. DUO_VERSION pasa a $NEXT (commit hecho; falta git push)."
