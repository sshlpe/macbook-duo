// Package host: la sesión con el teléfono, el pipeline de video y el controlador que los une.
//
// Concurrencia: casi todo el estado vive en un solo loop (como la cola principal del host del Mac). Los
// callbacks de Pion, la señalización y los timers solo publican funciones en él. El pipeline de video
// corre en su propia goroutine y se comunica por métodos con candado.
package host

import (
	"runtime"
	"time"
)

// Loop ejecuta funciones en orden, en una sola goroutine.
type Loop struct{ ch chan func() }

// NewLoop crea el loop (Run lo hace correr).
func NewLoop() *Loop { return &Loop{ch: make(chan func(), 1024)} }

// Post encola f.
func (l *Loop) Post(f func()) { l.ch <- f }

// After encola f dentro de d. El timer devuelto la cancela si todavía no se encoló.
func (l *Loop) After(d time.Duration, f func()) *time.Timer {
	return time.AfterFunc(d, func() { l.Post(f) })
}

// Run procesa hasta que se cierre el loop.
func (l *Loop) Run() {
	runtime.LockOSThread() // el input depende del escritorio de Windows al que está unido el hilo
	for f := range l.ch {
		f()
	}
}
