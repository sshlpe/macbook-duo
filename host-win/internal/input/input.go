// Package input traduce los mensajes input/motion del protocolo (pensados para un Mac) a eventos de
// Windows. La lógica vive aquí, independiente del sistema; el Backend es lo único nativo (SendInput).
//
// Decisiones de traducción:
//   - ⌘ (meta) se vuelve Ctrl: la PWA y la memoria muscular son de Mac, y ⌘C/⌘V/⌘Z deben copiar/pegar/deshacer.
//   - Los atajos de sistema del Mac (⌘⇥, ⌘⇧4, ⌃↑, ⌘Q…) tienen su equivalente en `shortcuts`.
//   - Con raw (el teléfono muestra el teclado de Windows) no se traduce nada: Ctrl es Ctrl y meta es la tecla Windows.
//   - Las teclas van por scancode (posición física, como KeyboardEvent.code); el texto, como Unicode, así ñ,
//     tildes y emoji no dependen del layout del PC.
package input

import (
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
)

// Rect en píxeles físicos del escritorio virtual de Windows.
type Rect struct{ X, Y, W, H int }

// Key: una tecla física por scancode (set 1); Ext = prefijo E0.
type Key struct {
	Scan uint16
	Ext  bool
}

// Backend: lo nativo. Las coordenadas son píxeles físicos del escritorio virtual.
type Backend interface {
	MoveTo(x, y int)
	Button(b proto.ButtonB, down bool)
	Wheel(vertical, horizontal int) // en unidades de WHEEL_DELTA/120
	Key(k Key, down bool)
	Unicode(units []uint16) // cada unidad UTF-16 como pulsación (abajo y arriba)
	LockWorkstation()       // ⌃⌘Q o Win+L: Win+L no se puede inyectar
	SecureAttention()       // Ctrl+Alt+Supr: tampoco se puede inyectar
	CursorPos() (x, y int, ok bool)
}

// Injector no es seguro entre goroutines: lo usa solo el loop de la sesión.
type Injector struct {
	b     Backend
	area  Rect
	scale float64 // píxeles físicos por punto del protocolo (DPI/96)

	x, y         float64 // posición donde creemos que está el puntero
	held         map[proto.ButtonB]bool
	lastInjected [2]int
	lastAt       time.Time
	wheelRem     [2]float64

	mods       map[string]bool     // modificadores mantenidos por el viewer (tecla de modificador abajo)
	extras     map[string][]string // modificadores agregados para una tecla concreta
	down       map[string]Key      // teclas abajo (code → tecla real), para soltarlas al cortar
	translated map[string]bool     // teclas cuyo "down" se tradujo a un atajo: su "up" se ignora
	watchdog   *time.Timer
	mu         sync.Mutex // solo protege el watchdog, que corre en otra goroutine
}

// WheelPerPoint: unidades de rueda (120 = un "clic") por punto de desplazamiento del teléfono.
// 120 unidades ≈ 3 líneas ≈ 50–60 px en Windows a 100 %.
const WheelPerPoint = 2.2

// New crea un inyector sobre el área dada.
func New(b Backend, area Rect, scale float64) *Injector {
	in := &Injector{b: b, held: map[proto.ButtonB]bool{}, mods: map[string]bool{}, extras: map[string][]string{},
		down: map[string]Key{}, translated: map[string]bool{}}
	in.Retarget(area, scale)
	return in
}

// Retarget cambia la pantalla controlada; la posición se relee del sistema y se lleva dentro del área.
func (in *Injector) Retarget(area Rect, scale float64) {
	in.area = area
	in.scale = max(scale, 0.5)
	if x, y, ok := in.b.CursorPos(); ok {
		in.x, in.y = float64(x), float64(y)
	}
	in.clamp()
	in.lastInjected = [2]int{int(in.x), int(in.y)}
}

// Area y Scale: la pantalla controlada.
func (in *Injector) Area() Rect     { return in.area }
func (in *Injector) Scale() float64 { return in.scale }

// LastInjected: última posición que pusimos y cuándo (para no confundir nuestro eco con el mouse físico).
func (in *Injector) LastInjected() (x, y int, at time.Time) {
	return in.lastInjected[0], in.lastInjected[1], in.lastAt
}

// Adopt: el mouse se movió por otro lado (mouse físico, una app); partimos desde ahí.
func (in *Injector) Adopt(x, y int) {
	in.x, in.y = float64(x), float64(y)
	in.lastInjected = [2]int{x, y}
}

func (in *Injector) clamp() {
	a := in.area
	in.x = math.Min(math.Max(in.x, float64(a.X)), float64(a.X+a.W-1))
	in.y = math.Min(math.Max(in.y, float64(a.Y)), float64(a.Y+a.H-1))
}

func (in *Injector) point(nx, ny float64) (float64, float64) {
	nx = math.Min(math.Max(nx, 0), 1)
	ny = math.Min(math.Max(ny, 0), 1)
	return float64(in.area.X) + nx*float64(in.area.W), float64(in.area.Y) + ny*float64(in.area.H)
}

func (in *Injector) moveTo(x, y float64) {
	in.x, in.y = x, y
	in.clamp()
	ix, iy := int(math.Round(in.x)), int(math.Round(in.y))
	in.b.MoveTo(ix, iy)
	in.lastInjected = [2]int{ix, iy}
	in.lastAt = time.Now()
}

// Handle procesa un mensaje de los canales input o motion.
func (in *Injector) Handle(m proto.Message) {
	switch m := m.(type) {
	case proto.Move:
		in.moveTo(in.x+m.Dx*in.scale, in.y+m.Dy*in.scale)
	case proto.MoveTo:
		in.moveTo(in.point(m.X, m.Y))
	case proto.PointerSync:
		x, y := in.point(m.X, m.Y)
		if math.Hypot(x-in.x, y-in.y) > 0.5 {
			in.moveTo(x, y)
		}
	case proto.Scroll:
		in.scroll(m.Dx, m.Dy)
	case proto.Button:
		in.button(m.B, m.Down)
	case proto.Key:
		mods := make([]string, len(m.Mods))
		for i, md := range m.Mods {
			mods[i] = string(md)
		}
		in.key(m.Code, m.Down, mods, m.Raw != nil && *m.Raw)
	case proto.Shortcut:
		in.shortcut(m.Keys, m.Raw != nil && *m.Raw)
	case proto.TextInsert:
		in.text(m.Text, m.Then != nil && *m.Then == proto.TextInsertThenEnter)
	case proto.ReleaseAll:
		in.ReleaseAll()
	}
}

func (in *Injector) button(b proto.ButtonB, down bool) {
	// Un "up" sin "down" previo se ignora: evita clics fantasma si se perdió el estado.
	if !down && !in.held[b] {
		return
	}
	if down {
		in.held[b] = true
	} else {
		delete(in.held, b)
	}
	in.b.Button(b, down)
	in.lastAt = time.Now()
}

func (in *Injector) scroll(dx, dy float64) {
	// El teléfono manda cuánto se mueve el contenido (scroll natural). En Windows la rueda positiva sube
	// (el contenido baja) y la horizontal positiva va a la derecha (el contenido va a la izquierda).
	v := dy*WheelPerPoint + in.wheelRem[0]
	h := -dx*WheelPerPoint + in.wheelRem[1]
	iv, ih := math.Trunc(v), math.Trunc(h)
	in.wheelRem = [2]float64{v - iv, h - ih}
	if iv != 0 || ih != 0 {
		in.b.Wheel(int(iv), int(ih))
	}
}

// ReleaseAll suelta botones, teclas y modificadores: nunca dejar nada apretado en el PC.
func (in *Injector) ReleaseAll() {
	for b := range in.held {
		in.b.Button(b, false)
	}
	clear(in.held)
	for _, k := range in.down {
		in.b.Key(k, false)
	}
	clear(in.down)
	clear(in.translated)
	for _, ms := range in.extras {
		for _, m := range ms {
			in.b.Key(modKeys[m], false)
		}
	}
	clear(in.extras)
	for m := range in.mods {
		in.b.Key(modKeys[m], false)
	}
	clear(in.mods)
	in.wheelRem = [2]float64{}
}

// --- teclado ---

// winMod: el modificador de Windows que corresponde a uno del protocolo ("" si no tiene).
func winMod(m string, raw bool) string {
	if raw && m == "meta" {
		return "win"
	}
	switch m {
	case "meta", "ctrl":
		return "ctrl"
	case "shift", "alt", "win":
		return m
	}
	return "" // fn
}

func (in *Injector) key(code string, down bool, mods []string, raw bool) {
	defer in.armWatchdog() // al final: así ve el modificador que se acaba de apretar
	if m, ok := modifierCodes[code]; ok {
		wm := winMod(m, raw)
		if wm == "" {
			return
		}
		if down && !in.mods[wm] {
			in.mods[wm] = true
			in.b.Key(modKeys[wm], true)
		}
		if !down && in.mods[wm] {
			delete(in.mods, wm)
			in.b.Key(modKeys[wm], false)
		}
		return
	}
	if !down {
		if in.translated[code] {
			delete(in.translated, code)
			return
		}
		k, ok := in.down[code]
		if !ok {
			return
		}
		in.b.Key(k, false)
		delete(in.down, code)
		ex := in.extras[code]
		for i := len(ex) - 1; i >= 0; i-- {
			in.b.Key(modKeys[ex[i]], false)
		}
		delete(in.extras, code)
		return
	}
	if code == "Delete" && in.holds("ctrl", mods, raw) && in.holds("alt", mods, raw) {
		if !in.translated[code] {
			in.translated[code] = true
			in.b.SecureAttention()
		}
		return
	}
	// Un atajo de Mac con equivalente propio en Windows (⌘⇥ → Alt+Tab, ⌘Q → Alt+F4…).
	if len(mods) > 0 {
		if target, ok := translate(mods, code, raw); ok {
			if _, repeating := in.translated[code]; !repeating {
				in.translated[code] = true
				in.tap(target)
			}
			return
		}
	}
	k, ok := keyCodes[code]
	if !ok {
		logx.Printf("tecla desconocida: %s", code)
		return
	}
	if _, repeating := in.down[code]; !repeating {
		var ex []string
		seen := map[string]bool{}
		for _, m := range mods {
			wm := winMod(m, raw)
			if wm == "" || in.mods[wm] || seen[wm] {
				continue
			}
			seen[wm] = true
			ex = append(ex, wm)
			in.b.Key(modKeys[wm], true)
		}
		in.extras[code] = ex
		in.down[code] = k
	}
	in.b.Key(k, true) // repetido: autorepeat, como un teclado real
}

// holds: el modificador de Windows está apretado, o viene con la tecla.
func (in *Injector) holds(wm string, mods []string, raw bool) bool {
	if in.mods[wm] {
		return true
	}
	for _, m := range mods {
		if winMod(m, raw) == wm {
			return true
		}
	}
	return false
}

// translate: el atajo de Windows que corresponde a uno de Mac. En raw no hay nada que traducir, salvo bloquear.
func translate(mods []string, code string, raw bool) ([]string, bool) {
	combo := comboKey(mods, code)
	if raw {
		if combo == "meta+KeyL" {
			return []string{"lock"}, true
		}
		return nil, false
	}
	t, ok := shortcuts[combo]
	return t, ok
}

func (in *Injector) shortcut(keys []string, raw bool) {
	if len(keys) == 0 {
		return
	}
	last := keys[len(keys)-1]
	mods := keys[:len(keys)-1]
	logx.Printf("atajo %s", strings.Join(keys, "+"))
	if target, ok := translate(mods, last, raw); ok {
		in.tap(target)
		return
	}
	in.key(last, true, mods, raw)
	in.key(last, false, mods, raw)
}

// tap ejecuta un atajo de Windows completo: modificadores abajo, tecla, todo arriba.
func (in *Injector) tap(keys []string) {
	if len(keys) == 1 && keys[0] == "lock" {
		in.b.LockWorkstation()
		return
	}
	last := keys[len(keys)-1]
	k, ok := keyCodes[last]
	if !ok {
		return
	}
	var pressed []Key
	for _, m := range keys[:len(keys)-1] {
		mk := modKeys[m]
		if !in.mods[m] {
			in.b.Key(mk, true)
			pressed = append(pressed, mk)
		}
	}
	in.b.Key(k, true)
	in.b.Key(k, false)
	for i := len(pressed) - 1; i >= 0; i-- {
		in.b.Key(pressed[i], false)
	}
}

func comboKey(mods []string, code string) string {
	ms := append([]string(nil), mods...)
	sort.Strings(ms)
	return strings.Join(ms, "+") + "+" + code
}

func (in *Injector) text(s string, enter bool) {
	// Sin el largo: en el modo VPS puede ser la contraseña de Windows.
	logx.Printf("texto%s", map[bool]string{true: " + Enter", false: ""}[enter])
	var chunk []uint16
	flush := func() {
		for len(chunk) > 0 {
			n := min(len(chunk), 32)
			// No cortar un par sustituto (emoji) entre dos lotes.
			if n < len(chunk) && chunk[n-1] >= 0xD800 && chunk[n-1] < 0xDC00 {
				n--
			}
			in.b.Unicode(chunk[:n])
			chunk = chunk[n:]
		}
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	for _, r := range s {
		switch r {
		case '\n', '\r':
			flush()
			in.tap([]string{"Enter"})
		case '\t':
			flush()
			in.tap([]string{"Tab"})
		default:
			if r >= 0x10000 {
				r -= 0x10000
				chunk = append(chunk, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
			} else {
				chunk = append(chunk, uint16(r))
			}
		}
	}
	flush()
	if enter {
		in.tap([]string{"Enter"})
	}
}

// Red de seguridad: un modificador mantenido 15 s sin otra tecla se suelta solo (un Ctrl trabado convierte
// cada Enter en Ctrl+Enter). Se arma desde el loop y dispara en otra goroutine: el callback lo pasa al dueño.
var heldTimeout = 15 * time.Second

func (in *Injector) armWatchdog() {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.watchdog != nil {
		in.watchdog.Stop()
	}
	if len(in.mods) == 0 || WatchdogPost == nil {
		return
	}
	post := WatchdogPost
	in.watchdog = time.AfterFunc(heldTimeout, func() {
		post(func() {
			if len(in.mods) == 0 {
				return
			}
			logx.Printf("modificadores mantenidos sin actividad: se sueltan")
			for m := range in.mods {
				in.b.Key(modKeys[m], false)
			}
			clear(in.mods)
		})
	})
}

// WatchdogPost ejecuta una función en el loop dueño del inyector (lo fija el host).
var WatchdogPost func(func())
