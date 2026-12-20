.PHONY: build app run install release publish check-notes check-pushed test-update latency clean
DUO_VERSION ?= 0.2.2
export DUO_VERSION
build:
	swift build -c release
# La app de barra de menú, firmada, en build.noindex/Tinybook.app
app:
	./scripts/bundle.sh
# Corre la app con logs en la terminal (DUO_SERVER=http://127.0.0.1:8787 para el Worker local)
run: app
	"build.noindex/Tinybook.app/Contents/MacOS/DuoHost"
install: app
	-osascript -e 'tell application id "io.github.sshlpe.tinybook" to quit' 2>/dev/null
	-osascript -e 'tell application id "dev.macbookduo.host" to quit' 2>/dev/null; sleep 1
	mkdir -p ~/Applications && rm -rf ~/Applications/"Tinybook.app" ~/Applications/"MacBook Duo.app"
	ditto "build.noindex/Tinybook.app" ~/Applications/"Tinybook.app"
	open ~/Applications/"Tinybook.app"
# DMG para GitHub Releases, firmado con el certificado propio (sin Developer ID): dist/Tinybook-<versión>.dmg
release:
	./scripts/release.sh
# Sube el DMG como release mac-v<versión> (necesita gh con sesión iniciada). Es el "latest" del repo: los de Windows
# (win-v) se publican con --latest=false, así el enlace de descarga del README apunta al Mac.
# Siempre rearma el DMG: uno viejo en dist/ podría ser de otro commit o de otra firma.
# NOTES="…" son las novedades: el actualizador de la app muestra solo lo que va antes de la línea ---.
publish: check-notes check-pushed release
	printf '%s\n\n---\n\n' "$(NOTES)" | cat - ../docs/instalar-mac.md > dist/notes-$(DUO_VERSION).md
	gh release create mac-v$(DUO_VERSION) dist/Tinybook-$(DUO_VERSION).dmg --target $$(git rev-parse HEAD) --latest --title "Tinybook para Mac $(DUO_VERSION)" --notes-file dist/notes-$(DUO_VERSION).md
check-notes:
	@[ -n "$(NOTES)" ] || { echo 'error: falta NOTES="qué trae esta versión" (lo ve quien actualiza)' >&2; exit 1; }
# Prueba el actualizador sin publicar: sirve un DMG $(DUO_VERSION).1 local y reabre la app instalada contra él
test-update:
	./scripts/test-update.sh
# Emisor del spike de latencia (spikes/README.md §3b)
latency:
	swift run -c release DuoLatency $(ARGS)
clean:
	rm -rf .build build.noindex

# El release se crea con --target el commit compilado, que tiene que estar en GitHub; si no, gh etiqueta otro.
check-pushed:
	@[ -z "$$(git status --porcelain --untracked-files=no)" ] || { echo 'error: hay cambios sin commitear; el release tiene que salir de un commit' >&2; exit 1; }
	@git fetch -q origin && [ "$$(git rev-parse HEAD)" = "$$(git rev-parse origin/main)" ] || { echo 'error: HEAD no está igual en GitHub (git push primero)' >&2; exit 1; }
