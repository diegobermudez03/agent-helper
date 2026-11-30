//go:build unix

package testrun

import (
	"os/exec"
	"syscall"
)

// newProcessGroup pone el proceso en un grupo propio para poder señalar a
// todo el árbol (go test lanza compiladores y binarios de prueba).
func newProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// interruptGroup pide al grupo que termine (go limpia sus temporales con
// SIGINT).
func interruptGroup(cmd *exec.Cmd) { signalGroup(cmd, syscall.SIGINT) }

// killGroup mata todo lo que quede en el grupo. Un proceso que se fue a otra
// sesión (setsid) escapa: límite conocido, ver ADR-0006.
// También mata al líder por su pid, por si la señal al grupo fallara: así
// Wait siempre vuelve.
func killGroup(cmd *exec.Cmd) {
	signalGroup(cmd, syscall.SIGKILL)
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func signalGroup(cmd *exec.Cmd, sig syscall.Signal) {
	if cmd.Process == nil {
		return
	}
	// Con Setpgid el id del grupo es el pid del líder.
	_ = syscall.Kill(-cmd.Process.Pid, sig)
}
