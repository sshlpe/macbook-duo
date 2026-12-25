package main

// Modo VPS, el servicio. Corre como SYSTEM en la sesión 0 (sin pantalla) y no habla con el teléfono: vigila las
// sesiones de Windows, lleva a la consola la que deja Escritorio remoto al cerrarse, y mantiene un agente
// (este mismo .exe con -agent) en la sesión que hay que transmitir.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"

	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
	"github.com/sshlpe/macbook-duo/host-win/internal/platform"
	"github.com/sshlpe/macbook-duo/host-win/internal/vps"
)

// exitUpdated: el agente instaló una versión nueva; el servicio se reinicia para usarla.
const exitUpdated = 75

var (
	procSendSAS = windows.NewLazySystemDLL("sas.dll").NewProc("SendSAS")
)

func runService() {
	initLog(filepath.Join(vpsDir(), "log", "servicio"))
	logx.Printf("servicio %s arrancando", version)
	if err := svc.Run(serviceName, &supervisor{agentSession: vps.NoConsole}); err != nil {
		logx.Printf("servicio: %v", err)
		os.Exit(1)
	}
}

type supervisor struct {
	job, sas     windows.Handle
	agent        windows.Handle
	agentSession uint32
	startedAt    time.Time
	retryAt      time.Time
	backoff      time.Duration
	goneSince    time.Time // desde cuándo está desconectada la sesión que hay que mover
	moveRetry    time.Time
	held         uint32 // sesión que no se pudo bloquear: no se lleva a la consola hasta que alguien entre en ella
	heldAt       time.Time
}

func (s *supervisor) Execute(_ []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	if err := s.init(); err != nil {
		logx.Printf("servicio: %v", err)
		return true, 1
	}
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown | svc.AcceptSessionChange}
	status <- running
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	s.step()
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- running
			case svc.Stop, svc.Shutdown:
				logx.Printf("servicio: detenido")
				status <- svc.Status{State: svc.StopPending}
				s.stopAgent("se detiene el servicio")
				return false, 0
			case svc.SessionChange:
				s.step()
			}
		case <-tick.C:
			s.step()
		}
	}
}

func (s *supervisor) init() error {
	// Si el servicio muere, Windows cierra también al agente.
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("CreateJobObject: %w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return fmt.Errorf("SetInformationJobObject: %w", err)
	}
	s.job = job
	// Sin nombre y heredado por el agente: ningún otro proceso puede pedir Ctrl+Alt+Supr.
	sa := windows.SecurityAttributes{InheritHandle: 1}
	sa.Length = uint32(unsafe.Sizeof(sa))
	if s.sas, err = windows.CreateEvent(&sa, 0, 0, nil); err != nil {
		return fmt.Errorf("CreateEvent: %w", err)
	}
	go func() {
		for {
			if r, err := windows.WaitForSingleObject(s.sas, windows.INFINITE); err != nil || r != windows.WAIT_OBJECT_0 {
				return
			}
			if err := procSendSAS.Find(); err != nil {
				logx.Printf("Ctrl+Alt+Supr: %v", err)
				continue
			}
			procSendSAS.Call(0) // FALSE: lo manda un servicio
			logx.Printf("Ctrl+Alt+Supr enviado")
		}
	}()
	return nil
}

func (s *supervisor) step() {
	if s.agent != 0 {
		if r, _ := windows.WaitForSingleObject(s.agent, 0); r == windows.WAIT_OBJECT_0 {
			var code uint32
			_ = windows.GetExitCodeProcess(s.agent, &code)
			windows.CloseHandle(s.agent)
			s.agent = 0
			if code == exitUpdated {
				logx.Printf("servicio: versión nueva instalada, se reinicia")
				os.Exit(1) // las acciones de recuperación lo vuelven a abrir, ya con el .exe nuevo
			}
			if time.Since(s.startedAt) > time.Minute {
				s.backoff = 0
			}
			s.backoff = min(max(s.backoff*2, 2*time.Second), 30*time.Second)
			s.retryAt = time.Now().Add(s.backoff)
			logx.Printf("servicio: el agente terminó (código %d); se abre de nuevo en %v", code, s.backoff)
		}
	}
	console := windows.WTSGetActiveConsoleSessionId()
	list, err := sessions()
	if err != nil {
		logx.Printf("servicio: sesiones: %v", err)
		return
	}
	plan, ok := vps.Decide(list, console, s.agentSession)
	if !ok {
		return
	}
	if s.held != 0 && plan.Session == s.held {
		if plan.Move {
			plan = vps.Plan{Session: console}
		} else if time.Since(s.heldAt) > 10*time.Second {
			s.held = 0
		}
	}
	if plan.Move {
		// Un momento de espera: puede ser un corte de red, y Escritorio remoto se reconecta solo.
		if s.goneSince.IsZero() {
			s.goneSince = time.Now()
		}
		if time.Since(s.goneSince) < 2*time.Second || time.Now().Before(s.moveRetry) {
			return
		}
		s.goneSince = time.Time{}
		if err := moveToConsole(plan.Session); err != nil {
			s.moveRetry = time.Now().Add(30 * time.Second)
			logx.Printf("servicio: no se pudo llevar la sesión %d a la consola: %v", plan.Session, err)
			plan.Session = console // al menos se ve la pantalla de contraseña, que lleva a la misma sesión
		} else {
			logx.Printf("servicio: sesión %d llevada a la consola", plan.Session)
			if lockOnClose() {
				if err := lockSession(plan.Session); err != nil {
					// Mejor sin pantalla que abierto: queda la de contraseña, que lleva a la misma sesión.
					logx.Printf("servicio: no se pudo bloquear, se desconecta: %v", err)
					s.held, s.heldAt = plan.Session, time.Now()
					if err := platform.DisconnectSession(plan.Session); err != nil {
						logx.Printf("servicio: desconectar: %v", err)
					}
					return
				}
			}
		}
	} else {
		s.goneSince = time.Time{}
	}
	if s.agent != 0 && s.agentSession != plan.Session {
		s.stopAgent(fmt.Sprintf("la pantalla pasa a la sesión %d", plan.Session))
		s.retryAt = time.Time{}
	}
	if s.agent == 0 && !time.Now().Before(s.retryAt) {
		if err := s.startAgent(plan.Session); err != nil {
			s.retryAt = time.Now().Add(5 * time.Second)
			logx.Printf("servicio: no se pudo abrir el agente en la sesión %d: %v", plan.Session, err)
		}
	}
}

func (s *supervisor) startAgent(session uint32) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var own, tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &own); err != nil {
		return fmt.Errorf("OpenProcessToken: %w", err)
	}
	defer own.Close()
	if err := windows.DuplicateTokenEx(own, windows.TOKEN_ALL_ACCESS, nil, windows.SecurityImpersonation, windows.TokenPrimary, &tok); err != nil {
		return fmt.Errorf("DuplicateTokenEx: %w", err)
	}
	defer tok.Close()
	// SYSTEM, pero en la sesión que se transmite.
	if err := windows.SetTokenInformation(tok, windows.TokenSessionId, (*byte)(unsafe.Pointer(&session)), 4); err != nil {
		return fmt.Errorf("TokenSessionId: %w", err)
	}
	h, err := spawn(tok, windows.ComposeCommandLine([]string{exe, "-agent", "-sas", fmt.Sprint(uint64(s.sas))}), true, s.job)
	if err != nil {
		return err
	}
	s.agent, s.agentSession, s.startedAt = h, session, time.Now()
	logx.Printf("servicio: agente en la sesión %d", session)
	return nil
}

func (s *supervisor) stopAgent(why string) {
	if s.agent == 0 {
		return
	}
	logx.Printf("servicio: cierra el agente: %s", why)
	_ = windows.TerminateProcess(s.agent, 0)
	_, _ = windows.WaitForSingleObject(s.agent, 5000)
	windows.CloseHandle(s.agent)
	s.agent = 0
}

// spawn abre un proceso en el escritorio de la sesión del token. Con job, queda atado a él antes de ejecutar nada.
func spawn(tok windows.Token, cmdline string, inherit bool, job windows.Handle) (windows.Handle, error) {
	cl, err := windows.UTF16PtrFromString(cmdline)
	if err != nil {
		return 0, err
	}
	desk, _ := windows.UTF16PtrFromString(`winsta0\default`)
	si := windows.StartupInfo{Desktop: desk}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	flags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED)
	if err := windows.CreateProcessAsUser(tok, nil, cl, nil, nil, inherit, flags, nil, nil, &si, &pi); err != nil {
		return 0, fmt.Errorf("CreateProcessAsUser: %w", err)
	}
	defer windows.CloseHandle(pi.Thread)
	if job != 0 {
		if err := windows.AssignProcessToJobObject(job, pi.Process); err != nil {
			_ = windows.TerminateProcess(pi.Process, 1)
			windows.CloseHandle(pi.Process)
			return 0, fmt.Errorf("AssignProcessToJobObject: %w", err)
		}
	}
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Process)
		return 0, fmt.Errorf("ResumeThread: %w", err)
	}
	return pi.Process, nil
}

func sessions() ([]vps.Session, error) {
	var p *windows.WTS_SESSION_INFO
	var n uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &p, &n); err != nil {
		return nil, err
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(p)))
	out := make([]vps.Session, 0, n)
	for _, w := range unsafe.Slice(p, n) {
		st := vps.Other
		switch w.State {
		case windows.WTSActive:
			st = vps.Active
		case windows.WTSDisconnected:
			st = vps.Disconnected
		}
		out = append(out, vps.Session{ID: w.SessionID, State: st, User: platform.SessionUser(w.SessionID)})
	}
	return out, nil
}

func system32(name string) string {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		dir = `C:\Windows\System32`
	}
	return filepath.Join(dir, name)
}

func moveToConsole(id uint32) error {
	cmd := exec.Command(system32("tscon.exe"), fmt.Sprint(id), "/dest:console")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("tscon: %w %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// lockSession bloquea la sesión, como Win+L, y comprueba que haya quedado así.
func lockSession(id uint32) error {
	var err error
	for range 3 {
		if err = askLock(id); err == nil {
			for range 20 {
				if platform.SessionLocked(id) {
					return nil
				}
				time.Sleep(100 * time.Millisecond)
			}
			err = errors.New("Windows no la bloqueó")
		}
	}
	return err
}

// askLock: lo tiene que pedir un proceso de quien inició la sesión.
func askLock(id uint32) error {
	var tok windows.Token
	if err := windows.WTSQueryUserToken(id, &tok); err != nil {
		return fmt.Errorf("WTSQueryUserToken: %w", err)
	}
	defer tok.Close()
	h, err := spawn(tok, windows.ComposeCommandLine([]string{system32("rundll32.exe"), "user32.dll,LockWorkStation"}), false, 0)
	if err != nil {
		return err
	}
	windows.CloseHandle(h)
	return nil
}
