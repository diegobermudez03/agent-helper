//go:build !windows

package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// blockSlot deja la carpeta de deshacer slot imposible de borrar y recrear:
// una subcarpeta sin permiso de escritura con un archivo dentro.
func blockSlot(t *testing.T, slot string) {
	t.Helper()
	locked := filepath.Join(slot, "locked")
	write(t, filepath.Join(locked, "x"), "x")
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o700) })
}
