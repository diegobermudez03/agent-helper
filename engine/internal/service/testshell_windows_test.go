//go:build windows

package service

import (
	"golang.org/x/sys/windows"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
)

// testShell es la shell del sistema: en Windows, PowerShell (ADR-0052).
var testShell = command.UserShell(nil)

// Trozos de guion que cada shell escribe distinto (TASK-043).
const (
	// cmdCopyNotes copia notes.txt a copia.txt dejando el contenido igual.
	// Con "> copia.txt" PowerShell 5.1 añadiría una marca de orden de bytes
	// y cambiaría los saltos de línea.
	cmdCopyNotes = "Copy-Item notes.txt copia.txt"
	// cmdCopyHello copia hello.txt a copy.txt.
	cmdCopyHello = "Copy-Item hello.txt copy.txt"
	// cmdList lista la carpeta, una entrada por línea.
	cmdList = "Get-ChildItem -Name"
	// cmdOwnPIDThenSleep guarda el pid del proceso en file y se queda
	// quieto: un proceso en segundo plano que hay que matar.
	cmdOwnPIDThenSleep = `[IO.File]::WriteAllText((Join-Path (Get-Location) '%s'), "$PID")` + "\nStart-Sleep -Seconds 300"
)

// cmdMakeOutputs crea salida/informe.docx, node_modules/x.js y .env.
const cmdMakeOutputs = `New-Item -ItemType Directory -Force salida, node_modules > $null; ` +
	`[IO.File]::WriteAllText("$PWD\salida\informe.docx", 'x'); ` +
	`[IO.File]::WriteAllText("$PWD\node_modules\x.js", 'y'); ` +
	`[IO.File]::WriteAllText("$PWD\.env", 'z')`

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
