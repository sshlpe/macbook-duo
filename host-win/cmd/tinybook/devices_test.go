package main

import (
	"testing"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

func TestLastSeenText(t *testing.T) {
	now := time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC)
	seen, old := now.Add(-time.Hour), now.AddDate(-1, 0, 0)
	for _, c := range []struct {
		d         store.Device
		connected bool
		want      string
	}{
		{store.Device{LastSeen: &seen}, true, "Conectado ahora"},
		{store.Device{}, false, "Última conexión: nunca"},
		{store.Device{LastSeen: &seen}, false, "Última conexión: 21-12 19:00"},
		{store.Device{LastSeen: &old}, false, "Última conexión: 21-12-2025 20:00"},
	} {
		if got := lastSeenText(c.d, c.connected, now); got != c.want {
			t.Errorf("%q, se esperaba %q", got, c.want)
		}
	}
}
