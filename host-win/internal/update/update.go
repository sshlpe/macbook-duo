// Package update: el actualizador del host de Windows (el equivalente a host-mac/.../Updater.swift).
//
// Releases separados por plataforma: los de Windows llevan el tag "win-v<versión>" y se publican sin marcarlos
// como "latest" (así el `releases/latest` que lee el Mac sigue siendo el suyo). Aquí se listan los releases y se
// toma el win-v más nuevo que traiga Tinybook.exe y Tinybook.exe.sig.
//
// Seguridad (sin certificado de Authenticode, que cuesta plata): cada release trae una firma Ed25519 de
// "tinybook-win-update-v1|<versión>|<sha256 del exe>". La clave pública va compilada en el .exe; la privada solo
// la tiene quien publica (como el .p12 del Mac). La versión va dentro de lo firmado, así que un exe viejo firmado
// no se puede hacer pasar por uno nuevo. Además la versión tiene que ser mayor que la actual.
//
// Reemplazo: Windows no deja sobrescribir un .exe en uso, pero sí renombrarlo. Se baja Tinybook.exe.new a la
// misma carpeta, el actual pasa a .old, el nuevo toma su lugar y se abre; al arrancar, el nuevo borra el .old.
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	Repo      = "sshlpe/macbook-duo"
	TagPrefix = "win-v"
	ExeAsset  = "Tinybook.exe"
	SigAsset  = "Tinybook.exe.sig"
	sigDomain = "tinybook-win-update-v1"
)

// PublicKey: la mitad pública de la clave de publicación (base64). La privada no está en el repo.
const PublicKey = "4LXNqTcyByyX6BvjUsDpvM9nSfyF85TmEWzbu5n/HXE="

// trustedKey: la que usa Download (las pruebas la cambian por una propia).
var trustedKey = PublicKey

// Release: una versión publicada para Windows.
type Release struct {
	Version string
	Notes   string
	Page    string
	ExeURL  string
	ExeSize int64
	SigURL  string
}

// API: de dónde se leen los releases (DUO_UPDATE_API lo cambia en pruebas).
func API() string {
	if u := os.Getenv("DUO_UPDATE_API"); u != "" {
		return u
	}
	return "https://api.github.com/repos/" + Repo + "/releases?per_page=30"
}

// ReleasesPage: la página para actualizar a mano.
const ReleasesPage = "https://github.com/" + Repo + "/releases"

type ghRelease struct {
	TagName    string `json:"tag_name"`
	Body       string `json:"body"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

var client = &http.Client{Timeout: 60 * time.Second}

// Latest devuelve el release de Windows más nuevo (o nil si no hay ninguno).
func Latest(ctx context.Context, current string) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", API(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Tinybook-Windows/"+current)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub respondió %d", resp.StatusCode)
	}
	var list []ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list); err != nil {
		return nil, err
	}
	return pick(list), nil
}

func pick(list []ghRelease) *Release {
	var best *Release
	for _, r := range list {
		if r.Draft || r.Prerelease || !strings.HasPrefix(r.TagName, TagPrefix) {
			continue
		}
		rel := Release{Version: strings.TrimPrefix(r.TagName, TagPrefix), Notes: r.Body, Page: r.HTMLURL}
		for _, a := range r.Assets {
			switch a.Name {
			case ExeAsset:
				rel.ExeURL, rel.ExeSize = a.URL, a.Size
			case SigAsset:
				rel.SigURL = a.URL
			}
		}
		if rel.ExeURL == "" || rel.SigURL == "" || !strings.HasPrefix(rel.ExeURL, "https://") || !strings.HasPrefix(rel.SigURL, "https://") {
			continue
		}
		if best == nil || Newer(rel.Version, best.Version) {
			best = &rel
		}
	}
	return best
}

// Newer compara versiones numéricas (0.10.0 > 0.9.1). Lo que no es número cuenta como 0.
func Newer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		x, y := 0, 0
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// Message: lo que se firma para una versión y un exe.
func Message(version string, exe []byte) []byte {
	h := sha256.Sum256(exe)
	return []byte(sigDomain + "|" + version + "|" + hex.EncodeToString(h[:]))
}

// Verify comprueba la firma (base64) de un exe para una versión con la clave pública dada (base64).
func Verify(pubB64, version string, exe []byte, sigB64 string) error {
	pub, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("esta copia no trae la clave de actualización (build de desarrollo)")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("la firma del release no es válida")
	}
	if !ed25519.Verify(pub, Message(version, exe), sig) {
		return errors.New("la firma no coincide: el archivo no viene de quien publica Tinybook")
	}
	return nil
}

func get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("descarga: HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// Download baja el exe y la firma, y los verifica. Devuelve el exe listo para instalar.
func Download(ctx context.Context, r *Release, current string) ([]byte, error) {
	if !Newer(r.Version, current) {
		return nil, fmt.Errorf("%s no es más nueva que %s", r.Version, current)
	}
	sig, err := get(ctx, r.SigURL, 4096)
	if err != nil {
		return nil, err
	}
	exe, err := get(ctx, r.ExeURL, 200<<20)
	if err != nil {
		return nil, err
	}
	if r.ExeSize > 0 && int64(len(exe)) != r.ExeSize {
		return nil, fmt.Errorf("descarga incompleta: %d de %d bytes", len(exe), r.ExeSize)
	}
	if err := Verify(trustedKey, r.Version, exe, string(sig)); err != nil {
		return nil, err
	}
	return exe, nil
}

// Swap instala exe en lugar de target: escribe target.new, renombra target a target.old y target.new a target.
// Si el segundo paso falla, deja todo como estaba. El .old lo borra Cleanup en el próximo arranque.
func Swap(target string, exe []byte) error {
	dir := filepath.Dir(target)
	next, old := target+".new", target+".old"
	_ = os.Remove(old) // de una actualización anterior
	if err := os.WriteFile(next, exe, 0o755); err != nil {
		return fmt.Errorf("no hay permiso para escribir en %s: %w", dir, err)
	}
	if err := os.Rename(target, old); err != nil {
		_ = os.Remove(next)
		return fmt.Errorf("no se pudo apartar la versión actual: %w", err)
	}
	if err := os.Rename(next, target); err != nil {
		_ = os.Rename(old, target)
		_ = os.Remove(next)
		return fmt.Errorf("no se pudo poner la versión nueva: %w", err)
	}
	return nil
}

// Cleanup borra el .old que dejó una actualización (el proceso viejo puede tardar en soltarlo).
func Cleanup(target string) {
	old := target + ".old"
	for range 20 {
		if err := os.Remove(old); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}
