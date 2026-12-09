//go:build !unix && !windows

package command

import "os/exec"

// En Windows falta un Job Object para matar el árbol completo (TODO cuando
// llegue el soporte de Windows, ver ADR-0021). Por ahora solo el proceso.
func newProcessGroup(*exec.Cmd) {}

func afterStart(*exec.Cmd) {}

func interruptGroup(cmd *exec.Cmd) { killGroup(cmd) }

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// killOrphan: en Windows falta (Job Objects, TASK-043).
func killOrphan(int, int64) bool { return false }

func procStartTime(int) (int64, bool) { return 0, false }
