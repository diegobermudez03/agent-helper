//go:build windows

package keyring

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// TestSystem usa un servicio propio de la prueba en el Administrador de
// credenciales: no toca las credenciales de Agent Helper ni las del usuario,
// y borra las suyas al terminar (TASK-044).
func TestSystem(t *testing.T) {
	var b [6]byte
	rand.Read(b[:])
	k := System{Name: "agent-helper-test-" + hex.EncodeToString(b[:])}
	t.Cleanup(func() {
		for _, key := range []string{"mcp/x/TOKEN", "mcp/y"} {
			k.Delete(key)
		}
	})
	check(t, k)

	// Un valor largo reemplazado por uno corto no deja partes sueltas.
	if err := k.Set("mcp/y", strings.Repeat("z", 9000)); err != nil {
		t.Fatal(err)
	}
	if n := k.parts("mcp/y"); n < 4 {
		t.Fatalf("parts = %d", n)
	}
	if err := k.Set("mcp/y", "corto"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.getRaw(chunkKey("mcp/y", 1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stale part: %v", err)
	}
	if err := k.Set("mcp/y", strings.Repeat("z", 9000)); err != nil {
		t.Fatal(err)
	}
	if err := k.Delete("mcp/y"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.getRaw(chunkKey("mcp/y", 2)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("part after delete: %v", err)
	}
}
