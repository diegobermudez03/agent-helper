//go:build windows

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
	Sleep: "Start-Sleep -Seconds 300",
	SpawnThenServe: func(pidFile string) string {
		return psSpawn(pidFile) + commandtest.Command
	},
	EchoExit: func(s string, code int) string {
		return fmt.Sprintf("Write-Output %s\nexit %d", psQuote(s), code)
	},
	SleepEchoExit: func(sec float64, s string, code int) string {
		return fmt.Sprintf("Start-Sleep -Milliseconds %d; Write-Output %s; exit %d", int(sec*1000), psQuote(s), code)
	},
	SleepEcho: func(sec float64, s string) string {
		return fmt.Sprintf("Start-Sleep -Milliseconds %d; Write-Output %s", int(sec*1000), psQuote(s))
	},
	EchoThenSleep: func(s string) string {
		return "Write-Output " + psQuote(s) + "\nStart-Sleep -Seconds 300"
	},
	OwnPIDThenSleep: func(pidFile string) string {
		return `[IO.File]::WriteAllText(` + psQuote(pidFile) + `, "$PID")` + "\nStart-Sleep -Seconds 300"
	},
	OwnPIDSpawnWait: func(pidFile, childFile string) string {
		return `[IO.File]::WriteAllText(` + psQuote(pidFile) + `, "$PID")` + "\n" +
			psSpawn(childFile) + "Start-Sleep -Seconds 300"
	},
}

// strangerProcess es un proceso ajeno al motor: su pid aparece en un
// registro falso y la limpieza no debe tocarlo.
func strangerProcess(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(pickShell(nil), "-NoProfile", "-NonInteractive", "-Command", "Start-Sleep -Seconds 300")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd
}
