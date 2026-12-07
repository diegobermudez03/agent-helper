//go:build unix

package enginelink

import (
	"os/exec"
	"syscall"
)

// detach pone al proceso en su propia sesión para que no muera con quien lo lanzó.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
