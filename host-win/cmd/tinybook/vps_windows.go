package main

// Modo VPS: el agente, la instalación del servicio y lo que muestra la bandeja mientras está activo.
//
// Archivos: %ProgramFiles%\Tinybook, donde solo escriben los administradores. El servicio corre como SYSTEM: si su
// .exe o sus datos estuvieran en una carpeta del usuario, cualquier programa suyo podría tomar el control del equipo.

import (
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/sshlpe/macbook-duo/host-win/internal/h264"
	"github.com/sshlpe/macbook-duo/host-win/internal/host"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/store"
	"github.com/sshlpe/macbook-duo/host-win/internal/update"
	"github.com/sshlpe/macbook-duo/host-win/internal/vps"
)

const (
	serviceName = "TinybookVPS"
	vpsKey      = `Software\Tinybook\VPS` // en HKLM
	sasKey      = `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`
	sasValue    = "SoftwareSASGeneration"
)

var (
	fService   = flag.Bool("service", false, "uso interno: el servicio del modo VPS")
	fAgent     = flag.Bool("agent", false, "uso interno: el agente del modo VPS")
	fSAS       = flag.Uint64("sas", 0, "uso interno: evento para Ctrl+Alt+Supr")
	fInstall   = flag.Bool("vps-install", false, "activar el modo VPS (como administrador)")
	fUninstall = flag.Bool("vps-uninstall", false, "desactivar el modo VPS (como administrador)")
	fRepair    = flag.Bool("vps-repair", false, "uso interno: registrar y encender el servicio de nuevo (reparar.ps1)")
	fDevices   = flag.Bool("vps-devices", false, "modo VPS: elegir qué teléfonos olvidar (como administrador)")
	fForget    = flag.String("vps-forget", "", "modo VPS: olvidar el teléfono con ese id (como administrador)")
	fSet       = flag.String("vps-set", "", "modo VPS: cambiar una opción, LockOnClose=0 o LockOnIdle=1 (como administrador)")
	fLock      = flag.Bool("vps-lock", false, "con -vps-install: bloquear al cerrar Escritorio remoto")
	fUserDir   = flag.String("vps-userdir", "", "uso interno: carpeta de datos de quien activa el modo VPS")
	fUserExe   = flag.String("vps-userexe", "", "uso interno: el .exe desde donde se activa el modo VPS")
)

// special atiende los modos que no son la app normal. true: ya terminó.
func special() bool {
	switch {
	case *fService:
		runService()
	case *fAgent:
		runAgent()
	case *fInstall, *fUninstall, *fRepair, *fDevices, *fForget != "", *fSet != "":
		initLog(filepath.Join(store.Dir(), "vps"))
		what, err := "activar", error(nil)
		switch {
		case *fInstall:
			err = vpsInstall(*fUserDir, *fUserExe, *fLock)
		case *fUninstall:
			what, err = "desactivar", vpsUninstall()
		case *fRepair:
			what, err = "reparar", vpsRepair()
		case *fSet != "":
			what, err = "cambiar", vpsSet(*fSet)
		default:
			what, err = "cambiar los teléfonos en", vpsForget(*fForget)
		}
		if err != nil {
			logx.Printf("modo VPS: %s: %v", what, err)
			messageBox("No se pudo "+what+" el modo VPS:\n"+err.Error(), windows.MB_OK|windows.MB_ICONERROR)
			os.Exit(1)
		}
		logx.Printf("modo VPS: %s, listo", what)
	case serviceState() != 0:
		runCompanion()
	default:
		return false
	}
	return true
}

func initLog(dir string) { _ = logx.Init(dir, false) }

// vpsDir: de Windows, no de una variable de entorno que alguien pueda cambiar.
func vpsDir() string {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		dir = `C:\Program Files`
	}
	return filepath.Join(dir, "Tinybook")
}

func vpsExe() string  { return filepath.Join(vpsDir(), "Tinybook.exe") }
func vpsData() string { return filepath.Join(vpsDir(), "datos") }

// --- agente ---

// runAgent: el host de siempre, como SYSTEM y sin nada que mostrar en el equipo (nunca abre ventanas).
func runAgent() {
	initLog(filepath.Join(vpsDir(), "log"))
	die := func(format string, args ...any) {
		logx.Printf("agente: "+format, args...)
		os.Exit(1)
	}
	var session uint32
	_ = windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session)
	logx.Printf("agente %s en la sesión %d", version, session)
	if err := platform.Init(); err != nil {
		die("%v", err)
	}
	platform.SecureDesktops = true
	platform.SASEvent = windows.Handle(*fSAS)
	os.Setenv("DUO_STORE_DIR", vpsData())
	store.Machine = true
	lib, err := platform.OpenH264Path(vpsData())
	if err == nil {
		err = h264.Load(lib)
	}
	if err != nil {
		die("openh264: %v", err)
	}
	if !store.Exists(vpsData()) {
		die("faltan los datos en %s", vpsData())
	}
	st, err := store.Open()
	if err != nil {
		die("%v", err)
	}
	server, err := host.ParseServer(st.Server())
	if err != nil {
		die("servidor: %v", err)
	}
	go update.Cleanup(vpsExe())
	if err := writeRepair(); err != nil { // tras actualizarse, el reparador repone la versión nueva
		logx.Printf("reparador: %v", err)
	}
	if vpsString("SelfTest") != "" { // diagnóstico: ¿se puede capturar lo que hay ahora, aunque sea la contraseña?
		done := make(chan struct{})
		go func() {
			defer close(done)
			ok, report := host.SelfTest()
			logx.Printf("autoprueba en la sesión %d: %v: %s", session, ok, report)
		}()
		<-done
	}
	c := newController(server, st)
	if u, ok := c.Updater.(*updater); ok {
		u.relaunch = func() { c.Stop(); os.Exit(exitUpdated) } // el servicio lo abre de nuevo
	}
	var gone atomic.Int64 // cuándo se fue el teléfono (UnixNano); 0: está conectado
	gone.Store(time.Now().UnixNano())
	c.OnStatus = func(s host.Status) {
		if s.Device != "" {
			gone.Store(0)
		} else {
			gone.CompareAndSwap(0, time.Now().UnixNano())
		}
	}
	go c.Loop.Run()
	c.Start()
	lockWhenIdle(session, &gone)
}

// lockWhenIdle bloquea la sesión si quedó abierta y nadie la usa (opción LockOnIdle). No termina.
func lockWhenIdle(session uint32, gone *atomic.Int64) {
	for ; ; time.Sleep(2 * time.Second) {
		if !vpsFlag("LockOnIdle", false) {
			continue
		}
		since := gone.Load()
		i := vps.Idle{
			Phone: since == 0, PhoneGone: time.Since(time.Unix(0, since)), Input: platform.InputIdle(),
			Console: windows.WTSGetActiveConsoleSessionId() == session,
			User:    platform.SessionUser(session) != "", Locked: platform.SessionLocked(session),
		}
		if !i.ShouldLock(idleMargin()) {
			continue
		}
		if err := lockSession(session); err != nil {
			logx.Printf("no se pudo bloquear por inactividad: %v", err)
			time.Sleep(time.Minute)
			continue
		}
		logx.Printf("bloqueada: nadie la usa")
	}
}

// idleMargin: 5 minutos (IdleSeconds lo cambia en las pruebas).
func idleMargin() time.Duration {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, vpsKey, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if v, _, err := k.GetIntegerValue("IdleSeconds"); err == nil && v >= 5 && v <= 86400 {
			return time.Duration(v) * time.Second
		}
	}
	return 5 * time.Minute
}

func newController(server *url.URL, st *store.Store) *host.Controller {
	c := host.NewController(server, st)
	c.Version = version
	c.Updater = makeUpdater()
	return c
}

// --- estado ---

// serviceState: 0 si el modo VPS no está instalado. Con los permisos mínimos: también lo mira un usuario normal.
func serviceState() svc.State {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0
	}
	defer windows.CloseServiceHandle(m)
	name, _ := windows.UTF16PtrFromString(serviceName)
	h, err := windows.OpenService(m, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return 0
	}
	defer windows.CloseServiceHandle(h)
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(h, &st); err != nil {
		return 0
	}
	return svc.State(st.CurrentState)
}

func lockOnClose() bool { return vpsFlag("LockOnClose", true) }

// vpsFlag lee una opción del modo VPS; def si no está.
func vpsFlag(name string, def bool) bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, vpsKey, registry.QUERY_VALUE)
	if err != nil {
		return def
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		return def
	}
	return v != 0
}

// vpsSet cambia una opción. El servicio y el agente la leen cada vez: no hay que reiniciarlos.
func vpsSet(s string) error {
	name, v, _ := strings.Cut(s, "=")
	if (name != "LockOnClose" && name != "LockOnIdle") || (v != "0" && v != "1") {
		return errors.New("opción desconocida: " + s)
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("hace falta permiso de administrador")
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, vpsKey, registry.SET_VALUE)
	if err != nil {
		return errors.New("el modo VPS no está activo")
	}
	defer k.Close()
	return k.SetDWordValue(name, uint32(v[0]-'0'))
}

func vpsString(name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, vpsKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return v
}

// --- instalar y quitar (como administrador) ---

func vpsInstall(userDir, userExe string, lock bool) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("hace falta permiso de administrador")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if userDir == "" {
		userDir = store.Dir()
	}
	if userExe == "" {
		userExe = self
	}
	if !store.Exists(userDir) {
		return errors.New("primero abre Tinybook y empareja tu teléfono")
	}
	if err := removeService(); err != nil { // reinstalación
		return err
	}
	if err := os.MkdirAll(filepath.Join(vpsDir(), "log"), 0o755); err != nil {
		return err
	}
	if !samePath(self, vpsExe()) {
		exe, err := os.ReadFile(self)
		if err != nil {
			return err
		}
		if _, err := os.Stat(vpsExe()); err == nil {
			err = update.Swap(vpsExe(), exe)
		} else {
			err = os.WriteFile(vpsExe(), exe, 0o755)
		}
		if err != nil {
			return fmt.Errorf("copiar el programa: %w", err)
		}
	}
	// Los datos (el secreto del equipo y los teléfonos) los leen solo SYSTEM y los administradores.
	if err := os.MkdirAll(vpsData(), 0o700); err != nil {
		return err
	}
	if err := restrict(vpsData()); err != nil {
		return fmt.Errorf("proteger los datos: %w", err)
	}
	if err := store.Copy(userDir, vpsData(), true); err != nil {
		return fmt.Errorf("copiar tus teléfonos (¿diste el permiso con otra cuenta?): %w", err)
	}
	if _, err := platform.OpenH264Path(vpsData()); err != nil {
		return err
	}
	if err := saveSettings(userDir, userExe, lock); err != nil {
		return err
	}
	if err := createService(); err != nil {
		return err
	}
	if err := writeRepair(); err != nil {
		logx.Printf("modo VPS: sin el ícono para reparar: %v", err)
	}
	setRunExe(vpsExe())
	return nil
}

// createService registra el servicio y lo enciende.
func createService() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.CreateService(serviceName, vpsExe(), mgr.Config{
		StartType: mgr.StartAutomatic, DisplayName: "Tinybook (modo VPS)",
		Description: "Muestra este equipo en tu teléfono aunque nadie haya iniciado sesión.",
	}, "-service")
	if err != nil {
		return fmt.Errorf("crear el servicio: %w", err)
	}
	defer s.Close()
	again := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 2 * time.Second}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{again, again, again}, 60); err != nil {
		_ = s.Delete()
		return fmt.Errorf("recuperación del servicio: %w", err)
	}
	_ = s.SetRecoveryActionsOnNonCrashFailures(true)
	if err := s.Start(); err != nil {
		_ = s.Delete()
		return fmt.Errorf("iniciar el servicio: %w", err)
	}
	return nil
}

func vpsUninstall() error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("hace falta permiso de administrador")
	}
	userDir, userExe := vpsString("UserDir"), vpsString("UserExe")
	if err := removeService(); err != nil {
		return err
	}
	// Los teléfonos emparejados y el servidor vuelven a la app normal. Si falla, los datos del servicio se quedan.
	if store.Exists(vpsData()) && userDir != "" {
		if err := store.Copy(vpsData(), userDir, false); err != nil {
			return fmt.Errorf("devolver tus teléfonos a la app: %w", err)
		}
		_ = store.Remove(vpsData())
	}
	restoreSAS()
	removeRepair()
	if userExe != "" && !samePath(userExe, vpsExe()) {
		if cur, err := os.ReadFile(vpsExe()); err == nil { // puede haberse actualizado mientras tanto
			if _, err := os.Stat(userExe); err == nil {
				_ = update.Swap(userExe, cur)
			}
		}
		setRunExe(userExe)
	}
	_ = registry.DeleteKey(registry.LOCAL_MACHINE, vpsKey)
	return nil
}

func removeService() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		return err
	}
	stopService(s)
	err = s.Delete()
	s.Close()
	if err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return fmt.Errorf("quitar el servicio: %w", err)
	}
	for range 40 { // Windows lo borra cuando se cierra el último que lo mira
		s, err := m.OpenService(serviceName)
		if err != nil {
			return nil
		}
		s.Close()
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("Windows todavía no termina de quitar el servicio anterior; prueba de nuevo en un minuto")
}

func stopService(s *mgr.Service) {
	_, _ = s.Control(svc.Stop)
	for range 40 {
		if st, err := s.Query(); err != nil || st.State == svc.Stopped {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// vpsForget quita teléfonos del servicio (p. ej. uno perdido) sin desactivar el modo VPS. Sin id, pregunta por cada
// uno. El servicio se detiene mientras tanto: así se corta la sesión abierta y no pisa el cambio.
func vpsForget(id string) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("hace falta permiso de administrador")
	}
	if !store.Exists(vpsData()) {
		return errors.New("el modo VPS no está activo")
	}
	os.Setenv("DUO_STORE_DIR", vpsData())
	store.Machine = true
	st, err := store.Open()
	if err != nil {
		return err
	}
	var out []string
	for _, d := range st.Devices() {
		if id != "" {
			if d.DeviceID == id {
				out = append(out, d.DeviceID)
			}
			continue
		}
		r := messageBox("¿Olvidar «"+d.Name+"»?\n\nYa no podrá ver ni controlar este equipo. Para volver a usarlo habrá que emparejarlo de nuevo.", windows.MB_YESNOCANCEL|windows.MB_ICONQUESTION|windows.MB_DEFBUTTON2)
		if r == 6 {
			out = append(out, d.DeviceID)
		} else if r != 7 {
			break
		}
	}
	if len(out) == 0 {
		if id != "" {
			return errors.New("ese teléfono no está emparejado")
		}
		return nil
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return err
	}
	defer s.Close()
	stopService(s)
	if st, err = store.Open(); err == nil { // de nuevo: el agente pudo escribir antes de detenerse
		for _, d := range out {
			err = errors.Join(err, st.Revoke(d))
		}
	}
	logx.Printf("modo VPS: %d teléfonos olvidados", len(out))
	return errors.Join(err, s.Start())
}

func restrict(dir string) error {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}

func saveSettings(userDir, userExe string, lock bool) error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, vpsKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	n := uint32(0)
	if lock {
		n = 1
	}
	if err := errors.Join(k.SetDWordValue("LockOnClose", n), k.SetDWordValue("LockOnIdle", n), k.SetStringValue("UserDir", userDir)); err != nil {
		return err
	}
	if !samePath(userExe, vpsExe()) { // al reinstalar desde la bandeja se conserva el original
		if err := k.SetStringValue("UserExe", userExe); err != nil {
			return err
		}
	}
	// Windows Server pide Ctrl+Alt+Supr antes de la contraseña, y solo deja que lo mande un servicio si esta
	// política lo permite. Se guarda lo que había para dejarlo igual al desactivar.
	p, _, err := registry.CreateKey(registry.LOCAL_MACHINE, sasKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer p.Close()
	old, _, err := p.GetIntegerValue(sasValue)
	if err == nil && old&1 != 0 {
		return nil // ya se permite
	}
	saved := uint32(old)
	if err != nil {
		saved = ^uint32(0) // no existía
	}
	if err := k.SetDWordValue("PrevSAS", saved); err != nil {
		return err
	}
	return p.SetDWordValue(sasValue, uint32(old)|1)
}

func restoreSAS() {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, vpsKey, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	old, _, err := k.GetIntegerValue("PrevSAS")
	if err != nil {
		return // no lo cambiamos nosotros
	}
	p, err := registry.OpenKey(registry.LOCAL_MACHINE, sasKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer p.Close()
	if uint32(old) == ^uint32(0) {
		_ = p.DeleteValue(sasValue)
	} else {
		_ = p.SetDWordValue(sasValue, uint32(old))
	}
}

// setRunExe: qué .exe abre Windows al iniciar sesión, solo si el inicio automático está activo.
func setRunExe(exe string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if _, _, err := k.GetStringValue("Tinybook"); err == nil {
		_ = k.SetStringValue("Tinybook", `"`+exe+`"`)
	}
}

func samePath(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// --- desde la bandeja ---

func elevate(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	params, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, params, nil, windows.SW_SHOWNORMAL)
}

// enableVPS: el menú de la app normal. Esta copia se cierra y queda la del servicio.
func enableVPS(c *host.Controller) {
	if len(c.Store.Devices()) == 0 {
		messageBox("Primero empareja tu teléfono. Después activa el modo VPS.", windows.MB_OK|windows.MB_ICONINFORMATION)
		return
	}
	r := messageBox("El modo VPS deja Tinybook funcionando como servicio de Windows:\n\n"+
		"• Al cerrar Escritorio remoto, la pantalla sigue en tu teléfono.\n"+
		"• Después de reiniciar, puedes iniciar sesión desde el teléfono.\n"+
		"• Tus teléfonos emparejados podrán ver y controlar este equipo siempre, también en la pantalla de contraseña.\n\n"+
		"¿Bloquear el equipo al cerrar Escritorio remoto, y a los 5 minutos de que nadie lo use? Es lo más seguro: escribes tu contraseña desde el teléfono. Tus programas siguen funcionando. Después puedes cambiarlo en el ícono.\n\n"+
		"Sí: activar y bloquear · No: activar sin bloquear · Cancelar", windows.MB_YESNOCANCEL|windows.MB_ICONQUESTION)
	if r != 6 && r != 7 {
		return
	}
	exe, _ := os.Executable()
	if err := elevate("-vps-install", "-vps-lock="+fmt.Sprint(r == 6), "-vps-userdir", store.Dir(), "-vps-userexe", exe); err != nil {
		logx.Printf("modo VPS: no se dio el permiso: %v", err)
		return
	}
	c.Stop() // dos hosts con la misma identidad se quitarían la conexión uno al otro
	next := exe
	if waitService(func(s svc.State) bool { return s == svc.Running }, 90*time.Second) {
		logx.Printf("modo VPS: activo")
		next = vpsExe()
	} else {
		logx.Printf("modo VPS: el servicio no arrancó; sigue la app normal")
	}
	_ = exec.Command(next, "-restarted").Start()
	systray.Quit()
}

func waitService(ok func(svc.State) bool, d time.Duration) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		if ok(serviceState()) {
			return true
		}
	}
	return false
}

// runCompanion: con el modo VPS activo, la app del usuario es solo un ícono: el que transmite es el servicio.
func runCompanion() {
	initLog(store.Dir())
	if !singleInstance(true) {
		return
	}
	logx.Printf("Tinybook %s: modo VPS activo, solo la bandeja", version)
	systray.Run(func() {
		systray.SetTitle("Tinybook")
		status := systray.AddMenuItem("Modo VPS", "")
		status.Disable()
		systray.AddSeparator()
		mClose := systray.AddMenuItemCheckbox("Bloquear al cerrar Escritorio remoto", "", lockOnClose())
		mIdle := systray.AddMenuItemCheckbox("Bloquear a los 5 minutos sin uso", "Sin teléfono conectado y sin mouse ni teclado", vpsFlag("LockOnIdle", false))
		check := func(m *systray.MenuItem, on bool) {
			if on && !m.Checked() {
				m.Check()
			} else if !on && m.Checked() {
				m.Uncheck()
			}
		}
		toggle := func(name string, on bool) { // la marca cambia sola cuando el cambio se guardó
			if err := elevate("-vps-set", name+"="+map[bool]string{true: "1", false: "0"}[on]); err != nil {
				logx.Printf("modo VPS: %v", err)
			}
		}
		systray.AddSeparator()
		mDev := systray.AddMenuItem("Olvidar un teléfono…", "Si lo perdiste o ya no lo usas")
		mOff := systray.AddMenuItem("Desactivar el modo VPS…", "Vuelve a la app normal")
		mLog := systray.AddMenuItem("Abrir el registro (log)", "Para enviarlo si algo falla")
		mQuit := systray.AddMenuItem("Ocultar este ícono", "El servicio sigue funcionando")
		show := func() {
			check(mClose, lockOnClose())
			check(mIdle, vpsFlag("LockOnIdle", false))
			if serviceState() == svc.Running {
				status.SetTitle("Modo VPS activo")
				systray.SetTooltip("Tinybook: modo VPS activo")
				systray.SetIcon(iconIdle)
			} else {
				status.SetTitle("Modo VPS: el servicio está detenido")
				systray.SetTooltip("Tinybook: el servicio está detenido")
				systray.SetIcon(iconOffline)
			}
		}
		show()
		go func() {
			tick := time.NewTicker(3 * time.Second)
			for {
				select {
				case <-tick.C:
					show()
				case <-mClose.ClickedCh:
					toggle("LockOnClose", !lockOnClose())
				case <-mIdle.ClickedCh:
					toggle("LockOnIdle", !vpsFlag("LockOnIdle", false))
				case <-mDev.ClickedCh:
					if err := elevate("-vps-devices"); err != nil {
						logx.Printf("modo VPS: %v", err)
					}
				case <-mLog.ClickedCh:
					_ = exec.Command("notepad.exe", filepath.Join(vpsDir(), "log", "host.log")).Start()
				case <-mQuit.ClickedCh:
					systray.Quit()
					return
				case <-mOff.ClickedCh:
					if !confirm("¿Desactivar el modo VPS?\n\nTinybook vuelve a depender de que la sesión esté abierta y con pantalla.") {
						continue
					}
					next := vpsString("UserExe")
					if err := elevate("-vps-uninstall"); err != nil {
						continue
					}
					// La clave se borra al final: ahí ya están de vuelta los teléfonos.
					if waitService(func(s svc.State) bool { return s == 0 && vpsString("UserDir") == "" }, 60*time.Second) && next != "" {
						_ = exec.Command(next, "-restarted").Start()
						systray.Quit()
						return
					}
				}
			}
		}()
	}, func() {})
}
