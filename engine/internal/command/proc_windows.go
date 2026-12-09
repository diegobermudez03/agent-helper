//go:build windows

package command

import (
	"os/exec"

	"github.com/diegobermudez03/agent-helper/engine/internal/winjob"
)

// En Windows el grupo de procesos es un Job Object (ADR-0052): al terminarlo
// mueren el comando y todo lo que haya lanzado.
func newProcessGroup(cmd *exec.Cmd) { winjob.Prepare(cmd) }

// afterStart mete el proceso recién creado en su Job Object.
func afterStart(cmd *exec.Cmd) { winjob.Assign(cmd) }

// interruptGroup: sin consola no se puede mandar un Ctrl-Break, así que el
// trabajo se termina directamente (ADR-0052).
func interruptGroup(cmd *exec.Cmd) { killGroup(cmd) }

func killGroup(cmd *exec.Cmd) { winjob.Kill(cmd) }

func killOrphan(pid int, start int64) bool { return winjob.KillOrphan(pid, start) }

func procStartTime(pid int) (int64, bool) { return winjob.StartTime(pid) }
