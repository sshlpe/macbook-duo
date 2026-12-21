.PHONY: windows release publish check-pushed test clean
VERSION ?= 0.1.5
# Sin SERVER, el .exe pregunta la URL del Worker la primera vez (así salen los releases públicos).
# Para una copia de prueba propia: make windows SERVER=https://…workers.dev
SERVER ?=
LDFLAGS = -s -w -H windowsgui -X main.version=$(VERSION) -X main.defaultServer=$(SERVER)

# El .exe para Windows (x64), compilado desde el Mac sin toolchain de C: dist/Tinybook.exe
windows:
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/Tinybook.exe ./cmd/tinybook

# El .exe más su firma de actualización (dist/Tinybook.exe.sig). Necesita la clave privada
# (~/Library/Application Support/Tinybook/win-update.key, o TINYBOOK_WIN_KEY): ver cmd/signrelease.
# Siempre recompila: un exe viejo en dist/ podría ser de otra versión.
release: SERVER =
release: windows
	go run ./cmd/signrelease -version $(VERSION) dist/Tinybook.exe

# Publica el release "win-v<versión>" en GitHub (necesita gh con sesión iniciada).
# --latest=false: el "latest" del repo es siempre el del Mac, que es lo que lee su actualizador.
# NOTES: las novedades de esta versión (lo que muestra el diálogo de actualización). Después de --- va la guía.
NOTES ?= Primera versión de prueba para Windows.
publish: check-pushed release
	{ printf '%s\n\n---\n\n' "$(NOTES)"; cat ../docs/instalar-windows.md; } > dist/notes.md
	gh release create win-v$(VERSION) dist/Tinybook.exe dist/Tinybook.exe.sig --target $$(git rev-parse HEAD) --latest=false \
		--title "Tinybook para Windows $(VERSION)" --notes-file dist/notes.md

# Pruebas en el Mac (necesitan brew install openh264 y ffmpeg): encoder real, sesión completa contra un viewer en Go.
test:
	go test -race ./...

clean:
	rm -rf dist

# El release se crea con --target el commit compilado, que tiene que estar en GitHub; si no, gh etiqueta otro.
check-pushed:
	@[ -z "$$(git status --porcelain --untracked-files=no)" ] || { echo 'error: hay cambios sin commitear; el release tiene que salir de un commit' >&2; exit 1; }
	@git fetch -q origin && [ "$$(git rev-parse HEAD)" = "$$(git rev-parse origin/main)" ] || { echo 'error: HEAD no está igual en GitHub (git push primero)' >&2; exit 1; }
