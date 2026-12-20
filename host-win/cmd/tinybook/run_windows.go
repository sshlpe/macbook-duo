package main

import (
	"fmt"
	"os"
	"os/exec"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/sshlpe/macbook-duo/host-win/internal/host"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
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
	mLog := systray.AddMenuItem("Abrir el registro (log)", "Para enviarlo si algo falla")
	mForget := systray.AddMenuItem("Olvidar los teléfonos emparejados", "Habrá que volver a emparejar")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Salir", "")

	// Primera vez: se activa el inicio automático (sin el host corriendo, el teléfono no tiene a qué conectarse).
	if !autostartConfigured() {
		setAutostart(true)
		mStart.Check()
	}

	c.OnStatus = func(s host.Status) {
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

func singleInstance() bool {
	name, _ := windows.UTF16PtrFromString(`Local\TinybookHost`)
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		return false
	}
	instanceMutex = h
	return true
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
