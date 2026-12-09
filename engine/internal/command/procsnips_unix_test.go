//go:build unix

package command

import (
	"fmt"
	"os/exec"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/command/commandtest"
)

// procSnips son los trozos de guion de las pruebas de procesos en segundo
// plano (TASK-054), uno por shell.
var procSnips = procShellSnips{
	Sleep: "sleep 300",
	SpawnThenServe: func(pidFile string) string {
		return "sleep 300 & echo $! > " + pidFile + "; " + commandtest.Command
	},
	EchoExit: func(s string, code int) string { return fmt.Sprintf("echo %s; exit %d", s, code) },
	SleepEchoExit: func(sec float64, s string, code int) string {
		return fmt.Sprintf("sleep %g; echo %s; exit %d", sec, s, code)
	},
	SleepEcho:     func(sec float64, s string) string { return fmt.Sprintf("sleep %g; echo %s", sec, s) },
	EchoThenSleep: func(s string) string { return "echo " + s + "; sleep 300" },
	OwnPIDThenSleep: func(pidFile string) string {
		return "echo $$ > " + pidFile + "; exec sleep 300"
	},
	OwnPIDSpawnWait: func(pidFile, childFile string) string {
		return "echo $$ > " + pidFile + "; sleep 300 & echo $! > " + childFile + "; wait"
	},
}

// strangerProcess es un proceso ajeno al motor: su pid aparece en un
// registro falso y la limpieza no debe tocarlo.
func strangerProcess(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sleep", "300")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd
}
