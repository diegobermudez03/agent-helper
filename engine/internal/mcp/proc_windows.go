//go:build windows

package mcp

import (
	"os/exec"

	"github.com/diegobermudez03/agent-helper/engine/internal/winjob"
)

// En Windows el grupo del servidor es un Job Object (ADR-0052): al cerrarlo
// mueren también los procesos que haya lanzado.
func newProcessGroup(cmd *exec.Cmd) { winjob.Prepare(cmd) }

// afterStart mete el proceso recién creado en su Job Object.
func afterStart(cmd *exec.Cmd) { winjob.Assign(cmd) }

// terminateGroup: sin consola no hay Ctrl-Break, así que se termina el
// trabajo entero.
func terminateGroup(cmd *exec.Cmd) { killGroup(cmd) }

func killGroup(cmd *exec.Cmd) { winjob.Kill(cmd) }
