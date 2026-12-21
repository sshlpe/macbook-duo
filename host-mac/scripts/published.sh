#!/bin/sh
# Imprime la versión de Mac más nueva publicada en GitHub (tags mac-v<versión>, o v<versión> de antes), o nada.
# La usan make install (este Mac nunca queda atrás de lo publicado) y make publish (nunca se publica hacia atrás).
set -eu
REPO="sshlpe/macbook-duo"
if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
  TAGS="$(gh api "repos/$REPO/releases?per_page=100" -q '.[] | select(.draft | not) | .tag_name')"
else
  TAGS="$(curl -fsS "https://api.github.com/repos/$REPO/releases?per_page=100" | grep -o '"tag_name": *"[^"]*"' | sed 's/.*"\([^"]*\)"$/\1/')"
fi
printf '%s\n' "$TAGS" | sed -n 's/^\(mac-\)\{0,1\}v\([0-9][0-9.]*\)$/\2/p' | sort -t. -k1,1n -k2,2n -k3,3n -k4,4n | tail -1
