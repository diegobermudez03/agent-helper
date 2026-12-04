//go:build windows

package pyenv

import "path/filepath"

// Sin probar todavía: lo cierra TASK-043 en un equipo Windows.

const (
	uvName  = "uv.exe"
	uvxName = "uvx.exe"
)

func venvPython(dir string) string { return filepath.Join(dir, "Scripts", "python.exe") }
