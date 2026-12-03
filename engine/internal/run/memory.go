package run

import (
	"fmt"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Memoria exigida (TASK-034, ADR-0026). En un chat web, el protocolo pide
// "memory" en la respuesta final cuando el ciclo cambió algo que vale la pena
// guardar. Si la IA cierra un ciclo que cambió archivos sin mandarla, el
// motor se lo recuerda una vez (un mensaje más) y la IA repite la respuesta
// final con la memoria, o con "memory": "" si no hay nada que guardar.

// reminderFiles es cuántos archivos cambiados nombra el recordatorio.
const reminderFiles = 10

// webPrompt indica si el modelo de la ejecución recibe el prompt del chat web
// (adaptador manual y sesión asistida): el único que pide "memory".
func (d *driver) webPrompt() bool {
	_, ok := d.model.(*model.Manual)
	return ok
}

// memoryReminder devuelve el recordatorio que toca enviar ante una respuesta
// final sin memoria, o "" si no toca: el modelo no es un chat web, el ciclo
// no cambió archivos o ya se le recordó en este ciclo.
func (d *driver) memoryReminder(acts []store.Action) (string, error) {
	if !d.webPrompt() {
		return "", nil
	}
	files := changedPaths(acts)
	if len(files) == 0 {
		return "", nil
	}
	steps, err := d.st.Steps(d.bg, d.run.ID)
	if err != nil {
		return "", err
	}
	for _, st := range steps {
		if st.Kind == store.StepMemoryReminder {
			return "", nil
		}
	}
	more := ""
	if len(files) > reminderFiles {
		more = fmt.Sprintf(" and %d more", len(files)-reminderFiles)
		files = files[:reminderFiles]
	}
	return fmt.Sprintf(`Before the task closes: it changed files (%s%s) and your final reply has no "memory". Send the final reply again, with the same "text" and with "memory": the complete updated project notes (Goal, State, Decisions, Next steps). If nothing is worth keeping, send it again with "memory": "".`,
		strings.Join(files, ", "), more), nil
}
