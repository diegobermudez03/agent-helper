//go:build !windows

package pyenv

import (
	"path/filepath"
	"strings"
)

const (
	uvName  = "uv"
	uvxName = "uvx"
)

func venvPython(dir string) string { return filepath.Join(dir, "bin", "python") }

func shimFile(name string) string { return name }

// shimText es un guion de sh. exec deja el proceso del programa real (las
// señales y el código de salida pasan tal cual).
func shimText(s shim) string {
	if s.target == "" {
		return "#!/bin/sh\necho " + quote(s.message) + " >&2\nexit 1\n"
	}
	args := ""
	for _, a := range s.args {
		args += " " + quote(a)
	}
	return "#!/bin/sh\nexec " + quote(s.target) + args + " \"$@\"\n"
}

// quote cita para sh entre comillas simples.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
