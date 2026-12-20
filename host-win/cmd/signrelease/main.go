// signrelease: la clave de publicación de las actualizaciones de Windows.
//
//	go run ./cmd/signrelease -genkey                         # una sola vez: crea la clave privada e imprime la pública
//	go run ./cmd/signrelease -version 0.2.0 dist/Tinybook.exe  # escribe dist/Tinybook.exe.sig
//
// La clave privada vive fuera del repo (por defecto en ~/Library/Application Support/Tinybook/win-update.key,
// o donde diga TINYBOOK_WIN_KEY). Hay que respaldarla junto al .p12 del Mac: si se pierde, las copias
// instaladas ya no aceptan actualizaciones y hay que reinstalar a mano.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sshlpe/macbook-duo/host-win/internal/update"
)

func keyPath() string {
	if p := os.Getenv("TINYBOOK_WIN_KEY"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "Tinybook", "win-update.key")
}

func main() {
	genkey := flag.Bool("genkey", false, "crear la clave (falla si ya existe)")
	version := flag.String("version", "", "versión que se firma (sin la v)")
	flag.Parse()
	path := keyPath()

	if *genkey {
		if _, err := os.Stat(path); err == nil {
			die("ya existe %s: no se reemplaza (las copias instaladas confían en ella)", path)
		}
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			die("%v", err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			die("%v", err)
		}
		if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(priv.Seed())+"\n"), 0o600); err != nil {
			die("%v", err)
		}
		fmt.Printf("clave privada: %s (respáldala)\nclave pública (va en internal/update/update.go): %s\n", path, base64.StdEncoding.EncodeToString(pub))
		return
	}

	if *version == "" || flag.NArg() != 1 {
		die("uso: signrelease -version X.Y.Z ruta/Tinybook.exe")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		die("no se pudo leer la clave %s: %v", path, err)
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(seed) != ed25519.SeedSize {
		die("clave inválida en %s", path)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
	if pub != update.PublicKey {
		die("la clave de %s no es la que va compilada en el host (internal/update.PublicKey)", path)
	}
	exe, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		die("%v", err)
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, update.Message(*version, exe)))
	if err := update.Verify(update.PublicKey, *version, exe, sig); err != nil {
		die("la firma recién hecha no verifica: %v", err)
	}
	out := flag.Arg(0) + ".sig"
	if err := os.WriteFile(out, []byte(sig+"\n"), 0o644); err != nil {
		die("%v", err)
	}
	fmt.Printf("firmado: %s (versión %s)\n", out, *version)
}

func die(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
