#!/bin/sh
# make install: lo que se instala en este Mac tiene que ser más nuevo que lo publicado. Así la prueba siempre
# es aquí primero, y una build local nunca comparte número con un release (el actualizador solo compara versiones).
set -eu
cd "$(dirname "$0")/.."
VERSION="${DUO_VERSION:?falta DUO_VERSION}"
LATEST="$(./scripts/published.sh 2>/dev/null || true)"
if [ -z "$LATEST" ]; then
  echo "aviso: no pude leer los releases de GitHub; sigo sin comprobar la versión." >&2
  exit 0
fi
TOP="$(printf '%s\n%s\n' "$VERSION" "$LATEST" | sort -t. -k1,1n -k2,2n -k3,3n -k4,4n | tail -1)"
if [ "$VERSION" = "$LATEST" ] || [ "$TOP" != "$VERSION" ]; then
  echo "error: DUO_VERSION=$VERSION no es mayor que la última publicada ($LATEST)." >&2
  echo "       Sube DUO_VERSION en host-mac/Makefile: este Mac va siempre adelante de lo publicado." >&2
  exit 1
fi
