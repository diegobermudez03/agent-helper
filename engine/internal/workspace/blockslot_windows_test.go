//go:build windows

package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// blockSlot deja la carpeta de deshacer slot imposible de borrar y recrear.
// En Windows los permisos de carpeta no se cambian con Chmod: se deja un
// archivo abierto dentro, que el sistema no deja borrar (TASK-043).
func blockSlot(t *testing.T, slot string) {
	t.Helper()
	locked := filepath.Join(slot, "locked")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(locked, "x"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
}
