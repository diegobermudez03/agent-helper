//go:build windows

package pyenv

import (
	"path/filepath"
	"strings"
)

// Sin probar todavía: lo cierra TASK-043 en un equipo Windows.

const (
	uvName  = "uv.exe"
	uvxName = "uvx.exe"
)

func venvPython(dir string) string { return filepath.Join(dir, "Scripts", "python.exe") }

// Los .cmd se encuentran por PATHEXT desde PowerShell y cmd.
func shimFile(name string) string { return name + ".cmd" }

func shimText(s shim) string {
	if s.target == "" {
		// En echo de cmd, los caracteres especiales van con ^.
		msg := strings.NewReplacer("^", "^^", "&", "^&", "|", "^|", "<", "^<", ">", "^>", "%", "%%").Replace(s.message)
		return "@echo off\r\necho " + msg + " 1>&2\r\nexit /b 1\r\n"
	}
	args := ""
	for _, a := range s.args {
		args += " " + a
	}
	return "@\"" + s.target + "\"" + args + " %*\r\n"
}
