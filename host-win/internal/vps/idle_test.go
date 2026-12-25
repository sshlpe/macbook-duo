package vps

import (
	"testing"
	"time"
)

func TestShouldLock(t *testing.T) {
	const m = 5 * time.Minute
	base := Idle{PhoneGone: m, Input: m, Console: true, User: true}
	for _, c := range []struct {
		name string
		edit func(*Idle)
		want bool
	}{
		{"nadie lo usa", func(*Idle) {}, true},
		{"teléfono conectado, sin tocar nada", func(i *Idle) { i.Phone = true }, false},
		{"corte de red reciente", func(i *Idle) { i.PhoneGone = time.Minute }, false},
		{"alguien usa la consola", func(i *Idle) { i.Input = time.Second }, false},
		{"está en Escritorio remoto", func(i *Idle) { i.Console = false }, false},
		{"pantalla de inicio de sesión", func(i *Idle) { i.User = false }, false},
		{"ya bloqueada", func(i *Idle) { i.Locked = true }, false},
	} {
		i := base
		c.edit(&i)
		if got := i.ShouldLock(m); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
