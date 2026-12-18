.PHONY: build app run install latency clean
build:
	swift build -c release
# La app de barra de menú, firmada, en build.noindex/MacBook Duo.app
app:
	./scripts/bundle.sh
# Corre la app con logs en la terminal (DUO_SERVER=http://127.0.0.1:8787 para el Worker local)
run: app
	"build.noindex/MacBook Duo.app/Contents/MacOS/DuoHost"
install: app
	-osascript -e 'tell application id "dev.macbookduo.host" to quit' 2>/dev/null; sleep 1
	mkdir -p ~/Applications && rm -rf ~/Applications/"MacBook Duo.app" && ditto "build.noindex/MacBook Duo.app" ~/Applications/"MacBook Duo.app"
	open ~/Applications/"MacBook Duo.app"
# Emisor del spike de latencia (spikes/README.md §3b)
latency:
	swift run -c release DuoLatency $(ARGS)
clean:
	rm -rf .build build.noindex
