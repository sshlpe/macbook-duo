// Tinybook para Windows: el host que transmite la pantalla del PC a la PWA y recibe su input.
// Habla el mismo protocolo que el host del Mac (docs/protocolo.md) contra el mismo Worker.
//
// Servidor: -server, o DUO_SERVER, o el guardado, o el que viene compilado (defaultServer, por -ldflags).
package main

import (
	"flag"
	"net/url"
	"os"
	"path/filepath"
	"time"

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

func main() {
	serverFlag := flag.String("server", "", "URL del Worker (https://…workers.dev)")
	pair := flag.Bool("pair", false, "abrir la página de emparejamiento al arrancar")
	selftest := flag.Bool("selftest", false, "probar captura y encoder, escribir el resultado en el log y salir")
	updated := flag.String("updated", "", "uso interno: la versión que se acaba de instalar")
	restarted := flag.Bool("restarted", false, "uso interno: reinicio tras cambiar el servidor")
	flag.Parse()
	if special() { // modo VPS
		return
	}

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
	var server *url.URL
	if raw == "" {
		// Primera vez (el .exe público no trae servidor): se pide en una ventana. Va antes del candado de una
		// sola instancia, para que si se cierra la ventana y se vuelve a abrir el .exe, salga otra.
		logx.Printf("sin servidor configurado: se pide en una ventana")
		choice, err := host.AskServer("", "", platform.OpenWindow, 15*time.Minute)
		if err != nil {
			fatal("Tinybook necesita la URL de tu servidor para funcionar (%v). Vuelve a abrirlo para escribirla.", err)
		}
		server = choice.URL
		_ = st.SetInvite(choice.Invite)
	} else if server, err = host.ParseServer(raw); err != nil {
		fatal("Servidor: %v", err)
	}
	if inv := os.Getenv("DUO_INVITE"); inv != "" { // desarrollo
		_ = st.SetInvite(inv)
	}
	if server.String() != st.Server() && (raw == "" || *serverFlag != "") {
		_ = st.SetServer(server.String())
		logx.Printf("servidor guardado: %s", server)
	}

	// Recién actualizado o reiniciado: la instancia vieja todavía se está cerrando; se la espera.
	if !singleInstance(*updated != "" || *restarted) {
		logx.Printf("ya hay otro Tinybook corriendo")
		return
	}

	c := host.NewController(server, st)
	c.Version = version
	c.Updater = makeUpdater()
	go c.Loop.Run()
	c.Start()
	firstRun := len(st.Devices()) == 0
	run(c, *pair || firstRun, filepath.Clean(logx.Path()))
}
