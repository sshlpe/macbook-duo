package vps

import "time"

// Idle: lo que hay que saber para bloquear un equipo que quedó abierto.
type Idle struct {
	Phone     bool          // hay un teléfono conectado
	PhoneGone time.Duration // desde cuándo no lo hay (o desde que arrancó el agente)
	Input     time.Duration // desde el último mouse o teclado, de quien sea
	Console   bool          // la sesión está en la pantalla propia, no en Escritorio remoto
	User      bool          // alguien inició sesión
	Locked    bool
}

// ShouldLock: nadie lo está usando desde hace margin. El margen evita que un corte de red obligue a escribir la
// contraseña otra vez.
func (i Idle) ShouldLock(margin time.Duration) bool {
	return !i.Phone && i.Console && i.User && !i.Locked && i.PhoneGone >= margin && i.Input >= margin
}
