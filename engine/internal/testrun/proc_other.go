//go:build !unix

package testrun

import "os/exec"

// En Windows falta un Job Object para matar el árbol completo (TODO cuando
// llegue el soporte de Windows, ver ADR-0006). Por ahora solo el proceso.
func newProcessGroup(*exec.Cmd) {}

func interruptGroup(cmd *exec.Cmd) { killGroup(cmd) }

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
