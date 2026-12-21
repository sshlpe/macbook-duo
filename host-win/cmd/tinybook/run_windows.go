package main

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/sshlpe/macbook-duo/host-win/internal/host"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// run: ícono en la bandeja del sistema con el estado y el menú.
func run(c *host.Controller, pair bool, logPath string) {
	systray.Run(func() { onReady(c, pair, logPath) }, func() { c.Stop() })
}

func onReady(c *host.Controller, pair bool, logPath string) {
	systray.SetIcon(iconIdle)
	systray.SetTitle("Tinybook")
	systray.SetTooltip("Tinybook: conectando…")

	status := systray.AddMenuItem("Conectando con el servidor…", "")
	status.Disable()
	systray.AddSeparator()
	mPair := systray.AddMenuItem("Emparejar un teléfono…", "Muestra el código QR para escanear desde la app")
	mDisc := systray.AddMenuItem("Desconectar", "Corta la sesión actual")
	mDisc.Disable()
	systray.AddSeparator()
	mStart := systray.AddMenuItemCheckbox("Abrir al iniciar Windows", "", autostartEnabled())
	mServer := systray.AddMenuItem("Cambiar servidor…", c.Server.Host)
	mUpdate := systray.AddMenuItem("Buscar actualizaciones", "")
	mLog := systray.AddMenuItem("Abrir el registro (log)", "Para enviarlo si algo falla")
	mForget := systray.AddMenuItem("Olvidar los teléfonos emparejados", "Habrá que volver a emparejar")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Salir", "")

	// Primera vez: se activa el inicio automático (sin el host corriendo, el teléfono no tiene a qué conectarse).
	if !autostartConfigured() {
		setAutostart(true)
		mStart.Check()
	}

	var (
		devMu  sync.Mutex
		device string
	)
	if u, ok := c.Updater.(*updater); ok {
		u.attach(mUpdate, func() string { devMu.Lock(); defer devMu.Unlock(); return device })
	} else {
		mUpdate.SetTitle("Actualizaciones: copia de desarrollo")
		mUpdate.Disable()
	}

	c.OnStatus = func(s host.Status) {
		devMu.Lock()
		device = s.Device
		devMu.Unlock()
		switch {
		case s.Device != "":
			status.SetTitle("Conectado: " + s.Device)
			systray.SetTooltip("Tinybook: " + s.Device + " conectado")
			systray.SetIcon(iconActive)
			mDisc.Enable()
		case s.Online:
			status.SetTitle("Listo: esperando al teléfono")
			systray.SetTooltip("Tinybook: listo")
			systray.SetIcon(iconIdle)
			mDisc.Disable()
		default:
			status.SetTitle("Sin conexión con el servidor (reintentando)")
			systray.SetTooltip("Tinybook: sin conexión")
			systray.SetIcon(iconOffline)
			mDisc.Disable()
		}
	}
	if pair {
		c.StartPairing()
	}

	go func() {
		for {
			select {
			case <-mPair.ClickedCh:
				c.StartPairing()
			case <-mDisc.ClickedCh:
				c.Disconnect()
			case <-mStart.ClickedCh:
				on := !mStart.Checked()
				setAutostart(on)
				if on {
					mStart.Check()
				} else {
					mStart.Uncheck()
				}
			case <-mServer.ClickedCh:
				go changeServer(c)
			case <-mLog.ClickedCh:
				_ = exec.Command("notepad.exe", logPath).Start()
			case <-mForget.ClickedCh:
				if confirm("¿Olvidar todos los teléfonos emparejados? Habrá que volver a escanear el código en cada uno.") {
					c.ForgetDevices()
				}
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

// --- inicio automático (HKCU\...\Run) ---

func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("Tinybook")
	return err == nil
}

// autostartConfigured: si el usuario ya eligió (se marca en Software\Tinybook).
func autostartConfigured() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Tinybook`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetIntegerValue("AutostartConfigured")
	return err == nil
}

func setAutostart(on bool) {
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Tinybook`, registry.SET_VALUE); err == nil {
		_ = k.SetDWordValue("AutostartConfigured", 1)
		k.Close()
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		logx.Printf("inicio automático: %v", err)
		return
	}
	defer k.Close()
	if on {
		exe, _ := os.Executable()
		_ = k.SetStringValue("Tinybook", `"`+exe+`"`)
	} else {
		_ = k.DeleteValue("Tinybook")
	}
}

// --- una sola instancia ---

var instanceMutex windows.Handle

// singleInstance: con wait (recién actualizado) espera hasta 15 s a que la versión vieja suelte el mutex.
func singleInstance(wait bool) bool {
	name, _ := windows.UTF16PtrFromString(`Local\TinybookHost`)
	deadline := time.Now().Add(15 * time.Second)
	for {
		h, err := windows.CreateMutex(nil, false, name)
		if err != windows.ERROR_ALREADY_EXISTS {
			instanceMutex = h
			return true
		}
		windows.CloseHandle(h)
		if !wait || time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// --- diálogos ---

func messageBox(text string, flags uint32) int32 {
	t, _ := windows.UTF16PtrFromString(text)
	caption, _ := windows.UTF16PtrFromString("Tinybook")
	r, _ := windows.MessageBox(0, t, caption, flags)
	return r
}

func confirm(text string) bool {
	return messageBox(text, windows.MB_YESNO|windows.MB_ICONQUESTION) == 6 // IDYES
}

func showResult(ok bool, report string) {
	icon := uint32(windows.MB_ICONINFORMATION)
	title := "Autoprueba correcta"
	if !ok {
		icon, title = windows.MB_ICONERROR, "La autoprueba falló"
	}
	messageBox(title+"\n\n"+report+"\n\n(También quedó en el log.)", windows.MB_OK|icon)
}

func fatal(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	logx.Printf("error fatal: %s", msg)
	messageBox(msg, windows.MB_OK|windows.MB_ICONERROR)
	os.Exit(1)
}

// Aplicación de ventana (-H windowsgui): no hay consola.
func consoleLog() bool     { return false }
func platformName() string { return "Windows" }

// changeServer pide otra URL en una ventana, la guarda y reinicia Tinybook con ella. Los teléfonos ya
// emparejados apuntan al servidor anterior: con otro servidor hay que volver a emparejarlos.
var changingServer sync.Mutex

func changeServer(c *host.Controller) {
	if !changingServer.TryLock() {
		return
	}
	defer changingServer.Unlock()
	choice, err := host.AskServer(c.Server.String(), c.Store.Invite(), platform.OpenWindow, 15*time.Minute)
	if err != nil {
		logx.Printf("cambiar servidor: %v", err)
		return
	}
	u := choice.URL
	if u.String() == c.Server.String() && choice.Invite == c.Store.Invite() {
		return
	}
	_ = c.Store.SetInvite(choice.Invite)
	if err := c.Store.SetServer(u.String()); err != nil {
		messageBox("No se pudo guardar el servidor: "+err.Error(), windows.MB_OK|windows.MB_ICONERROR)
		return
	}
	logx.Printf("servidor cambiado a %s; reiniciando", u)
	exe, err := os.Executable()
	if err == nil {
		err = exec.Command(exe, "-restarted").Start()
	}
	if err != nil {
		messageBox("Servidor guardado. Vuelve a abrir Tinybook para usarlo.", windows.MB_OK|windows.MB_ICONINFORMATION)
	}
	systray.Quit()
}
