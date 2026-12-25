package platform

import (
	"bytes"
	"compress/bzip2"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sshlpe/macbook-duo/host-win/internal/input"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")

	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procEnumDisplayMonitors           = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procSendInput                     = user32.NewProc("SendInput")
	procGetCursorInfo                 = user32.NewProc("GetCursorInfo")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procLockWorkStation               = user32.NewProc("LockWorkStation")
	procGetDpiForMonitor              = shcore.NewProc("GetDpiForMonitor")
	procPowerCreateRequest            = kernel32.NewProc("PowerCreateRequest")
	procPowerSetRequest               = kernel32.NewProc("PowerSetRequest")
	procPowerClearRequest             = kernel32.NewProc("PowerClearRequest")
)

// Init: el proceso trabaja en píxeles físicos en cada monitor (si no, Windows escala las coordenadas y la
// captura y el input no calzan en pantallas con escala distinta de 100 %).
func Init() error {
	const perMonitorAwareV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
	if r, _, err := procSetProcessDpiAwarenessContext.Call(perMonitorAwareV2); r == 0 {
		logx.Printf("SetProcessDpiAwarenessContext: %v", err)
	}
	return nil
}

// --- monitores ---

type monitorInfoEx struct {
	Size    uint32
	Monitor windows.Rect
	Work    windows.Rect
	Flags   uint32
	Device  [32]uint16
}

var (
	enumMu   sync.Mutex
	enumList []Display
	enumCB   = syscall.NewCallback(func(hmon, hdc, rect, data uintptr) uintptr {
		mi := monitorInfoEx{Size: uint32(unsafe.Sizeof(monitorInfoEx{}))}
		if r, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); r == 0 {
			return 1
		}
		var dx, dy uint32 = 96, 96
		procGetDpiForMonitor.Call(hmon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
		dev := windows.UTF16ToString(mi.Device[:])
		id, _ := strconv.Atoi(strings.TrimPrefix(dev, `\\.\DISPLAY`))
		primary := mi.Flags&1 != 0
		name := "Pantalla " + strconv.Itoa(id)
		if primary {
			name += " (principal)"
		}
		r := mi.Monitor
		enumList = append(enumList, Display{ID: id, Name: name, Primary: primary, Scale: float64(dx) / 96,
			Bounds: input.Rect{X: int(r.Left), Y: int(r.Top), W: int(r.Right - r.Left), H: int(r.Bottom - r.Top)}})
		return 1
	})
)

// Displays: los monitores conectados, el principal primero.
func Displays() []Display {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumList = nil
	procEnumDisplayMonitors.Call(0, 0, enumCB, 0)
	out := append([]Display(nil), enumList...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Primary && !out[j].Primary })
	return out
}

// --- input (SendInput) ---

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseMove       = 0x0001
	mouseLeftDown   = 0x0002
	mouseLeftUp     = 0x0004
	mouseRightDown  = 0x0008
	mouseRightUp    = 0x0010
	mouseMiddleDown = 0x0020
	mouseMiddleUp   = 0x0040
	mouseWheel      = 0x0800
	mouseHWheel     = 0x1000
	mouseVirtual    = 0x4000
	mouseAbsolute   = 0x8000

	keyExtended = 0x0001
	keyUp       = 0x0002
	keyUnicode  = 0x0004
	keyScancode = 0x0008

	smXVirtual  = 76
	smYVirtual  = 77
	smCXVirtual = 78
	smCYVirtual = 79
)

// INPUT de 64 bits: type (4) + relleno (4) + unión de 32 bytes.
type rawInput struct {
	Type uint32
	_    uint32
	U    [32]byte
}

type mouseInput struct {
	Dx, Dy    int32
	MouseData uint32
	Flags     uint32
	Time      uint32
	_         uint32
	Extra     uintptr
}

type keybdInput struct {
	Vk, Scan uint16
	Flags    uint32
	Time     uint32
	_        uint32
	Extra    uintptr
}

func mouseEvt(m mouseInput) rawInput {
	r := rawInput{Type: inputMouse}
	*(*mouseInput)(unsafe.Pointer(&r.U[0])) = m
	return r
}

func keyEvt(k keybdInput) rawInput {
	r := rawInput{Type: inputKeyboard}
	*(*keybdInput)(unsafe.Pointer(&r.U[0])) = k
	return r
}

func send(evts ...rawInput) {
	if len(evts) == 0 {
		return
	}
	n, _, err := procSendInput.Call(uintptr(len(evts)), uintptr(unsafe.Pointer(&evts[0])), unsafe.Sizeof(rawInput{}))
	if n == 0 && SecureDesktops { // acaba de aparecer la pantalla de contraseña, o de irse
		AttachInputDesktop()
		n, _, err = procSendInput.Call(uintptr(len(evts)), uintptr(unsafe.Pointer(&evts[0])), unsafe.Sizeof(rawInput{}))
	}
	if int(n) != len(evts) {
		// Bloqueado por UIPI (ventana de administrador en primer plano) o escritorio seguro.
		logInputBlocked(err)
	}
}

var lastBlockedLog time.Time

func logInputBlocked(err error) {
	if time.Since(lastBlockedLog) > 10*time.Second {
		lastBlockedLog = time.Now()
		logx.Printf("SendInput bloqueado (¿ventana de administrador o UAC en primer plano?): %v", err)
	}
}

type sendInputBackend struct{}

// NewInputBackend: el input real, por SendInput.
func NewInputBackend() input.Backend { return sendInputBackend{} }

func metric(i int) int32 {
	r, _, _ := procGetSystemMetrics.Call(uintptr(i))
	return int32(r)
}

func (sendInputBackend) MoveTo(x, y int) {
	vx, vy := metric(smXVirtual), metric(smYVirtual)
	vw, vh := max(metric(smCXVirtual), 2), max(metric(smCYVirtual), 2)
	// Coordenadas absolutas normalizadas (0..65535) sobre el escritorio virtual completo.
	nx := (int64(int32(x)-vx)*65535 + int64(vw-1)/2) / int64(vw-1)
	ny := (int64(int32(y)-vy)*65535 + int64(vh-1)/2) / int64(vh-1)
	send(mouseEvt(mouseInput{Dx: int32(nx), Dy: int32(ny), Flags: mouseMove | mouseAbsolute | mouseVirtual}))
}

func (sendInputBackend) Button(b proto.ButtonB, down bool) {
	var f uint32
	switch b {
	case proto.ButtonBLeft:
		f = map[bool]uint32{true: mouseLeftDown, false: mouseLeftUp}[down]
	case proto.ButtonBRight:
		f = map[bool]uint32{true: mouseRightDown, false: mouseRightUp}[down]
	case proto.ButtonBMiddle:
		f = map[bool]uint32{true: mouseMiddleDown, false: mouseMiddleUp}[down]
	}
	send(mouseEvt(mouseInput{Flags: f}))
}

func (sendInputBackend) Wheel(v, h int) {
	var evts []rawInput
	if v != 0 {
		evts = append(evts, mouseEvt(mouseInput{MouseData: uint32(int32(v)), Flags: mouseWheel}))
	}
	if h != 0 {
		evts = append(evts, mouseEvt(mouseInput{MouseData: uint32(int32(h)), Flags: mouseHWheel}))
	}
	send(evts...)
}

func (sendInputBackend) Key(k input.Key, down bool) {
	f := uint32(keyScancode)
	if k.Ext {
		f |= keyExtended
	}
	if !down {
		f |= keyUp
	}
	send(keyEvt(keybdInput{Scan: k.Scan, Flags: f}))
}

func (sendInputBackend) Unicode(units []uint16) {
	evts := make([]rawInput, 0, len(units)*2)
	for _, u := range units {
		evts = append(evts, keyEvt(keybdInput{Scan: u, Flags: keyUnicode}), keyEvt(keybdInput{Scan: u, Flags: keyUnicode | keyUp}))
	}
	send(evts...)
}

func (sendInputBackend) LockWorkstation() { procLockWorkStation.Call() }

// SecureAttention: Ctrl+Alt+Supr no se puede inyectar; en el modo VPS lo manda el servicio.
func (sendInputBackend) SecureAttention() {
	if SASEvent == 0 {
		logx.Printf("Ctrl+Alt+Supr: solo se puede en el modo VPS")
		return
	}
	if err := windows.SetEvent(SASEvent); err != nil {
		logx.Printf("Ctrl+Alt+Supr: %v", err)
	}
}

func (sendInputBackend) CursorPos() (int, int, bool) {
	AttachInputDesktop() // se llama 20 veces por segundo desde el loop: sigue al escritorio visible
	var p struct{ X, Y int32 }
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return int(p.X), int(p.Y), r != 0
}

// --- cursor ---

var (
	cursorOnce   sync.Once
	cursorShapes map[uintptr]string
)

// CursorShapeNow: la forma del cursor del sistema, con los nombres de la PWA. Las apps que usan los
// cursores estándar (casi todas, navegadores incluidos) comparten estos handles.
func CursorShapeNow() string {
	cursorOnce.Do(func() {
		cursorShapes = map[uintptr]string{}
		for id, name := range map[uintptr]string{32512: "arrow", 32513: "ibeam", 32649: "hand", 32644: "resize-ew", 32645: "resize-ns"} {
			if h, _, _ := procLoadCursorW.Call(0, id); h != 0 {
				cursorShapes[h] = name
			}
		}
	})
	var ci struct {
		Size, Flags uint32
		Cursor      uintptr
		X, Y        int32
	}
	ci.Size = uint32(unsafe.Sizeof(ci))
	if r, _, _ := procGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); r == 0 {
		return "arrow"
	}
	if s, ok := cursorShapes[ci.Cursor]; ok {
		return s
	}
	return "arrow"
}

// --- energía ---

var (
	powerMu  sync.Mutex
	powerReq uintptr
)

// KeepAwake: mientras hay sesión, ni el PC se duerme ni la pantalla se apaga (si no, el video se corta).
func KeepAwake(on bool) {
	if on && SecureDesktops { // en la pantalla de contraseña el monitor se apaga al minuto: un movimiento lo enciende
		AttachInputDesktop()
		send(mouseEvt(mouseInput{Dx: 1, Flags: mouseMove}), mouseEvt(mouseInput{Dx: -1, Flags: mouseMove}))
	}
	powerMu.Lock()
	defer powerMu.Unlock()
	if powerReq == 0 {
		reason, _ := windows.UTF16PtrFromString("Tinybook: hay un teléfono conectado")
		ctx := struct {
			Version uint32
			Flags   uint32
			Reason  *uint16
			_       [16]byte
		}{Version: 0, Flags: 1, Reason: reason} // POWER_REQUEST_CONTEXT_SIMPLE_STRING
		h, _, err := procPowerCreateRequest.Call(uintptr(unsafe.Pointer(&ctx)))
		if h == 0 || h == uintptr(windows.InvalidHandle) {
			logx.Printf("PowerCreateRequest: %v", err)
			return
		}
		powerReq = h
	}
	for _, kind := range []uintptr{0, 1} { // PowerRequestDisplayRequired, PowerRequestSystemRequired
		if on {
			procPowerSetRequest.Call(powerReq, kind)
		} else {
			procPowerClearRequest.Call(powerReq, kind)
		}
	}
}

// HostName: el nombre del PC.
func HostName() string {
	h, err := os.Hostname()
	if err != nil {
		return "PC"
	}
	return h
}

// OpenURL abre la URL con el navegador predeterminado.
func OpenURL(u string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(u)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

// OpenWindow muestra una página local en una ventana propia, sin barra de dirección ni pestañas: el modo app de
// Edge, que viene con Windows 10 y 11 (o el de Chrome). Con un perfil aparte, para que no se mezcle con el
// navegador de la persona ni le aparezcan sus extensiones. Sin ninguno de los dos, el navegador predeterminado.
func OpenWindow(u string) error {
	profile := filepath.Join(os.Getenv("LOCALAPPDATA"), "Tinybook", "ventana")
	for _, app := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			dir := os.Getenv(env)
			if dir == "" {
				continue
			}
			exe := filepath.Join(dir, app)
			if _, err := os.Stat(exe); err != nil {
				continue
			}
			cmd := exec.Command(exe, AppWindowArgs(u, profile)...)
			if err := cmd.Start(); err != nil {
				logx.Printf("ventana: %s: %v", exe, err)
				continue
			}
			go func() { _ = cmd.Wait() }()
			logx.Printf("ventana: %s", filepath.Base(exe))
			return nil
		}
	}
	logx.Printf("ventana: sin Edge ni Chrome, se usa el navegador predeterminado")
	return OpenURL(u)
}

// Notify: por ahora solo al log (el ícono de la bandeja cambia de color al conectar).
func Notify(title, body string) { logx.Printf("[aviso] %s: %s", title, body) }

// --- openh264 ---

const (
	openH264Name    = "openh264-2.7.0-win64.dll"
	openH264URL     = "http://ciscobinary.openh264.org/openh264-2.7.0-win64.dll.bz2"
	openH264BZ2Hash = "7073fda55e904ac515f787d9728c4bcf9965ec7c91c9f84eae3f260ef9b9b37c"
	openH264DLLHash = "0ef5e7f3b38753b15c13afa0418d4d7805fa228e6adfd3e425bbf758cff1c288"
)

// OpenH264Path devuelve la DLL de openh264: junto al .exe, en la carpeta de datos, o descargada de Cisco.
// Se descarga del sitio de Cisco (no se distribuye con la app) porque así la cubre su licencia de patentes
// de H.264; el hash fijo protege contra un binario alterado aunque la descarga sea por http.
func OpenH264Path(dataDir string) (string, error) {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), openH264Name)
		if ok, _ := fileHash(p, openH264DLLHash); ok {
			return p, nil
		}
	}
	p := filepath.Join(dataDir, openH264Name)
	if ok, _ := fileHash(p, openH264DLLHash); ok {
		return p, nil
	}
	logx.Printf("descargando openh264 de Cisco…")
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(openH264URL)
	if err != nil {
		return "", fmt.Errorf("no se pudo descargar openh264: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("descarga de openh264: HTTP %d", resp.StatusCode)
	}
	bz, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	if h := sha256.Sum256(bz); hex.EncodeToString(h[:]) != openH264BZ2Hash {
		return "", fmt.Errorf("openh264 descargado con hash inesperado")
	}
	dll, err := io.ReadAll(bzip2.NewReader(bytes.NewReader(bz)))
	if err != nil {
		return "", err
	}
	if h := sha256.Sum256(dll); hex.EncodeToString(h[:]) != openH264DLLHash {
		return "", fmt.Errorf("openh264 descomprimido con hash inesperado")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, dll, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}
	logx.Printf("openh264 listo en %s", p)
	return p, nil
}

func fileHash(path, want string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]) == want, nil
}
