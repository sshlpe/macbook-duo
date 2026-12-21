package main

import (
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

// lastSeenText: cuándo se conectó por última vez un teléfono. Con hora fija y no "hace 5 min": el menú no se
// vuelve a armar al abrirlo y un texto relativo quedaría viejo.
func lastSeenText(d store.Device, connected bool, now time.Time) string {
	switch {
	case connected:
		return "Conectado ahora"
	case d.LastSeen == nil:
		return "Última conexión: nunca"
	}
	t := d.LastSeen.In(now.Location())
	layout := "02-01-2006 15:04"
	if t.Year() == now.Year() {
		layout = "02-01 15:04"
	}
	return "Última conexión: " + t.Format(layout)
}
