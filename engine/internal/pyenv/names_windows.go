//go:build windows

package pyenv

import "path/filepath"

const (
	uvName  = "uv.exe"
	uvxName = "uvx.exe"
)

func venvPython(dir string) string { return filepath.Join(dir, "Scripts", "python.exe") }
