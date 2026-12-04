//go:build !windows

package pyenv

import "path/filepath"

const (
	uvName  = "uv"
	uvxName = "uvx"
)

func venvPython(dir string) string { return filepath.Join(dir, "bin", "python") }
