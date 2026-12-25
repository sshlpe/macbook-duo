package platform

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wtsapi32                        = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInformationW = wtsapi32.NewProc("WTSQuerySessionInformationW")
	procWTSDisconnectSession        = wtsapi32.NewProc("WTSDisconnectSession")
)

func querySession(id uint32, class uintptr, use func(p unsafe.Pointer, n uint32)) bool {
	var buf unsafe.Pointer
	var n uint32
	if r, _, _ := procWTSQuerySessionInformationW.Call(0, uintptr(id), class, uintptr(unsafe.Pointer(&buf)), uintptr(unsafe.Pointer(&n))); r == 0 || buf == nil {
		return false
	}
	defer windows.WTSFreeMemory(uintptr(buf))
	use(buf, n)
	return true
}

// SessionUser: quién inició esa sesión de Windows ("" si nadie).
func SessionUser(id uint32) (user string) {
	const wtsUserName = 5
	querySession(id, wtsUserName, func(p unsafe.Pointer, n uint32) {
		user = windows.UTF16ToString(unsafe.Slice((*uint16)(p), n/2))
	})
	return user
}

// SessionLocked: si la sesión muestra la pantalla de bloqueo. Si Windows no lo sabe decir, false.
func SessionLocked(id uint32) (locked bool) {
	const wtsSessionInfoEx = 25
	querySession(id, wtsSessionInfoEx, func(p unsafe.Pointer, n uint32) {
		// WTSINFOEXW, nivel 1: Level, relleno, SessionId, SessionState, SessionFlags (0: bloqueada, 1: no).
		if f := unsafe.Slice((*uint32)(p), n/4); len(f) >= 5 && f[0] == 1 {
			locked = f[4] == 0
		}
	})
	return locked
}

// DisconnectSession desconecta una sesión de su pantalla, sin cerrar sus programas.
func DisconnectSession(id uint32) error {
	if r, _, err := procWTSDisconnectSession.Call(0, uintptr(id), 1); r == 0 {
		return err
	}
	return nil
}
