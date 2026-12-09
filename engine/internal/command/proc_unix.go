//go:build unix

package command

import (
	"os/exec"
	"syscall"
)

// newProcessGroup pone el proceso en un grupo propio para poder señalar a
// todo el árbol (un comando lanza otros).
func newProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// afterStart no hace falta en Unix: el grupo ya queda hecho al arrancar.
func afterStart(*exec.Cmd) {}

// interruptGroup pide al grupo que termine (como Ctrl-C en una terminal).
func interruptGroup(cmd *exec.Cmd) { signalGroup(cmd, syscall.SIGINT) }

// killGroup mata todo lo que quede en el grupo. Un proceso que se fue a otra
// sesión (setsid) escapa: límite conocido, ver ADR-0021.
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

// killOrphan mata el grupo de un proceso en segundo plano que dejó vivo un
// motor anterior (TASK-054). Si el líder sigue vivo, antes comprueba que es
// el mismo proceso (hora de inicio, si se conoce) y que sigue siendo líder
// de su grupo: un pid reutilizado por otro programa no se toca. Si el líder
// murió, el grupo solo puede ser el suyo (un pid no se reutiliza mientras
// exista un grupo con ese número). Dice si había algo que matar.
func killOrphan(pid int, start int64) bool {
	if pid <= 1 {
		return false
	}
	if syscall.Kill(pid, 0) == nil {
		if now, ok := procStartTime(pid); ok && start != 0 && now != start {
			return false
		}
		if pg, err := syscall.Getpgid(pid); err != nil || pg != pid {
			return false
		}
	} else if syscall.Kill(-pid, 0) != nil {
		return false
	}
	return syscall.Kill(-pid, syscall.SIGKILL) == nil
}
