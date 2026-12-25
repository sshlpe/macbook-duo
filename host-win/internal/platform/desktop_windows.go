package platform

// Escritorios de Windows. La pantalla de contraseña y los permisos de administrador (UAC) viven en otro escritorio
// ("Winlogon") que las apps normales no pueden ver ni tocar. El agente del modo VPS corre como SYSTEM y sí puede,
// pero cada hilo tiene que pasarse al que se está mostrando.

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
)

// SecureDesktops: este proceso es el agente del modo VPS. Se fija al arrancar.
var SecureDesktops bool

// SASEvent: el evento con que el agente le pide Ctrl+Alt+Supr al servicio (0: no hay).
var SASEvent windows.Handle

var (
	procOpenInputDesktop          = user32.NewProc("OpenInputDesktop")
	procSetThreadDesktop          = user32.NewProc("SetThreadDesktop")
	procGetThreadDesktop          = user32.NewProc("GetThreadDesktop")
	procCloseDesktop              = user32.NewProc("CloseDesktop")
	procGetUserObjectInformationW = user32.NewProc("GetUserObjectInformationW")

	deskMu    sync.Mutex
	deskOwned = map[uint32]uintptr{} // hilo → escritorio que abrimos para él
	deskErr   string
)

func desktopName(h uintptr) string {
	const uoiName = 2
	var buf [128]uint16
	var need uint32
	if r, _, _ := procGetUserObjectInformationW.Call(h, uoiName, uintptr(unsafe.Pointer(&buf[0])), unsafe.Sizeof(buf), uintptr(unsafe.Pointer(&need))); r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

// AttachInputDesktop pasa este hilo al escritorio que se está mostrando. La goroutine tiene que estar fija a su
// hilo (runtime.LockOSThread). Fuera del modo VPS no hace nada.
func AttachInputDesktop() {
	if !SecureDesktops {
		return
	}
	const genericAll = 0x10000000
	h, _, err := procOpenInputDesktop.Call(0, 0, genericAll)
	if h == 0 {
		logDesktop("OpenInputDesktop: " + err.Error())
		return
	}
	tid := windows.GetCurrentThreadId()
	cur, _, _ := procGetThreadDesktop.Call(uintptr(tid))
	name := desktopName(h)
	if name == desktopName(cur) {
		procCloseDesktop.Call(h)
		return
	}
	if r, _, err := procSetThreadDesktop.Call(h); r == 0 {
		procCloseDesktop.Call(h)
		logDesktop("SetThreadDesktop " + name + ": " + err.Error())
		return
	}
	deskMu.Lock()
	old := deskOwned[tid]
	deskOwned[tid] = h
	deskMu.Unlock()
	if old != 0 {
		procCloseDesktop.Call(old)
	}
	logDesktop("escritorio: " + name)
}

// logDesktop anota solo los cambios: se llama varias veces por segundo.
func logDesktop(s string) {
	deskMu.Lock()
	same := s == deskErr
	deskErr = s
	deskMu.Unlock()
	if !same {
		logx.Printf("%s", s)
	}
}

// AtLogon: se está mostrando la pantalla de contraseña de Windows y este proceso puede escribir en ella. Un permiso
// de administrador usa el mismo escritorio, pero con la sesión abierta: ahí es false.
func AtLogon() bool {
	if !SecureDesktops {
		return false
	}
	h, _, _ := procOpenInputDesktop.Call(0, 0, 0x0001) // DESKTOP_READOBJECTS
	if h == 0 {
		return false
	}
	name := desktopName(h)
	procCloseDesktop.Call(h)
	var id uint32
	if name != "Winlogon" || windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &id) != nil {
		return false
	}
	return SessionLocked(id) || SessionUser(id) == ""
}
