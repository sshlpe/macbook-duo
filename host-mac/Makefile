.PHONY: build app run install release publish latency clean
DUO_VERSION ?= 0.1.0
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
# Sube el DMG como release v<versión> (necesita gh con sesión iniciada)
# Siempre rearma el DMG: uno viejo en dist/ podría ser de otro commit o de otra firma.
publish: release
	gh release create v$(DUO_VERSION) dist/Tinybook-$(DUO_VERSION).dmg --title "Tinybook $(DUO_VERSION)" --notes-file ../docs/instalar-mac.md
# Emisor del spike de latencia (spikes/README.md §3b)
latency:
	swift run -c release DuoLatency $(ARGS)
clean:
	rm -rf .build build.noindex
