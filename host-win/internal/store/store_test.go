package store

import "testing"

// Activar y desactivar el modo VPS: la identidad y los teléfonos van y vuelven, con lo que haya cambiado en medio.
func TestCopyRoundTrip(t *testing.T) {
	user, service := t.TempDir(), t.TempDir()
	open := func(dir string) *Store {
		t.Helper()
		t.Setenv("DUO_STORE_DIR", dir)
		s, err := Open()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := open(user)
	if err := a.Add(Device{DeviceID: "uno", Name: "Teléfono"}); err != nil {
		t.Fatal(err)
	}
	if Exists(service) {
		t.Fatal("no debería existir todavía")
	}
	if err := Copy(user, service, true); err != nil {
		t.Fatal(err)
	}
	Machine = true
	b := open(service)
	err := b.Add(Device{DeviceID: "dos", Name: "Otro"})
	Machine = false
	if err != nil || b.Identity() != a.Identity() {
		t.Fatalf("identidad distinta o error: %v", err)
	}
	if err := Copy(service, user, false); err != nil {
		t.Fatal(err)
	}
	if got := open(user); len(got.Devices()) != 2 || got.Identity() != a.Identity() {
		t.Fatalf("volvió con %d teléfonos", len(got.Devices()))
	}
}
