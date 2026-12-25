package platform

// Portapapeles de Windows (solo texto). Todo corre en un hilo propio con una ventana "message-only":
//   - SetClipboardData falla si el portapapeles se abrió sin ventana (OpenClipboard(NULL) + EmptyClipboard
//     deja el dueño en NULL).
//   - El dueño del portapapeles recibe mensajes (WM_DESTROYCLIPBOARD…) por SendMessage: si su hilo no los
//     atiende, la app que los manda se cuelga. Por eso el hilo bombea mensajes siempre.

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
)

var (
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procCreateWindowExW            = user32.NewProc("CreateWindowExW")
	procDefWindowProcW             = user32.NewProc("DefWindowProcW")
	procRegisterClassExW           = user32.NewProc("RegisterClassExW")
	procGetMessageW                = user32.NewProc("GetMessageW")
	procTranslateMessage           = user32.NewProc("TranslateMessage")
	procDispatchMessageW           = user32.NewProc("DispatchMessageW")
	procPostMessageW               = user32.NewProc("PostMessageW")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalSize                 = kernel32.NewProc("GlobalSize")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
	wmApp         = 0x8000
	hwndMessage   = ^uintptr(2) // HWND_MESSAGE = -3
)

type winClipboard struct {
	once sync.Once
	hwnd uintptr
	mu   sync.Mutex
	jobs []func()
}

// NewClipboard arranca el hilo del portapapeles.
func NewClipboard() Clipboard {
	c := &winClipboard{}
	ready := make(chan struct{})
	go c.thread(ready)
	<-ready
	return c
}

var clipWndProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
})

func (c *winClipboard) thread(ready chan struct{}) {
	runtime.LockOSThread() // la ventana y su cola de mensajes son de este hilo
	className, _ := windows.UTF16PtrFromString("TinybookClipboard")
	wc := struct {
		Size, Style                   uint32
		WndProc                       uintptr
		ClsExtra, WndExtra            int32
		Instance, Icon, Cursor, Brush uintptr
		MenuName, ClassName           *uint16
		IconSm                        uintptr
	}{WndProc: clipWndProc, ClassName: className}
	wc.Size = uint32(unsafe.Sizeof(wc))
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	c.hwnd, _, _ = procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, 0, 0)
	if c.hwnd == 0 {
		logx.Printf("portapapeles: no se pudo crear la ventana")
	}
	close(ready)
	var msg struct {
		Hwnd           uintptr
		Message        uint32
		WParam, LParam uintptr
		Time           uint32
		X, Y           int32
		_              uint32
	}
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		if msg.Message == wmApp {
			c.mu.Lock()
			jobs := c.jobs
			c.jobs = nil
			c.mu.Unlock()
			for _, j := range jobs {
				j()
			}
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// run ejecuta f en el hilo del portapapeles y espera.
func (c *winClipboard) run(f func()) {
	done := make(chan struct{})
	c.mu.Lock()
	c.jobs = append(c.jobs, func() { f(); close(done) })
	c.mu.Unlock()
	procPostMessageW.Call(c.hwnd, wmApp, 0, 0)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		logx.Printf("portapapeles: sin respuesta")
	}
}

func (c *winClipboard) open() bool {
	// Otra app puede tenerlo abierto un instante: se reintenta.
	for range 10 {
		if r, _, _ := procOpenClipboard.Call(c.hwnd); r != 0 {
			return true
		}
		time.Sleep(15 * time.Millisecond)
	}
	return false
}

func (c *winClipboard) Seq() uint32 {
	r, _, _ := procGetClipboardSequenceNumber.Call()
	return uint32(r)
}

func (c *winClipboard) Text() (text string, ok bool) {
	c.run(func() {
		if !c.open() {
			return
		}
		defer procCloseClipboard.Call()
		h, _, _ := procGetClipboardData.Call(cfUnicodeText)
		if h == 0 {
			return
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			return
		}
		defer procGlobalUnlock.Call(h)
		// Con el tamaño real: el texto lo puso otro programa y podría no terminar en cero.
		n, _, _ := procGlobalSize.Call(h)
		text, ok = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), n/2)), true //nolint:govet // memoria global de Windows
	})
	return text, ok
}

func (c *winClipboard) SetText(s string) (ok bool) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return false
	}
	c.run(func() {
		if !c.open() {
			return
		}
		defer procCloseClipboard.Call()
		procEmptyClipboard.Call()
		size := uintptr(len(u) * 2)
		h, _, _ := procGlobalAlloc.Call(gmemMoveable, size)
		if h == 0 {
			return
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			procGlobalFree.Call(h)
			return
		}
		copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(u)), u) //nolint:govet // memoria global de Windows
		procGlobalUnlock.Call(h)
		if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
			procGlobalFree.Call(h) // si falla, la memoria sigue siendo nuestra
			return
		}
		ok = true
	})
	return ok
}
