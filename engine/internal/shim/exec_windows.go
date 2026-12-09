//go:build windows

package shim

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Command prepara la ejecución de name con args.
//
// Si name es un guion por lotes (.cmd o .bat, como los de bin/), no se puede
// lanzar tal cual: Windows lo abre con cmd.exe y cmd quita las comillas de
// los extremos de la línea, así que una ruta con espacios ("C:\Users\Juan
// Diego\…") se parte y el guion no se encuentra. La vuelta documentada es
// llamar a cmd.exe con la línea entera entre otro par de comillas
// (ADR-0052).
func Command(name string, args ...string) *exec.Cmd {
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".cmd" && ext != ".bat" {
		return exec.Command(name, args...)
	}
	parts := make([]string, 0, len(args)+1)
	for _, a := range append([]string{name}, args...) {
		parts = append(parts, syscall.EscapeArg(a))
	}
	cmd := exec.Command("cmd.exe")
	// /s hace que cmd quite solo el par de comillas de fuera.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /s /c "` + strings.Join(parts, " ") + `"`}
	return cmd
}
