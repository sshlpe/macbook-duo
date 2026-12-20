package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/update"
)

// updater: revisa una vez al día (y desde el menú), pregunta y actualiza. Nunca pregunta solo con una sesión
// abierta: en ese caso la versión nueva queda ofrecida en el menú.
type updater struct {
	item      *systray.MenuItem
	session   func() string // teléfono conectado ("" si no hay)
	mu        sync.Mutex
	busy      bool
	available *update.Release
}

const checkEvery = 24 * time.Hour

func newUpdater(item *systray.MenuItem, session func() string) *updater {
	u := &updater{item: item, session: session}
	if version == "dev" {
		item.SetTitle("Actualizaciones: copia de desarrollo")
		item.Disable()
		return u
	}
	go func() {
		time.Sleep(20 * time.Second)
		for {
			u.check(false)
			time.Sleep(checkEvery)
		}
	}()
	go func() {
		for range item.ClickedCh {
			u.mu.Lock()
			r := u.available
			u.mu.Unlock()
			if r != nil {
				u.prompt(r, true)
			} else {
				u.check(true)
			}
		}
	}()
	return u
}

func (u *updater) setBusy(b bool, title string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if b && u.busy {
		return false
	}
	u.busy = b
	if title != "" {
		u.item.SetTitle(title)
	}
	return true
}

func (u *updater) check(userInitiated bool) {
	if !u.setBusy(true, "Buscando actualizaciones…") {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	r, err := update.Latest(ctx, version)
	cancel()
	u.setBusy(false, "Buscar actualizaciones")
	if err != nil {
		logx.Printf("actualización: no se pudo revisar: %v", err)
		if userInitiated {
			messageBox("No se pudo buscar actualizaciones:\n"+err.Error(), windows.MB_OK|windows.MB_ICONWARNING)
		}
		return
	}
	if r == nil || !update.Newer(r.Version, version) {
		latest := "ninguna publicada"
		if r != nil {
			latest = r.Version
		}
		logx.Printf("actualización: %s es la última (en GitHub: %s)", version, latest)
		if userInitiated {
			messageBox("Tinybook está al día: tienes la versión "+version+".", windows.MB_OK|windows.MB_ICONINFORMATION)
		}
		return
	}
	u.mu.Lock()
	u.available = r
	u.mu.Unlock()
	u.item.SetTitle("Actualizar a Tinybook " + r.Version + "…")
	logx.Printf("actualización: hay %s (tienes %s)", r.Version, version)
	if userInitiated {
		u.prompt(r, true)
		return
	}
	if regString("UpdateSkip") == r.Version || regString("UpdateAsked") == r.Version || u.session() != "" {
		return
	}
	setRegString("UpdateAsked", r.Version)
	u.prompt(r, false)
}

func (u *updater) prompt(r *update.Release, userInitiated bool) {
	text := "Tinybook " + r.Version + " está disponible (tienes la " + version + ")."
	if who := u.session(); who != "" {
		text += "\nLa sesión con " + who + " se va a cortar unos segundos."
	}
	if notes := strings.TrimSpace(r.Notes); notes != "" {
		if len([]rune(notes)) > 600 {
			notes = string([]rune(notes)[:600]) + "…"
		}
		text += "\n\n" + notes
	}
	text += "\n\nSí: actualizar ahora · No: más tarde · Cancelar: saltar esta versión"
	switch messageBox(text, windows.MB_YESNOCANCEL|windows.MB_ICONQUESTION) {
	case 6: // IDYES
		u.install(r)
	case 2: // IDCANCEL
		setRegString("UpdateSkip", r.Version)
		logx.Printf("actualización: %s saltada", r.Version)
	}
}

func (u *updater) install(r *update.Release) {
	if !u.setBusy(true, "Descargando Tinybook "+r.Version+"…") {
		return
	}
	fail := func(err error) {
		u.setBusy(false, "Actualizar a Tinybook "+r.Version+"…")
		logx.Printf("actualización: falló: %v", err)
		if messageBox("No se pudo actualizar automáticamente:\n"+err.Error()+"\n\n¿Abrir la página de descargas para hacerlo a mano?",
			windows.MB_YESNO|windows.MB_ICONWARNING) == 6 {
			page := r.Page
			if page == "" {
				page = update.ReleasesPage
			}
			_ = platform.OpenURL(page)
		}
	}
	exePath, err := os.Executable()
	if err != nil {
		fail(err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	exe, err := update.Download(ctx, r, version)
	cancel()
	if err != nil {
		fail(err)
		return
	}
	if err := update.Swap(exePath, exe); err != nil {
		fail(err)
		return
	}
	logx.Printf("actualización: %s verificada e instalada; reiniciando", r.Version)
	cmd := exec.Command(exePath, "-updated", r.Version)
	if err := cmd.Start(); err != nil {
		// El exe nuevo ya está en su lugar: se abrirá la próxima vez. Se avisa en vez de deshacer.
		logx.Printf("actualización: no se pudo abrir la versión nueva: %v", err)
		messageBox("Tinybook "+r.Version+" quedó instalado. Ábrelo de nuevo para usarlo.", windows.MB_OK|windows.MB_ICONINFORMATION)
	}
	systray.Quit()
}

// --- preferencias en HKCU\Software\Tinybook ---

func regString(name string) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Tinybook`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return v
}

func setRegString(name, v string) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Tinybook`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.SetStringValue(name, v)
}
