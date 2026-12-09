//go:build unix

package mcp

import (
	"os/exec"
	"syscall"
)

// newProcessGroup pone el servidor en un grupo propio: al cerrarlo se señala
// a todo su árbol (npx, uvx o un intérprete lanzan otros procesos).
func newProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// afterStart no hace falta en Unix: el grupo ya queda hecho al arrancar.
func afterStart(*exec.Cmd) {}

func terminateGroup(cmd *exec.Cmd) { signalGroup(cmd, syscall.SIGTERM) }

// killGroup mata el grupo y al líder por su pid, para que Wait siempre vuelva.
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
	_ = syscall.Kill(-cmd.Process.Pid, sig)
}
