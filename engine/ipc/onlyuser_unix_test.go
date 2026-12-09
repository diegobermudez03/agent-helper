//go:build !windows

package ipc

import (
	"os"
	"testing"
)

// checkOnlyForUser comprueba que solo el usuario puede entrar en la carpeta.
func checkOnlyForUser(t *testing.T, dir string) {
	t.Helper()
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Errorf("dir mode = %o, want 700", got)
	}
}

// checkSocketOnlyForUser comprueba los permisos del socket.
func checkSocketOnlyForUser(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("socket mode = %o, want 600", got)
	}
}
