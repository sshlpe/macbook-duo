package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/sshlpe/macbook-duo/host-win/internal/host"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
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
	relaunch  func() // cómo se abre la versión nueva (nil: esta misma app; el agente del modo VPS se lo deja al servicio)
}

const checkEvery = 24 * time.Hour

// makeUpdater: en main, antes de la primera sesión (pair.ok dice si se puede actualizar a distancia).
// La copia de desarrollo (version "dev") no tiene actualizador.
func makeUpdater() host.HostUpdater {
	if version == "dev" {
		return nil
	}
	return &updater{}
}

// attach: el ítem del menú y quién está conectado, cuando la bandeja está lista. Arranca la revisión diaria.
func (u *updater) attach(item *systray.MenuItem, session func() string) {
	u.mu.Lock()
	u.item, u.session = item, session
	u.mu.Unlock()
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
}

func (u *updater) setTitle(t string) {
	if u.item != nil {
		u.item.SetTitle(t)
	}
}

func (u *updater) setBusy(b bool, title string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if b && u.busy {
		return false
	}
	u.busy = b
	if title != "" {
		u.setTitle(title)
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
	u.setTitle("Actualizar a Tinybook " + r.Version + "…")
	logx.Printf("actualización: hay %s (tienes %s)", r.Version, version)
	if userInitiated {
		u.prompt(r, true)
		return
	}
	if regString("UpdateSkip") == r.Version || regString("UpdateAsked") == r.Version || u.connected() != "" {
		return
	}
	setRegString("UpdateAsked", r.Version)
	u.prompt(r, false)
}

func (u *updater) prompt(r *update.Release, userInitiated bool) {
	text := "Tinybook " + r.Version + " está disponible (tienes la " + version + ")."
	if who := u.connected(); who != "" {
		text += "\nLa sesión con " + who + " se va a cortar unos segundos."
	}
	// Solo las novedades: make publish pone la guía de instalación después de una línea ---.
	if notes := strings.TrimSpace(strings.SplitN(r.Notes, "\n---", 2)[0]); notes != "" {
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

func (u *updater) connected() string {
	if u.session == nil {
		return ""
	}
	return u.session()
}

// install: desde el diálogo del PC. Si falla, ofrece la página de descargas.
func (u *updater) install(r *update.Release) {
	if !u.setBusy(true, "Descargando Tinybook "+r.Version+"…") {
		return
	}
	if err := u.perform(r, func(proto.HostUpdateState) {}); err != nil {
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
}

// perform baja, verifica e instala r, y reinicia Tinybook con la versión nueva. Solo vuelve si falla (con todo
// como estaba). Quien llama ya marcó busy.
func (u *updater) perform(r *update.Release, report func(proto.HostUpdateState)) error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	v := r.Version
	report(proto.HostUpdateState{State: proto.HostUpdateStateStateDownloading, Version: &v})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	exe, err := update.Download(ctx, r, version)
	cancel()
	if err != nil {
		return err
	}
	if err := update.Swap(exePath, exe); err != nil {
		return err
	}
	logx.Printf("actualización: %s verificada e instalada; reiniciando", r.Version)
	report(proto.HostUpdateState{State: proto.HostUpdateStateStateInstalling, Version: &v})
	time.Sleep(400 * time.Millisecond) // que "installing" alcance a salir antes de cortar la sesión
	if u.relaunch != nil {
		u.relaunch()
		return nil
	}
	if err := exec.Command(exePath, "-updated", r.Version).Start(); err != nil {
		// El exe nuevo ya está en su lugar: se abrirá la próxima vez. Se avisa en vez de deshacer.
		logx.Printf("actualización: no se pudo abrir la versión nueva: %v", err)
		messageBox("Tinybook "+r.Version+" quedó instalado. Ábrelo de nuevo para usarlo.", windows.MB_OK|windows.MB_ICONINFORMATION)
	}
	systray.Quit()
	return nil
}

// CanUpdate: hay clave de actualización y la carpeta del exe deja escribir (no está en Archivos de programa).
func (u *updater) CanUpdate() bool { return replaceable() == nil }

func replaceable() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(exe), ".tinybook-write-*")
	if err != nil {
		return fmt.Errorf("no hay permiso para escribir en %s: mueve Tinybook.exe a una carpeta tuya (por ejemplo Documentos\\Tinybook)", filepath.Dir(exe))
	}
	f.Close()
	os.Remove(f.Name())
	return nil
}

// Remote: host.update desde el teléfono emparejado y autenticado. install no pregunta en el PC: el permiso lo da
// ese dispositivo (protocolo.md §5).
func (u *updater) Remote(action proto.HostUpdateAction, device string, report func(proto.HostUpdateState)) {
	failed := func(err error) {
		msg := err.Error()
		report(proto.HostUpdateState{State: proto.HostUpdateStateStateFailed, Message: &msg})
	}
	if !u.setBusy(true, "") {
		failed(fmt.Errorf("ya hay una actualización en curso en el PC"))
		return
	}
	done := true
	defer func() {
		if done {
			u.setBusy(false, "")
		}
	}()

	u.mu.Lock()
	r := u.available
	u.mu.Unlock()
	if action != proto.HostUpdateActionInstall || r == nil {
		report(proto.HostUpdateState{State: proto.HostUpdateStateStateChecking})
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		latest, err := update.Latest(ctx, version)
		cancel()
		if err != nil {
			failed(err)
			return
		}
		r = nil
		if latest != nil && update.Newer(latest.Version, version) {
			r = latest
			u.mu.Lock()
			u.available = r
			u.mu.Unlock()
			u.setTitle("Actualizar a Tinybook " + r.Version + "…")
		}
	}
	if r == nil {
		v := version
		report(proto.HostUpdateState{State: proto.HostUpdateStateStateCurrent, Version: &v})
		return
	}
	v := r.Version
	if err := replaceable(); err != nil {
		msg := err.Error()
		report(proto.HostUpdateState{State: proto.HostUpdateStateStateUnsupported, Version: &v, Message: &msg})
		return
	}
	if action != proto.HostUpdateActionInstall {
		report(proto.HostUpdateState{State: proto.HostUpdateStateStateAvailable, Version: &v})
		return
	}
	logx.Printf("actualización: %s pidió instalar %s desde el teléfono", device, r.Version)
	u.setTitle("Descargando Tinybook " + r.Version + "…")
	if err := u.perform(r, report); err != nil {
		logx.Printf("actualización: falló: %v", err)
		u.setTitle("Actualizar a Tinybook " + r.Version + "…")
		failed(err)
		return
	}
	done = false // se está cerrando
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
