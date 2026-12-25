package vps

import "testing"

func TestDecide(t *testing.T) {
	const admin = "Administrador"
	for _, c := range []struct {
		name          string
		sessions      []Session
		console, last uint32
		want          Plan
		ok            bool
	}{
		{"recién reiniciada: pantalla de contraseña", []Session{{0, Disconnected, ""}, {1, Other, ""}}, 1, NoConsole, Plan{Session: 1}, true},
		{"inició sesión en la consola", []Session{{1, Active, admin}}, 1, 1, Plan{Session: 1}, true},
		{"entra por Escritorio remoto", []Session{{1, Other, ""}, {2, Active, admin}}, 1, 1, Plan{Session: 2}, true},
		{"cierra Escritorio remoto", []Session{{1, Other, ""}, {2, Disconnected, admin}}, 1, 2, Plan{Session: 2, Move: true}, true},
		{"ya movida a la consola", []Session{{2, Active, admin}}, 2, 2, Plan{Session: 2}, true},
		{"vuelve a entrar: misma sesión, otra consola", []Session{{2, Active, admin}, {3, Other, ""}}, 3, 2, Plan{Session: 2}, true},
		{"dos desconectadas: la que se transmitía", []Session{{1, Other, ""}, {2, Disconnected, "otra"}, {5, Disconnected, admin}}, 1, 5, Plan{Session: 5, Move: true}, true},
		{"no le quita la consola a quien la usa", []Session{{1, Active, admin}, {2, Disconnected, "otra"}}, 1, 2, Plan{Session: 1}, true},
		{"consola cambiando", []Session{{2, Disconnected, admin}}, NoConsole, 2, Plan{}, false},
	} {
		if got, ok := Decide(c.sessions, c.console, c.last); got != c.want || ok != c.ok {
			t.Errorf("%s: %+v %v, se esperaba %+v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}
