// Package platform: lo que el host necesita del sistema operativo. La implementación real es la de Windows
// (platform_windows.go). Fuera de Windows hay una de desarrollo (platform_other.go) con un patrón de prueba
// en vez de la pantalla y sin inyectar input, para correr todo el host en el Mac contra la PWA de verdad.
package platform

import (
	"errors"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/input"
	"github.com/sshlpe/macbook-duo/host-win/internal/yuv"
)

// Display: un monitor. Bounds en píxeles físicos del escritorio virtual; Scale = DPI/96.
type Display struct {
	ID      int
	Name    string
	Bounds  input.Rect
	Scale   float64
	Primary bool
}

// ErrAccessLost: la captura se perdió (cambio de modo, UAC, pantalla bloqueada); hay que reabrirla.
var ErrAccessLost = errors.New("captura perdida")

// Capturer entrega los cuadros de un monitor.
type Capturer interface {
	// Next espera hasta timeout un cuadro nuevo y llama a fn con él (el buffer solo vale durante fn).
	// Devuelve false si no hubo cambios en ese rato.
	Next(timeout time.Duration, fn func(yuv.BGRA)) (bool, error)
	Close()
}

// Clipboard: solo texto.
type Clipboard interface {
	Seq() uint32 // cambia cada vez que cambia el portapapeles
	Text() (string, bool)
	SetText(string) bool
}

// CursorShape devuelve la forma del cursor con los nombres que entiende la PWA (arrow, ibeam, hand…).
type CursorShape func() string
