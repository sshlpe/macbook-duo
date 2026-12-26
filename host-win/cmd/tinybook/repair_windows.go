package main

// "Reparar Tinybook": un script aparte, en el escritorio, para reponer el programa si el antivirus lo borra. Tiene que
// vivir fuera del .exe: lo que está en el menú desaparece con él. Aquí se escribe y se quita; el resto, en reparar.ps1.

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/sshlpe/macbook-duo/host-win/internal/store"
)

//go:embed reparar.ps1
var repairScript string

func repairPath() string { return filepath.Join(vpsDir(), "Reparar.ps1") }

func repairIcon() (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_PublicDesktop, 0)
	return filepath.Join(dir, "Reparar Tinybook.cmd"), err
}

// writeRepair deja el reparador con la versión y el SHA-256 de esta copia. Como administrador o SYSTEM: la carpeta no la
// puede escribir nadie más. El ícono se crea una vez; si alguien lo borra del escritorio, no vuelve.
func writeRepair() error {
	self, err := os.ReadFile(vpsExe())
	if err != nil {
		return err
	}
	sum := sha256.Sum256(self)
	text := strings.NewReplacer("@VERSION@", version, "@SHA256@", strings.ToUpper(hex.EncodeToString(sum[:])), "\r\n", "\n", "\n", "\r\n").Replace(repairScript)
	want := append([]byte("\xef\xbb\xbf"), text...) // PowerShell 5 lee los acentos solo con BOM
	old, err := os.ReadFile(repairPath())
	if err == nil && bytes.Equal(old, want) {
		return nil
	}
	first := err != nil
	if err := os.WriteFile(repairPath(), want, 0o644); err != nil {
		return err
	}
	if !first {
		return nil
	}
	icon, err := repairIcon()
	if err != nil {
		return err
	}
	return os.WriteFile(icon, []byte("@\"%SystemRoot%\\System32\\WindowsPowerShell\\v1.0\\powershell.exe\" -NoProfile -ExecutionPolicy RemoteSigned -File \"%ProgramFiles%\\Tinybook\\Reparar.ps1\"\r\n"), 0o644)
}

func removeRepair() {
	if vpsFlag("Permitido", false) { // el permiso de Defender lo dio el reparador: lo retira él
		sys, _ := windows.GetSystemDirectory()
		_ = exec.Command(filepath.Join(sys, `WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-ExecutionPolicy", "RemoteSigned",
			"-File", repairPath(), "-Quitar", "-Silencioso").Run()
	}
	_ = os.Remove(repairPath())
	if icon, err := repairIcon(); err == nil {
		_ = os.Remove(icon)
	}
}

// vpsRepair: lo llama el reparador con el programa ya repuesto. Registra el servicio de nuevo (el antivirus pudo borrarlo
// también) y lo enciende. No toca teléfonos ni opciones.
func vpsRepair() error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("hace falta permiso de administrador")
	}
	if !store.Exists(vpsData()) {
		return fmt.Errorf("faltan los teléfonos emparejados (%s): abre Tinybook, empareja tu teléfono y activa el modo VPS", vpsData())
	}
	if err := removeService(); err != nil {
		return err
	}
	return createService()
}
