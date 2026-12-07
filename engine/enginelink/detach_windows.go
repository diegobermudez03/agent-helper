//go:build windows

package enginelink

import (
	"os/exec"
	"syscall"
)

// detach lanza el proceso fuera de la consola y del grupo de quien lo lanza.
// La adaptación completa de Windows llega con TASK-044.
func detach(cmd *exec.Cmd) {
	const detachedProcess = 0x00000008
	const createNewProcessGroup = 0x00000200
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | createNewProcessGroup, HideWindow: true}
}
