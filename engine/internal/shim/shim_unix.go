//go:build !windows

package shim

import "strings"

// File es el nombre del archivo del programa name.
func File(name string) string { return name }

// text es un guion de sh. exec deja el proceso del programa real (las
// señales y el código de salida pasan tal cual).
func text(s Spec) string {
	if s.Target == "" {
		return "#!/bin/sh\necho " + quote(s.Message) + " >&2\nexit 1\n"
	}
	args := ""
	for _, a := range s.Args {
		args += " " + quote(a)
	}
	return "#!/bin/sh\nexec " + quote(s.Target) + args + " \"$@\"\n"
}

// quote cita para sh entre comillas simples.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
