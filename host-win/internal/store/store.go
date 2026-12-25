// Package store guarda la identidad del PC (macId + roomSecret) y los dispositivos emparejados.
// En Windows el archivo va cifrado con DPAPI (solo lo abre este usuario en este PC), el equivalente al
// Keychain del Mac. DUO_STORE_DIR cambia la carpeta (pruebas).
package store

import (
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sshlpe/macbook-duo/host-win/internal/dcrypto"
	"github.com/sshlpe/macbook-duo/host-win/internal/proto"
)

// Identity: macId (nombre del Room; se llama así por el protocolo, aunque aquí sea un PC) y roomSecret.
type Identity struct {
	MacID      string `json:"macId"`      // 16 bytes en hex
	RoomSecret string `json:"roomSecret"` // 32 bytes en base64url, solo viaja en el QR
}

func newIdentity() Identity {
	return Identity{MacID: hex.EncodeToString(dcrypto.RandomBytes(16)), RoomSecret: dcrypto.B64URL(dcrypto.RandomBytes(32))}
}

// SignalKey: la clave que firma la URL de señalización.
func (i Identity) SignalKey() []byte {
	s, err := dcrypto.FromB64URL(i.RoomSecret)
	if err != nil {
		panic(err)
	}
	return dcrypto.SignalKey(s)
}

// Device: un teléfono emparejado.
type Device struct {
	DeviceID  string     `json:"deviceId"`
	Name      string     `json:"name"`
	PublicKey string     `json:"publicKey"` // SPKI DER en base64url
	AddedAt   time.Time  `json:"addedAt"`
	LastSeen  *time.Time `json:"lastSeen,omitempty"`
}

type data struct {
	Identity Identity `json:"identity"`
	Devices  []Device `json:"devices"`
	Server   string   `json:"server,omitempty"`
	Invite   string   `json:"invite,omitempty"` // código de invitación del Worker (solo hace falta al registrarse)
}

// Store es seguro para usar desde varias goroutines.
type Store struct {
	mu   sync.Mutex
	path string
	d    data
}

// Dir es la carpeta de datos de la app (%AppData%\Tinybook en Windows).
func Dir() string {
	if d := os.Getenv("DUO_STORE_DIR"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Tinybook")
}

const fileName = "store.bin"

// Machine: el almacén es el del servicio del modo VPS, no el de un usuario.
var Machine bool

// Exists: si dir ya tiene un almacén.
func Exists(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, fileName))
	return err == nil
}

// Remove borra el almacén de dir.
func Remove(dir string) error { return os.Remove(filepath.Join(dir, fileName)) }

// Copy lleva el almacén de una carpeta a otra (al activar o desactivar el modo VPS), cifrado para su nuevo dueño.
func Copy(from, to string, machine bool) error {
	raw, err := os.ReadFile(filepath.Join(from, fileName))
	if err != nil {
		return err
	}
	plain, err := unprotect(raw)
	if err != nil {
		return err
	}
	if !json.Valid(plain) {
		return fmt.Errorf("el almacén de %s está dañado", from)
	}
	enc, err := protect(plain, machine)
	if err != nil {
		return err
	}
	dst := filepath.Join(to, fileName)
	if err := os.WriteFile(dst+".tmp", enc, 0o600); err != nil {
		return err
	}
	return os.Rename(dst+".tmp", dst)
}

// Open lee el almacén o crea una identidad nueva.
func Open() (*Store, error) {
	dir := Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, fileName)}
	raw, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		plain, err := unprotect(raw)
		if err != nil {
			return nil, fmt.Errorf("no se pudo descifrar %s: %w", s.path, err)
		}
		if err := json.Unmarshal(plain, &s.d); err != nil {
			return nil, fmt.Errorf("%s dañado: %w", s.path, err)
		}
	case os.IsNotExist(err):
		s.d.Identity = newIdentity()
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	plain, err := json.Marshal(s.d)
	if err != nil {
		return err
	}
	enc, err := protect(plain, Machine)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, enc, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Identity devuelve la identidad actual.
func (s *Store) Identity() Identity {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Identity
}

// Server: la URL del Worker guardada (vacía si no hay).
func (s *Store) Server() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Server
}

// SetServer guarda la URL del Worker.
func (s *Store) SetServer(u string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Server = u
	return s.saveLocked()
}

// Invite: el código de invitación guardado (vacío si el servidor no pide).
func (s *Store) Invite() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Invite
}

// SetInvite guarda el código de invitación.
func (s *Store) SetInvite(code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Invite = code
	return s.saveLocked()
}

// Device busca un dispositivo emparejado.
func (s *Store) Device(id string) (Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.d.Devices {
		if d.DeviceID == id {
			return d, true
		}
	}
	return Device{}, false
}

// Devices: copia de la lista.
func (s *Store) Devices() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Device(nil), s.d.Devices...)
}

// Add agrega (o reemplaza) un dispositivo.
func (s *Store) Add(d Device) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLocked(d.DeviceID)
	s.d.Devices = append(s.d.Devices, d)
	return s.saveLocked()
}

// Touch marca la última conexión.
func (s *Store) Touch(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for i := range s.d.Devices {
		if s.d.Devices[i].DeviceID == id {
			s.d.Devices[i].LastSeen = &now
		}
	}
	_ = s.saveLocked()
}

// Revoke quita un dispositivo.
func (s *Store) Revoke(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLocked(id)
	return s.saveLocked()
}

func (s *Store) removeLocked(id string) {
	out := s.d.Devices[:0]
	for _, d := range s.d.Devices {
		if d.DeviceID != id {
			out = append(out, d)
		}
	}
	s.d.Devices = out
}

// Regenerate crea macId y roomSecret nuevos: el Room anterior queda huérfano y hay que volver a emparejar todo.
func (s *Store) Regenerate() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Identity = newIdentity()
	s.d.Devices = nil
	return s.saveLocked()
}

// PairingCode: código de un solo uso, válido PAIR_CODE_TTL_S segundos.
type PairingCode struct {
	mu      sync.Mutex
	Code    string
	Expires time.Time
	used    bool
}

// NewPairingCode genera un código de 6 dígitos.
func NewPairingCode() *PairingCode {
	r := rand.New(rand.NewChaCha8([32]byte(dcrypto.RandomBytes(32))))
	return &PairingCode{
		Code:    fmt.Sprintf("%06d", r.IntN(1_000_000)),
		Expires: time.Now().Add(proto.PairCodeTtlS * time.Second),
	}
}

// Valid: sin usar y sin vencer.
func (p *PairingCode) Valid() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.used && time.Now().Before(p.Expires)
}

// Consume compara en tiempo constante y, si coincide, lo gasta.
func (p *PairingCode) Consume(candidate string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.used || !time.Now().Before(p.Expires) || len(candidate) != len(p.Code) ||
		subtle.ConstantTimeCompare([]byte(candidate), []byte(p.Code)) != 1 {
		return false
	}
	p.used = true
	return true
}
