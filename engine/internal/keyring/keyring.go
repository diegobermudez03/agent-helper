// Package keyring guarda secretos (claves y tokens de los servidores MCP) en
// el llavero del sistema, fuera de la base del motor (TASK-023, ADR-0022).
//
// En macOS usa la herramienta security con el modo interactivo (-i) y los
// comandos por la entrada estándar: así el secreto no aparece en la lista de
// procesos. Los elementos quedan en el llavero de inicio de sesión con el
// servicio "agent-helper". En otros sistemas aún no hay llavero (Windows llega
// en F3): Set falla con ErrUnsupported.
package keyring

import (
	"errors"
	"strings"
	"sync"
)

// Service es el servicio de los elementos del llavero.
const Service = "agent-helper"

// Errores.
var (
	ErrNotFound    = errors.New("keyring: secret not found")
	ErrUnsupported = errors.New("keyring: this system has no supported keychain yet")
	ErrInvalid     = errors.New("keyring: secrets cannot contain line breaks or control characters")
)

// Keyring guarda secretos por clave.
type Keyring interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error // borrar uno que no existe no es error
}

// Valid dice si un valor se puede guardar (una sola línea, sin caracteres de
// control).
func Valid(value string) bool {
	return !strings.ContainsFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// Memory es un llavero en memoria (pruebas y AGENTD_KEYRING=memory).
type Memory struct {
	mu sync.Mutex
	m  map[string]string
}

// NewMemory crea un llavero en memoria vacío.
func NewMemory() *Memory { return &Memory{m: map[string]string{}} }

func (k *Memory) Get(key string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.m[key]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (k *Memory) Set(key, value string) error {
	if !Valid(value) || !Valid(key) {
		return ErrInvalid
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[key] = value
	return nil
}

func (k *Memory) Delete(key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.m, key)
	return nil
}

// Keys devuelve las claves guardadas (pruebas).
func (k *Memory) Keys() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := make([]string, 0, len(k.m))
	for key := range k.m {
		out = append(out, key)
	}
	return out
}
