package service

import (
	"os/exec"
	"strings"
)

// osVersion devuelve la versión de macOS (p. ej. "26.1") para el informe.
func osVersion() string {
	out, err := exec.Command("/usr/bin/sw_vers", "-productVersion").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
