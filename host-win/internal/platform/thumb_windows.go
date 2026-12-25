package platform

// Miniaturas de los monitores, por GDI y no por DXGI: el monitor que se está transmitiendo ya tiene su
// duplicación abierta y no admite otra en el mismo proceso. Para una imagen fija de 360 px alcanza.

import (
	"fmt"
	"image"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modGDI32 = windows.NewLazySystemDLL("gdi32.dll")

	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC = modGDI32.NewProc("CreateCompatibleDC")
	procDeleteDC           = modGDI32.NewProc("DeleteDC")
	procCreateDIBSection   = modGDI32.NewProc("CreateDIBSection")
	procSelectObject       = modGDI32.NewProc("SelectObject")
	procDeleteObject       = modGDI32.NewProc("DeleteObject")
	procSetStretchBltMode  = modGDI32.NewProc("SetStretchBltMode")
	procStretchBlt         = modGDI32.NewProc("StretchBlt")
	procGdiFlush           = modGDI32.NewProc("GdiFlush")
)

type bitmapInfoHeader struct {
	Size                   uint32
	Width, Height          int32
	Planes, BitCount       uint16
	Compression, SizeImage uint32
	XPels, YPels           int32
	ClrUsed, ClrImportant  uint32
}

// Thumbnail: lo que muestra el monitor ahora, reducido a w píxeles de ancho.
func Thumbnail(d Display, w int) (image.Image, error) {
	const (
		halftone = 4          // promedia al reducir (si no, el texto queda en puntos sueltos)
		srcCopy  = 0x00CC0020 // SRCCOPY
	)
	b := d.Bounds
	if b.W <= 0 || b.H <= 0 {
		return nil, fmt.Errorf("monitor sin tamaño")
	}
	h := max(w*b.H/b.W, 1)
	if SecureDesktops {
		runtime.LockOSThread() // sin soltarlo: al terminar la goroutine, Go descarta el hilo
		AttachInputDesktop()
	}
	screen, _, _ := procGetDC.Call(0) // todo el escritorio virtual: el origen puede ser negativo
	if screen == 0 {
		return nil, fmt.Errorf("GetDC falló")
	}
	defer procReleaseDC.Call(0, screen)
	mem, _, _ := procCreateCompatibleDC.Call(screen)
	if mem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC falló")
	}
	defer procDeleteDC.Call(mem)

	bi := bitmapInfoHeader{Width: int32(w), Height: int32(-h), Planes: 1, BitCount: 32} // alto negativo: de arriba a abajo
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil, fmt.Errorf("CreateDIBSection falló")
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(mem, bmp)
	defer procSelectObject.Call(mem, old)

	procSetStretchBltMode.Call(mem, halftone)
	if r, _, err := procStretchBlt.Call(mem, 0, 0, uintptr(w), uintptr(h),
		screen, uintptr(b.X), uintptr(b.Y), uintptr(b.W), uintptr(b.H), srcCopy); r == 0 {
		return nil, fmt.Errorf("StretchBlt: %v", err) // escritorio seguro: UAC o pantalla de bloqueo
	}
	procGdiFlush.Call()

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	src := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i < len(src); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	return img, nil
}
