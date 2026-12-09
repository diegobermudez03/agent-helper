//go:build !windows

package service

// testShell es una shell mínima que no depende de la configuración del
// equipo (en Windows, PowerShell; ADR-0052).
const testShell = "/bin/sh"

// Trozos de guion que cada shell escribe distinto (TASK-043).
const (
	// cmdCopyNotes copia notes.txt a copia.txt dejando el contenido igual.
	cmdCopyNotes = "cat notes.txt > copia.txt"
	// cmdCopyHello copia hello.txt a copy.txt.
	cmdCopyHello = "cat hello.txt > copy.txt"
	// cmdList lista la carpeta, una entrada por línea.
	cmdList = "ls -1"
	// cmdListAll es cmdList con otro argumento y espacios de más.
	cmdListAll = "ls   -1 -a"
	// cmdCatAttached imprime el archivo adjunto que nombra ATTACHED_1.
	cmdCatAttached = `cat "$ATTACHED_1"`
)

// cmdCopyNotesPrefix es la regla de prefijo que ofrece cmdCopyNotes: con una
// redirección no hay prefijo que valga.
const cmdCopyNotesPrefix = ""

// cmdMakeOutputs crea salida/informe.docx, node_modules/x.js y .env.
const cmdMakeOutputs = "mkdir -p salida node_modules && printf x > salida/informe.docx && printf y > node_modules/x.js && printf z > .env"

// convBudget es un poco más que el primer mensaje de un ciclo (instrucciones,
// equipo y memoria): si las instrucciones crecen, sube con ellas.
const convBudget = 12400
