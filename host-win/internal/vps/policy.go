// Package vps: qué hace el servicio del "modo VPS" con las sesiones de Windows. Solo la decisión, sin llamadas al
// sistema, para poder probarla en cualquier parte; quien la ejecuta es cmd/tinybook/service_windows.go.
//
// Una VPS tiene la consola (la pantalla propia) y las sesiones de Escritorio remoto. Al cerrar Escritorio remoto,
// la sesión queda desconectada, sin pantalla: hay que llevarla a la consola para poder transmitirla.
package vps

// State: lo que interesa de WTS_CONNECTSTATE_CLASS.
type State int

const (
	Other State = iota
	Active
	Disconnected
)

// NoConsole: WTSGetActiveConsoleSessionId mientras la consola cambia de sesión.
const NoConsole = ^uint32(0)

// Session: una sesión de Windows. User vacío: nadie ha iniciado sesión (pantalla de contraseña).
type Session struct {
	ID    uint32
	State State
	User  string
}

// Plan: en qué sesión tiene que correr el agente, y si antes hay que llevarla a la consola.
type Plan struct {
	Session uint32
	Move    bool
}

// Decide elige la sesión. last es la del agente actual (NoConsole si no hay). ok=false: esperar.
//  1. Alguien está en Escritorio remoto: se transmite esa sesión, la misma que ve.
//  2. Hay alguien en la consola: esa.
//  3. Quedó una sesión desconectada: se lleva a la consola.
//  4. Nadie ha iniciado sesión: la consola, con la pantalla de contraseña.
func Decide(sessions []Session, console, last uint32) (p Plan, ok bool) {
	find := func(match func(Session) bool) (uint32, bool) {
		var id uint32
		found := false
		for _, s := range sessions {
			if s.ID == 0 || s.User == "" || !match(s) { // la 0 es la de los servicios
				continue
			}
			if s.ID == last {
				return s.ID, true
			}
			if !found || s.ID < id {
				id, found = s.ID, true
			}
		}
		return id, found
	}
	if id, ok := find(func(s Session) bool { return s.State == Active && s.ID != console }); ok {
		return Plan{Session: id}, true
	}
	if console == NoConsole {
		return Plan{}, false
	}
	if id, ok := find(func(s Session) bool { return s.ID == console }); ok {
		return Plan{Session: id}, true
	}
	if id, ok := find(func(s Session) bool { return s.State == Disconnected }); ok {
		return Plan{Session: id, Move: true}, true
	}
	return Plan{Session: console}, true
}
