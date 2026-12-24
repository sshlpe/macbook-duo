.PHONY: build app run install check-ahead release publish test-update latency clean
DUO_VERSION ?= 0.2.4
export DUO_VERSION
build:
	swift build -c release
# La app de barra de menú, firmada, en build.noindex/Tinybook.app
app:
	./scripts/bundle.sh
# Corre la app con logs en la terminal (DUO_SERVER=http://127.0.0.1:8787 para el Worker local)
run: app
	"build.noindex/Tinybook.app/Contents/MacOS/DuoHost"
# Instala en este Mac, siempre antes de publicar: la prueba es aquí. Se niega si DUO_VERSION no es mayor que la
# última publicada (este Mac nunca queda atrás de lo publicado).
install: check-ahead app
	-osascript -e 'tell application id "io.github.sshlpe.tinybook" to quit' 2>/dev/null
	-osascript -e 'tell application id "dev.macbookduo.host" to quit' 2>/dev/null; sleep 1
	mkdir -p ~/Applications && rm -rf ~/Applications/"Tinybook.app" ~/Applications/"MacBook Duo.app"
	ditto "build.noindex/Tinybook.app" ~/Applications/"Tinybook.app"
	open ~/Applications/"Tinybook.app"
check-ahead:
	./scripts/check-ahead.sh
# DMG con la app instalada (no compila): dist/Tinybook-<versión>.dmg. Sirve para revisar antes de publicar.
release:
	./scripts/release.sh
# Publica la app INSTALADA como release mac-v<versión> (scripts/publish.sh): no compila, así se sube exactamente lo
# que se probó aquí. Exige NOTES="…" (las novedades: el actualizador muestra lo que va antes de ---), que la app
# haya salido de un commit limpio que ya está en GitHub y una versión mayor que la publicada. Después sube
# DUO_VERSION y hace commit.
publish:
	./scripts/publish.sh   # NOTES llega por el entorno (make exporta las variables de la línea de comandos)
# Prueba el actualizador sin publicar: sirve un DMG $(DUO_VERSION).1 local y reabre la app instalada contra él
test-update:
	./scripts/test-update.sh
# Emisor del spike de latencia (spikes/README.md §3b)
latency:
	swift run -c release DuoLatency $(ARGS)
clean:
	rm -rf .build build.noindex
