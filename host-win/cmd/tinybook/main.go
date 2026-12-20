// Tinybook para Windows: el host que transmite la pantalla del PC a la PWA y recibe su input.
// Habla el mismo protocolo que el host del Mac (docs/protocolo.md) contra el mismo Worker.
//
// Servidor: -server, o DUO_SERVER, o el guardado, o el que viene compilado (defaultServer, por -ldflags).
package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/sshlpe/macbook-duo/host-win/internal/h264"
	"github.com/sshlpe/macbook-duo/host-win/internal/host"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/store"
	"github.com/sshlpe/macbook-duo/host-win/internal/update"
)

// defaultServer se fija al compilar: -ldflags "-X main.defaultServer=https://…workers.dev".
var defaultServer = ""

// version se fija al compilar.
var version = "dev"

func parseServer(raw string) (*url.URL, error) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	if s == "" {
		return nil, fmt.Errorf("falta la URL del servidor")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("URL inválida: %q", raw)
	}
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"
	if u.Scheme != "https" && !local {
		return nil, fmt.Errorf("el servidor tiene que ser https: %q", raw)
	}
	return u, nil
}

func main() {
	serverFlag := flag.String("server", "", "URL del Worker (https://…workers.dev)")
	pair := flag.Bool("pair", false, "abrir la página de emparejamiento al arrancar")
	selftest := flag.Bool("selftest", false, "probar captura y encoder, escribir el resultado en el log y salir")
	updated := flag.String("updated", "", "uso interno: la versión que se acaba de instalar")
	flag.Parse()

	dataDir := store.Dir()
	if err := logx.Init(dataDir, consoleLog()); err != nil {
		fatal("no se pudo abrir el log: %v", err)
	}
	logx.Printf("Tinybook %s arrancando (%s)", version, platformName())
	if *updated != "" {
		logx.Printf("actualización: instalada %s", *updated)
	}
	if exe, err := os.Executable(); err == nil {
		go update.Cleanup(exe) // el .old de una actualización anterior
	}
	if err := platform.Init(); err != nil {
		fatal("%v", err)
	}

	lib, err := platform.OpenH264Path(dataDir)
	if err == nil {
		err = h264.Load(lib)
	}
	if err != nil {
		fatal("No se pudo preparar el encoder de video (openh264): %v\n\nRevisa la conexión a internet y vuelve a abrir Tinybook.", err)
	}

	if *selftest {
		ok, report := host.SelfTest()
		logx.Printf("autoprueba: %s", report)
		showResult(ok, report)
		return
	}

	// Recién actualizado: la versión vieja todavía se está cerrando; se la espera.
	if !singleInstance(*updated != "") {
		logx.Printf("ya hay otro Tinybook corriendo")
		return
	}

	st, err := store.Open()
	if err != nil {
		fatal("%v", err)
	}
	raw := *serverFlag
	for _, cand := range []string{os.Getenv("DUO_SERVER"), st.Server(), defaultServer} {
		if raw == "" {
			raw = cand
		}
	}
	server, err := parseServer(raw)
	if err != nil {
		fatal("Servidor: %v", err)
	}
	if *serverFlag != "" {
		_ = st.SetServer(server.String())
	}

	c := host.NewController(server, st)
	go c.Loop.Run()
	c.Start()
	firstRun := len(st.Devices()) == 0
	run(c, *pair || firstRun, filepath.Clean(logx.Path()))
}
