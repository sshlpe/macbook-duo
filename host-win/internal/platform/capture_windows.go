package platform

// Captura con DXGI Desktop Duplication: la GPU entrega solo cuando la pantalla cambia, sin el cursor (la
// PWA lo dibuja aparte). Cada cuadro se copia a una textura de staging y se lee mapeada, sin copias extra.
// Llamadas COM por vtable (índices verificados contra los headers de Windows y kirides/go-d3d).

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sshlpe/macbook-duo/host-win/internal/yuv"
)

var (
	modDXGI  = windows.NewLazySystemDLL("dxgi.dll")
	modD3D11 = windows.NewLazySystemDLL("d3d11.dll")

	procCreateDXGIFactory1 = modDXGI.NewProc("CreateDXGIFactory1")
	procD3D11CreateDevice  = modD3D11.NewProc("D3D11CreateDevice")

	iidFactory1  = windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	iidOutput1   = windows.GUID{Data1: 0x00cddea8, Data2: 0x939b, Data3: 0x4b83, Data4: [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}}
	iidTexture2D = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
)

// Índices de vtable.
const (
	vtQueryInterface = 0
	vtRelease        = 2
	// IDXGIFactory1
	vtEnumAdapters1 = 12
	// IDXGIAdapter
	vtEnumOutputs = 7
	// IDXGIOutput / IDXGIOutput1
	vtOutputGetDesc   = 7
	vtDuplicateOutput = 22
	// IDXGIOutputDuplication
	vtAcquireNextFrame = 8
	vtReleaseFrame     = 14
	// ID3D11Device
	vtCreateTexture2D = 5
	// ID3D11DeviceContext
	vtMap          = 14
	vtUnmap        = 15
	vtCopyResource = 47
	// ID3D11Texture2D
	vtTexGetDesc = 10
)

const (
	dxgiErrorNotFound    = 0x887A0002
	dxgiErrorWaitTimeout = 0x887A0027
	dxgiErrorAccessLost  = 0x887A0026
	dxgiErrorSessionGone = 0x887A0028 // DXGI_ERROR_SESSION_DISCONNECTED
	eAccessDenied        = 0x80070005
	d3dDriverTypeUnknown = 0
	d3d11SDKVersion      = 7
	d3d11BGRASupport     = 0x20
	d3d11UsageStaging    = 3
	d3d11CPUAccessRead   = 0x20000
	d3d11MapRead         = 1
)

// comCall llama al método index de un objeto COM. uintptrescapes: ver dyn.Call.
//
//go:uintptrescapes
func comCall(obj uintptr, index int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(index)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

func release(obj uintptr) {
	if obj != 0 {
		comCall(obj, vtRelease)
	}
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

type outputDesc struct {
	DeviceName         [32]uint16
	DesktopCoordinates windows.Rect
	AttachedToDesktop  int32
	Rotation           uint32
	Monitor            windows.Handle
}

type frameInfo struct {
	LastPresentTime           int64
	LastMouseUpdateTime       int64
	AccumulatedFrames         uint32
	RectsCoalesced            int32
	ProtectedContentMaskedOut int32
	PointerX, PointerY        int32
	PointerVisible            int32
	TotalMetadataBufferSize   uint32
	PointerShapeBufferSize    uint32
}

type texture2DDesc struct {
	Width, Height, MipLevels, ArraySize, Format uint32
	SampleCount, SampleQuality                  uint32
	Usage, BindFlags, CPUAccessFlags, MiscFlags uint32
}

type mappedSubresource struct {
	Data       uintptr
	RowPitch   uint32
	DepthPitch uint32
}

type dxgiCapture struct {
	device, context, dup uintptr
	staging              uintptr
	stagingW, stagingH   uint32
	name                 string
	presented            bool // ya llegó un cuadro con imagen nueva
}

// findOutput busca la salida DXGI (y su adaptador) del monitor con esas coordenadas de escritorio.
// En laptops con dos GPU, la pantalla interna suele colgar de la integrada: hay que duplicarla desde ella.
func findOutput(bounds windows.Rect) (adapter, output uintptr, desc outputDesc, err error) {
	var factory uintptr
	if hr, _, _ := procCreateDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidFactory1)), uintptr(unsafe.Pointer(&factory))); failed(hr) {
		return 0, 0, desc, fmt.Errorf("CreateDXGIFactory1: %#x", uint32(hr))
	}
	defer release(factory)
	for ai := uint32(0); ; ai++ {
		var a uintptr
		if hr := comCall(factory, vtEnumAdapters1, uintptr(ai), uintptr(unsafe.Pointer(&a))); hr == dxgiErrorNotFound || failed(hr) {
			break
		}
		for oi := uint32(0); ; oi++ {
			var o uintptr
			if hr := comCall(a, vtEnumOutputs, uintptr(oi), uintptr(unsafe.Pointer(&o))); hr == dxgiErrorNotFound || failed(hr) {
				break
			}
			var d outputDesc
			comCall(o, vtOutputGetDesc, uintptr(unsafe.Pointer(&d)))
			if d.DesktopCoordinates == bounds {
				return a, o, d, nil
			}
			release(o)
		}
		release(a)
	}
	return 0, 0, desc, fmt.Errorf("%w: no hay salida DXGI para el monitor %v", ErrNoDisplay, bounds)
}

// OpenCapture abre la duplicación del monitor.
func OpenCapture(d Display) (Capturer, error) {
	b := d.Bounds
	adapter, output, desc, err := findOutput(windows.Rect{Left: int32(b.X), Top: int32(b.Y), Right: int32(b.X + b.W), Bottom: int32(b.Y + b.H)})
	if err != nil {
		return nil, err
	}
	defer release(adapter)
	defer release(output)

	c := &dxgiCapture{name: windows.UTF16ToString(desc.DeviceName[:])}
	var level uint32
	hr, _, _ := procD3D11CreateDevice.Call(adapter, d3dDriverTypeUnknown, 0, d3d11BGRASupport, 0, 0, d3d11SDKVersion,
		uintptr(unsafe.Pointer(&c.device)), uintptr(unsafe.Pointer(&level)), uintptr(unsafe.Pointer(&c.context)))
	if failed(hr) {
		return nil, fmt.Errorf("D3D11CreateDevice: %#x", uint32(hr))
	}
	var out1 uintptr
	if hr := comCall(output, vtQueryInterface, uintptr(unsafe.Pointer(&iidOutput1)), uintptr(unsafe.Pointer(&out1))); failed(hr) {
		c.Close()
		return nil, fmt.Errorf("IDXGIOutput1: %#x", uint32(hr))
	}
	defer release(out1)
	if hr := comCall(out1, vtDuplicateOutput, c.device, uintptr(unsafe.Pointer(&c.dup))); failed(hr) {
		c.Close()
		switch uint32(hr) {
		case eAccessDenied: // escritorio seguro: UAC, pantalla de bloqueo
			return nil, fmt.Errorf("%w: DuplicateOutput %s: %#x", ErrBlocked, c.name, uint32(hr))
		case dxgiErrorSessionGone:
			return nil, fmt.Errorf("%w: DuplicateOutput %s: %#x", ErrNoDisplay, c.name, uint32(hr))
		}
		// DXGI_ERROR_UNSUPPORTED: GPU equivocada.
		return nil, fmt.Errorf("DuplicateOutput %s: %#x", c.name, uint32(hr))
	}
	return c, nil
}

func (c *dxgiCapture) Next(timeout time.Duration, fn func(yuv.BGRA)) (bool, error) {
	var info frameInfo
	var res uintptr
	hr := comCall(c.dup, vtAcquireNextFrame, uintptr(timeout.Milliseconds()), uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&res)))
	if hr == dxgiErrorWaitTimeout {
		return false, nil
	}
	if hr == dxgiErrorAccessLost {
		return false, ErrAccessLost
	}
	if failed(hr) {
		return false, fmt.Errorf("%w: AcquireNextFrame %#x", ErrAccessLost, uint32(hr))
	}
	// Solo se movió el mouse: no hay imagen nueva. Al abrir sí se usa: con la pantalla quieta, el primer cuadro
	// puede venir así y no habría otro hasta que algo cambie.
	if info.LastPresentTime != 0 {
		c.presented = true
	} else if c.presented {
		release(res)
		comCall(c.dup, vtReleaseFrame)
		return false, nil
	}
	var tex uintptr
	hr = comCall(res, vtQueryInterface, uintptr(unsafe.Pointer(&iidTexture2D)), uintptr(unsafe.Pointer(&tex)))
	release(res)
	if failed(hr) {
		comCall(c.dup, vtReleaseFrame)
		return false, fmt.Errorf("textura del cuadro: %#x", uint32(hr))
	}
	var desc texture2DDesc
	comCall(tex, vtTexGetDesc, uintptr(unsafe.Pointer(&desc)))
	if err := c.ensureStaging(desc); err != nil {
		release(tex)
		comCall(c.dup, vtReleaseFrame)
		return false, err
	}
	comCall(c.context, vtCopyResource, c.staging, tex)
	release(tex)
	comCall(c.dup, vtReleaseFrame) // se suelta antes de leer: la copia ya está en la cola de la GPU

	var m mappedSubresource
	if hr := comCall(c.context, vtMap, c.staging, 0, d3d11MapRead, 0, uintptr(unsafe.Pointer(&m))); failed(hr) {
		return false, fmt.Errorf("Map: %#x", uint32(hr))
	}
	pix := unsafe.Slice((*byte)(unsafe.Pointer(m.Data)), int(m.RowPitch)*int(desc.Height)) //nolint:govet // memoria de la GPU
	fn(yuv.BGRA{Pix: pix, W: int(desc.Width), H: int(desc.Height), Stride: int(m.RowPitch)})
	comCall(c.context, vtUnmap, c.staging, 0)
	return true, nil
}

func (c *dxgiCapture) ensureStaging(src texture2DDesc) error {
	if c.staging != 0 && c.stagingW == src.Width && c.stagingH == src.Height {
		return nil
	}
	release(c.staging)
	c.staging = 0
	d := src
	d.MipLevels, d.ArraySize, d.SampleCount, d.SampleQuality = 1, 1, 1, 0
	d.Usage, d.BindFlags, d.CPUAccessFlags, d.MiscFlags = d3d11UsageStaging, 0, d3d11CPUAccessRead, 0
	if hr := comCall(c.device, vtCreateTexture2D, uintptr(unsafe.Pointer(&d)), 0, uintptr(unsafe.Pointer(&c.staging))); failed(hr) {
		return fmt.Errorf("textura de staging %dx%d: %#x", d.Width, d.Height, uint32(hr))
	}
	c.stagingW, c.stagingH = src.Width, src.Height
	return nil
}

func (c *dxgiCapture) Close() {
	release(c.staging)
	release(c.dup)
	release(c.context)
	release(c.device)
	c.staging, c.dup, c.context, c.device = 0, 0, 0, 0
}
