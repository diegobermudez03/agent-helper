//go:build windows

package shim

import "strings"

// Sin probar todavía: lo cierra TASK-043 en un equipo Windows.

// File es el nombre del archivo del programa name: los .cmd se encuentran
// por PATHEXT desde PowerShell y cmd.
func File(name string) string { return name + ".cmd" }

func text(s Spec) string {
	if s.Target == "" {
		// En echo de cmd, los caracteres especiales van con ^.
		msg := strings.NewReplacer("^", "^^", "&", "^&", "|", "^|", "<", "^<", ">", "^>", "%", "%%").Replace(s.Message)
		return "@echo off\r\necho " + msg + " 1>&2\r\nexit /b 1\r\n"
	}
	args := ""
	for _, a := range s.Args {
		args += " \"" + a + "\""
	}
	return "@\"" + s.Target + "\"" + args + " %*\r\n"
}
