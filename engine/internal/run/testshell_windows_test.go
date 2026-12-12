//go:build windows

package run

import (
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/command/commandtest"
)

// testShell es la shell del sistema: en Windows, PowerShell (ADR-0052).
var testShell = command.UserShell(nil)

// snips son los trozos de guion que las pruebas del bucle dan a run_command,
// escritos para la shell del sistema (TASK-043). Una prueba nunca escribe un
// comando a mano: lo pide aquí.
var snips = struct {
	// Echo escribe s en la salida.
	Echo func(s string) string
	// EchoTo escribe s en el archivo file.
	EchoTo func(s, file string) string
	// Append añade s al final de file.
	Append func(s, file string) string
	// Touch crea un archivo vacío.
	Touch func(file string) string
	// Copy copia from a to tal cual.
	Copy func(from, to string) string
	// Concat junta el contenido de files en out, una línea por línea y
	// terminando en salto de línea (siempre LF).
	Concat func(out string, files ...string) string
	// CountLines escribe "<líneas> <file>".
	CountLines func(file string) string
	// CdTouchEcho entra en dir, crea file y escribe s: tres órdenes
	// encadenadas, para ver que el cambio de carpeta no pasa al comando
	// siguiente.
	CdTouchEcho func(dir, file, s string) string
	// ErrExit escribe s en la salida de errores y sale con code.
	ErrExit func(s string, code int) string
	// EchoThenSleep escribe s y se queda quieto 300 s.
	EchoThenSleep func(s string) string
	// Lines escribe n líneas "<s> <i>".
	Lines func(s string, n int) string
	// SpawnThenServe lanza un hijo que vive 300 s y deja su pid en
	// pidFile, y luego sirve HTTP (commandtest).
	SpawnThenServe func(pidFile string) string
	// OwnPIDThenSleep guarda el pid del propio proceso y se queda quieto.
	OwnPIDThenSleep func(pidFile string) string
	// SleepEchoExit espera, escribe s y sale con code.
	SleepEchoExit func(sec float64, s string, code int) string
	// Exit sale con el código dado.
	Exit func(code int) string
	// True no hace nada y sale bien.
	True string
}{
	Echo:   func(s string) string { return "Write-Output " + psQuote(s) },
	EchoTo: func(s, file string) string { return "Write-Output " + psQuote(s) + " > " + psQuote(file) },
	Append: func(s, file string) string { return "Add-Content -Path " + psQuote(file) + " -Value " + psQuote(s) },
	Touch:  func(file string) string { return "New-Item -ItemType File -Path " + psQuote(file) + " | Out-Null" },
	Copy:   func(from, to string) string { return "Copy-Item " + psQuote(from) + " " + psQuote(to) },
	Concat: func(out string, files ...string) string {
		q := make([]string, len(files))
		for i, f := range files {
			q[i] = psQuote(f)
		}
		return "[IO.File]::WriteAllText((Join-Path (Get-Location) " + psQuote(out) + "), ((Get-Content " +
			strings.Join(q, ",") + ") -join [char]10) + [char]10)"
	},
	CountLines: func(file string) string {
		return "Write-Output \"$(@(Get-Content " + psQuote(file) + ").Count) " + file + "\""
	},
	CdTouchEcho: func(dir, file, s string) string {
		return "Set-Location " + psQuote(dir) + "\nNew-Item -ItemType File -Path " + psQuote(file) +
			" | Out-Null\nWrite-Output " + psQuote(s)
	},
	ErrExit: func(s string, code int) string {
		return "[Console]::Error.WriteLine(" + psQuote(s) + ")\nexit " + strconv.Itoa(code)
	},
	EchoThenSleep: func(s string) string {
		return "Write-Output " + psQuote(s) + "\nStart-Sleep -Seconds 300"
	},
	Lines: func(s string, n int) string {
		return fmt.Sprintf("1..%d | ForEach-Object { \"%s $_\" }", n, s)
	},
	SpawnThenServe: func(pidFile string) string {
		return `$sh = (Get-Process -Id $PID).Path` + "\n" +
			`$c = Start-Process -FilePath $sh -ArgumentList '-NoProfile','-Command','Start-Sleep -Seconds 300' -PassThru -WindowStyle Hidden` + "\n" +
			`[IO.File]::WriteAllText((Join-Path (Get-Location) ` + psQuote(pidFile) + `), "$($c.Id)")` + "\n" +
			commandtest.Command
	},
	OwnPIDThenSleep: func(pidFile string) string {
		return `[IO.File]::WriteAllText((Join-Path (Get-Location) ` + psQuote(pidFile) + `), "$PID")` + "\nStart-Sleep -Seconds 300"
	},
	SleepEchoExit: func(sec float64, s string, code int) string {
		return fmt.Sprintf("Start-Sleep -Milliseconds %d\nWrite-Output %s\nexit %d", int(sec*1000), psQuote(s), code)
	},
	Exit: func(code int) string { return fmt.Sprintf("exit %d", code) },
	True: "exit 0",
}

// psQuote entrecomilla un valor para PowerShell.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// cmdArgs arma los argumentos de run_command.
func cmdArgs(c string) obj { return obj{"command": c} }

// alive dice si el proceso pid sigue vivo.
func alive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	const stillActive = 259
	return code == stillActive
}
