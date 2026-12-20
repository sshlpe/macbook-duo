.PHONY: windows test clean
VERSION ?= 0.1.0
SERVER ?= https://macbook-duo.seba98-lepe.workers.dev
LDFLAGS = -s -w -H windowsgui -X main.version=$(VERSION) -X main.defaultServer=$(SERVER)

# El .exe para Windows (x64), compilado desde el Mac sin toolchain de C: dist/Tinybook.exe
windows:
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/Tinybook.exe ./cmd/tinybook

# Pruebas en el Mac (necesitan brew install openh264 y ffmpeg): encoder real, sesión completa contra un viewer en Go.
test:
	go test -race ./...

clean:
	rm -rf dist
