//go:build windows

package service

import "github.com/diegobermudez03/agent-helper/engine/internal/command"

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
	// cmdListAll es cmdList con otro argumento y espacios de más.
	cmdListAll = "Get-ChildItem   -Name -Force"
	// cmdCatAttached imprime el archivo adjunto que nombra ATTACHED_1.
	cmdCatAttached = `Get-Content -Raw $env:ATTACHED_1`
)

// cmdCopyNotesPrefix es la regla de prefijo que ofrece cmdCopyNotes.
const cmdCopyNotesPrefix = "Copy-Item notes.txt"

// cmdMakeOutputs crea salida/informe.docx, node_modules/x.js y .env.
const cmdMakeOutputs = `New-Item -ItemType Directory -Force salida, node_modules > $null; ` +
	`[IO.File]::WriteAllText("$PWD\salida\informe.docx", 'x'); ` +
	`[IO.File]::WriteAllText("$PWD\node_modules\x.js", 'y'); ` +
	`[IO.File]::WriteAllText("$PWD\.env", 'z')`

// convBudget es un poco más que el primer mensaje de un ciclo. En Windows el
// mensaje es algo mayor: la descripción del equipo nombra PowerShell y la
// versión del sistema es más larga.
const convBudget = 12800
