package run

import (
	"fmt"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Memoria exigida (TASK-034, ADR-0026). En un chat web, el protocolo pide
// la memoria en la respuesta final cuando el ciclo cambió algo que vale la
// pena guardar. Si la IA cierra un ciclo que cambió archivos sin mandarla, el
// motor se lo recuerda una vez (un mensaje más) y la IA responde solo con el
// bloque @memory (vacío si no hay nada que guardar): la respuesta final que
// ya mandó se conserva (protocolo v3, TASK-049). También vale repetir la
// respuesta final con su memoria, como en v2.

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
// no cambió archivos, ya se le recordó en este ciclo o el chat es de origen
// site (su memoria es la propia conversación, ADR-0044).
func (d *driver) memoryReminder(acts []store.Action) (string, error) {
	if !d.webPrompt() {
		return "", nil
	}
	files := changedPaths(acts)
	if len(files) == 0 {
		return "", nil
	}
	if d.run.ChatID != "" {
		c, err := d.st.GetChat(d.bg, d.run.ChatID)
		if err != nil {
			return "", err
		}
		if c.Origin == store.OriginSite {
			return "", nil
		}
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
	return fmt.Sprintf("Before the task closes: it changed files (%s%s) and your final answer has no memory. Reply with only a @memory block (between two lines of four tildes, @memory as the first line) with the memory sections that changed (## Goal, ## State, ## Decisions, ## Next steps; the engine keeps the others); your final answer is kept. If nothing is worth keeping, send the @memory block empty.",
		strings.Join(files, ", "), more), nil
}

// memoryAnswer lee la respuesta al recordatorio de memoria que solo trae el
// bloque @memory: es la respuesta final del paso anterior (la que guardó el
// recordatorio) con esa memoria. ok = false si la respuesta no es eso o el
// paso anterior no fue el recordatorio.
func (d *driver) memoryAnswer(raw string) (protocol.ModelTurn, bool, error) {
	mem, ok := protocol.MemoryOnly(raw)
	if !ok {
		return protocol.ModelTurn{}, false, nil
	}
	steps, err := d.st.Steps(d.bg, d.run.ID)
	if err != nil {
		return protocol.ModelTurn{}, false, err
	}
	n := len(steps)
	if n == 0 || steps[n-1].Kind != store.StepMemoryReminder {
		return protocol.ModelTurn{}, false, nil
	}
	prev, err := protocol.ParseText(steps[n-1].Raw, d.env.Tools)
	if err != nil || prev.Type != protocol.TurnFinal {
		return protocol.ModelTurn{}, false, nil
	}
	prev.Memory = &mem
	return prev, true, nil
}

// asksTitle dice si el primer mensaje pide el nombre del chat (@title,
// TASK-069, ADR-0043): solo en un chat web que aún lleva el nombre de las
// primeras palabras del primer mensaje y no nació en la conversación del
// sitio (ADR-0044: ahí el nombre es solo para el registro).
func (d *driver) asksTitle() (bool, error) {
	if !d.webPrompt() || d.run.ChatID == "" {
		return false, nil
	}
	c, err := d.st.GetChat(d.bg, d.run.ChatID)
	if err != nil {
		return false, err
	}
	return c.TitleSource == store.TitleFirstMessage && c.Origin != store.OriginSite, nil
}

// nameChat guarda el nombre que propuso la IA si el chat aún no tiene el de
// la IA ni el del usuario y no es de origen site. Un fallo al guardar un
// nombre no detiene la tarea.
func (d *driver) nameChat(title string) {
	if title == "" || d.run.ChatID == "" || !d.webPrompt() {
		return
	}
	c, err := d.st.GetChat(d.bg, d.run.ChatID)
	if err != nil || c.Origin == store.OriginSite {
		return
	}
	_, _ = d.st.SetAITitle(d.bg, c.ID, title)
}
