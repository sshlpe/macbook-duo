package main

import (
	"sync"
	"time"

	"fyne.io/systray"

	"github.com/sshlpe/macbook-duo/host-win/internal/host"
	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

// deviceMenu: el submenú "Dispositivos", con un submenú por teléfono (última conexión y Olvidar…), como en el Mac.
// Los renglones se reutilizan: se muestran u ocultan según cuántos teléfonos haya.
type deviceMenu struct {
	c    *host.Controller
	root *systray.MenuItem
	none *systray.MenuItem

	mu   sync.Mutex
	rows []*deviceRow
}

type deviceRow struct {
	item, seen, forget *systray.MenuItem
	device             store.Device
}

func newDeviceMenu(c *host.Controller) *deviceMenu {
	m := &deviceMenu{c: c, root: systray.AddMenuItem("Dispositivos", "Teléfonos emparejados con este PC")}
	// Primero: el orden del menú es el de creación, y los renglones de los teléfonos se agregan después.
	all := m.root.AddSubMenuItem("Olvidar todos…", "Habrá que volver a emparejar")
	m.root.AddSeparator()
	m.none = m.root.AddSubMenuItem("Ninguno emparejado", "")
	m.none.Disable()
	go func() {
		for range all.ClickedCh {
			if len(c.Store.Devices()) > 0 && confirm("¿Olvidar todos los teléfonos emparejados? Habrá que volver a escanear el código en cada uno.") {
				c.ForgetDevices()
			}
		}
	}()
	m.update(c.Store.Devices(), "")
	return m
}

func (m *deviceMenu) update(devices []store.Device, connected string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(devices) == 0 {
		m.none.Show()
	} else {
		m.none.Hide()
	}
	for len(m.rows) < len(devices) {
		m.addRow()
	}
	for i, r := range m.rows {
		if i >= len(devices) {
			r.device = store.Device{}
			r.item.Hide()
			continue
		}
		d := devices[i]
		r.device = d
		r.item.SetTitle(d.Name)
		r.item.Show()
		r.seen.SetTitle(lastSeenText(d, d.DeviceID == connected, time.Now()))
	}
}

func (m *deviceMenu) addRow() {
	r := &deviceRow{item: m.root.AddSubMenuItem("Teléfono", "")}
	r.seen = r.item.AddSubMenuItem("", "")
	r.seen.Disable()
	r.forget = r.item.AddSubMenuItem("Olvidar…", "Habrá que volver a emparejarlo")
	m.rows = append(m.rows, r)
	go func() {
		for range r.forget.ClickedCh {
			m.mu.Lock()
			d := r.device // el que muestra ahora este renglón
			m.mu.Unlock()
			if d.DeviceID != "" && confirm("¿Olvidar "+d.Name+"? Para volver a usarlo habrá que escanear el código de nuevo.") {
				m.c.ForgetDevice(d.DeviceID)
			}
		}
	}()
}
