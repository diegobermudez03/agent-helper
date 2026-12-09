//go:build !windows

package command

import (
	"os"
	"path/filepath"
	"strings"
)

// posixShells admiten la sintaxis del envoltorio (trap … EXIT).
var posixShells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true}

// pickShell elige la shell POSIX del usuario: $SHELL si es una shell POSIX
// ejecutable; si no, zsh, bash o sh.
func pickShell(env []string) string {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "SHELL="); ok && filepath.IsAbs(v) && posixShells[filepath.Base(v)] && isExec(v) {
			return v
		}
	}
	for _, s := range []string{"/bin/zsh", "/bin/bash", "/bin/sh"} {
		if isExec(s) {
			return s
		}
	}
	return "/bin/sh"
}

// serverShell es la shell con la que se lanzan los servidores MCP: la misma
// del usuario, para que lean su perfil (PATH de Homebrew, etc.).
func serverShell(env []string) string { return pickShell(env) }

func isExec(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0
}

// script envuelve el comando: antepone pathFirst al PATH.
func script(command string, pathFirst []string) string {
	var b strings.Builder
	if len(pathFirst) > 0 {
		b.WriteString("PATH=")
		for i, d := range pathFirst {
			if i > 0 {
				b.WriteString(":")
			}
			b.WriteString(shQuote(d))
		}
		b.WriteString("\"${PATH:+:$PATH}\"; export PATH\n")
	}
	b.WriteString(command + "\n")
	return b.String()
}

// shQuote cita para sh entre comillas simples.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// shellArgs son los argumentos con los que se llama a la shell. cleanup
// borra lo que haga falta cuando el proceso termina (nada en Unix).
func (r *Runner) shellArgs(command, _ string) (args []string, cleanup func(), err error) {
	args = []string{"-c", script(command, r.cfg.PathFirst)}
	if r.cfg.Login {
		args = append([]string{"-l"}, args...)
	}
	return args, func() {}, nil
}

// EnvRef es cómo se escribe el valor de una variable de entorno en la shell
// de este sistema, para decírselo a la IA.
func EnvRef(name string) string { return "$" + name }

// scriptExt: en Unix el comando no se escribe en un archivo.
const scriptExt = ""
