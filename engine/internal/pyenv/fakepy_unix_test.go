//go:build !windows

package pyenv

import (
	"os"
	"path/filepath"
)

// writeFakePython escribe un Python de mentira que imprime sus argumentos.
func writeFakePython(path string) error {
	return os.WriteFile(path, []byte("#!/bin/sh\necho fakepy \"$@\"\n"), 0o755)
}

// fakePyEnvVars son las variables que necesita el Python de mentira.
func fakePyEnvVars() []string { return nil }

// shimPath es la ruta del guion name dentro de bin.
func shimPath(bin, name string) string { return filepath.Join(bin, name) }
