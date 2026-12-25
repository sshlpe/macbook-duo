//go:build !windows

package platform

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/input"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
	"github.com/sshlpe/macbook-duo/host-win/internal/yuv"
)

// Init no hace nada fuera de Windows.
func Init() error { return nil }

// AttachInputDesktop no hace nada fuera de Windows.
func AttachInputDesktop() {}

// Displays: una pantalla de prueba de 1920×1080. Con DUO_DISPLAYS=2, otra a su izquierda. Para probar lo que pasa
// en una VPS: none (ningún monitor), ghost (el ficticio que queda al cerrar Escritorio remoto, no se puede
// capturar), locked (pantalla de bloqueo) y console (otro monitor, de otro tamaño).
func Displays() []Display {
	switch os.Getenv("DUO_DISPLAYS") {
	case "none":
		return nil
	case "ghost":
		return []Display{{ID: 0, Name: "Pantalla 0", Bounds: input.Rect{W: 1920, H: 1080}, Scale: 1, Primary: true}}
	case "console":
		return []Display{{ID: 5, Name: "Consola", Bounds: input.Rect{W: 1024, H: 768}, Scale: 1, Primary: true}}
	}
	out := []Display{{ID: 1, Name: "Patrón de prueba", Bounds: input.Rect{W: 1920, H: 1080}, Scale: 1, Primary: true}}
	if os.Getenv("DUO_DISPLAYS") == "2" {
		out = append(out, Display{ID: 2, Name: "Patrón 2", Bounds: input.Rect{X: -1280, W: 1280, H: 1024}, Scale: 1})
	}
	return out
}

// Thumbnail: un color liso por monitor.
func Thumbnail(d Display, w int) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, w, max(w*d.Bounds.H/d.Bounds.W, 1)))
	c := color.RGBA{uint8(d.ID * 90), 120, 200, 255}
	for y := range img.Rect.Dy() {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	return img, nil
}

// OpenCapture: un patrón animado a 30 fps (una barra que se mueve y bloques de "texto").
func OpenCapture(d Display) (Capturer, error) {
	if d.ID == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNoDisplay, d.Name)
	}
	if os.Getenv("DUO_DISPLAYS") == "locked" {
		return nil, fmt.Errorf("%w: %s", ErrBlocked, d.Name)
	}
	w, h := d.Bounds.W, d.Bounds.H
	return &testPattern{f: yuv.BGRA{Pix: make([]byte, w*h*4), W: w, H: h, Stride: w * 4}, next: time.Now()}, nil
}

type testPattern struct {
	f    yuv.BGRA
	n    int
	next time.Time
}

func (p *testPattern) Next(timeout time.Duration, fn func(yuv.BGRA)) (bool, error) {
	wait := time.Until(p.next)
	if wait > timeout {
		time.Sleep(timeout)
		return false, nil
	}
	time.Sleep(wait)
	p.next = time.Now().Add(time.Second / 30)
	p.n++
	f := p.f
	bar := (p.n * 12) % f.W
	for y := range f.H {
		for x := range f.W {
			o := y*f.Stride + x*4
			c := byte(235)
			if (y/14)%3 == 0 && x%9 < 5 && (x/300+y/200)%2 == 0 {
				c = 40
			}
			if x >= bar && x < bar+80 {
				f.Pix[o], f.Pix[o+1], f.Pix[o+2] = 220, 120, 30
				continue
			}
			f.Pix[o], f.Pix[o+1], f.Pix[o+2], f.Pix[o+3] = c, c, c, 255
		}
	}
	fn(f)
	return true, nil
}

func (p *testPattern) Close() {}

// NewInputBackend: no inyecta nada; registra en el log lo que haría.
func NewInputBackend() input.Backend { return &logBackend{} }

type logBackend struct{ x, y int }

func (b *logBackend) MoveTo(x, y int)                 { b.x, b.y = x, y }
func (b *logBackend) Button(bt proto.ButtonB, d bool) { logx.Printf("[dev] botón %s %v", bt, d) }
func (b *logBackend) Wheel(v, h int)                  {}
func (b *logBackend) Key(k input.Key, d bool) {
	logx.Printf("[dev] tecla %#x ext=%v %v", k.Scan, k.Ext, d)
}
func (b *logBackend) Unicode(u []uint16)          { logx.Printf("[dev] texto %d unidades", len(u)) }
func (b *logBackend) SecureAttention()            { logx.Printf("[dev] Ctrl+Alt+Supr") }
func (b *logBackend) LockWorkstation()            { logx.Printf("[dev] bloquear") }
func (b *logBackend) CursorPos() (int, int, bool) { return b.x, b.y, true }

// NewClipboard: en memoria.
func NewClipboard() Clipboard { return &memClipboard{} }

type memClipboard struct {
	mu   sync.Mutex
	seq  uint32
	text string
}

func (c *memClipboard) Seq() uint32 { c.mu.Lock(); defer c.mu.Unlock(); return c.seq }
func (c *memClipboard) Text() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text, c.text != ""
}
func (c *memClipboard) SetText(s string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.text = s
	c.seq++
	return true
}

// CursorShapeNow: siempre la flecha.
func CursorShapeNow() string { return "arrow" }

// KeepAwake no hace nada fuera de Windows.
func KeepAwake(bool) {}

// HostName: el nombre de la máquina.
func HostName() string {
	h, _ := os.Hostname()
	return h + " (prueba)"
}

// OpenURL: en desarrollo solo se anota (DUO_OPEN=1 la abre en el navegador).
func OpenURL(u string) error {
	logx.Printf("[dev] página: %s", u)
	if os.Getenv("DUO_OPEN") == "1" {
		return exec.Command("open", u).Start()
	}
	return nil
}

// OpenWindow: en desarrollo, como OpenURL.
func OpenWindow(u string) error { return OpenURL(u) }

// Notify: en desarrollo, al log.
func Notify(title, body string) { logx.Printf("[aviso] %s: %s", title, body) }

// OpenH264Path: el de Homebrew.
func OpenH264Path(string) (string, error) {
	for _, p := range []string{os.Getenv("OPENH264_LIB"), "/opt/homebrew/lib/libopenh264.dylib", "/usr/local/lib/libopenh264.dylib"} {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("falta openh264: brew install openh264")
}

// AtLogon: solo en Windows.
func AtLogon() bool { return false }
