package run

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Traspaso a una conversación nueva del chat web (TASK-022, ADR-0023;
// notas de la IA, TASK-034, ADR-0026).
//
// Un chat lógico del motor puede ocupar varias conversaciones del proveedor
// seguidas. Cuando la actual crece demasiado (Chat.ConversationBytes llega a
// Run.ConversationBudget), el chat avisa que llegó a su límite o el usuario lo
// pide, el siguiente texto del ciclo va a una conversación nueva: lleva las
// instrucciones completas, un traspaso (mensaje del usuario, contexto del
// proyecto, lo hecho en el ciclo) y los resultados nuevos. El texto del
// traspaso no gasta un mensaje más: reemplaza al que tocaba.
//
// Por tamaño, antes del traspaso el motor pide a la IA, en la conversación
// que se cierra, notas para la siguiente (Run.NotesStep): un mensaje más por
// traspaso, sin los resultados nuevos (esos van en el traspaso). Si la
// respuesta no trae notas, si el chat ya no acepta mensajes o si el usuario
// pide seguir en otra, el traspaso sale sin notas, como antes.

// Topes del traspaso: va dentro de un mensaje con tope de tamaño. Con notas
// de la IA, el contexto del proyecto y la lista de llamadas se acortan: las
// notas cuentan lo mismo desde dentro.
const (
	handoffGoalBytes         = 4 << 10
	handoffContextBytes      = 6 << 10
	handoffDoneBytes         = 6 << 10
	handoffContextNotesBytes = 3 << 10
	handoffDoneNotesBytes    = 3 << 10
	handoffArgsBytes         = 160
	handoffErrorBytes        = 160
	handoffFiles             = 30
	// maxStoredNotesRaw recorta lo que se guarda de la respuesta con notas.
	maxStoredNotesRaw = 16 << 10
)

// notesAskChars es el largo que se pide a las notas; el tope duro es
// protocol.MaxNotesBytes.
const notesAskChars = 4000

// notesRequestText pide a la IA notas para la conversación siguiente, en la
// que se cierra. Va sin los resultados de sus últimas llamadas: los recibe
// en la conversación nueva.
func notesRequestText() string {
	return fmt.Sprintf("Engine message (same conversation). This conversation is near the chat's length limit, so the task continues in a new conversation, where you will not see this one. Before it closes, write notes for yourself there: what the user wants, what is done, what is left (next steps), decisions taken, and facts you would otherwise have to look up again (paths, names, values, errors, commands that worked). The engine also sends there the user's message, the list of your tool calls with their action_id (read_more {\"id\":\"<action_id>\"} shows a saved result again), the files changed, the last command and its exit code, and the results of your last calls (you will see them there, not here), so do not copy those. %s At most about %d characters. Do not call tools now.\n"+
		"Reply with only your notes, between two lines of four tildes, with @notes as the first line:\n~~~~\n@notes\n<your notes>\n~~~~\n", excerptHelp(), notesAskChars)
}

// checkConversation decide, si la conversación del proveedor llegó a su
// tope, que el texto del paso actual pida notas a la IA (tras una respuesta
// con llamadas) o vaya ya a una conversación nueva. Solo a mitad del ciclo:
// el primer mensaje lo decide el servicio al crear la ejecución.
func (d *driver) checkConversation() error {
	r := d.run
	// Nunca dos traspasos seguidos: con un tope menor que el propio texto
	// del traspaso, cada mensaje abriría otra conversación. Tampoco otra
	// petición de notas sobre la que ya está pendiente.
	if r.ConversationBudget <= 0 || r.StepCount == 0 || r.Reply != "" || r.NewConversation() || r.NotesRequest() ||
		r.HandoffStep == r.StepCount-1 {
		return nil
	}
	c, err := d.st.GetChat(d.bg, r.ChatID)
	if err != nil {
		return err
	}
	if c.ConversationBytes < r.ConversationBudget {
		return nil
	}
	size := fmt.Sprintf("conversation %d has %d bytes, limit %d", c.Conversation, c.ConversationBytes, r.ConversationBudget)
	steps, err := d.st.Steps(d.bg, r.ID)
	if err != nil {
		return err
	}
	// Las notas se piden cuando la IA está trabajando (su última respuesta
	// llamó herramientas). Tras una corrección o un recordatorio, el
	// traspaso sale sin notas.
	if n := len(steps); n > 0 && steps[n-1].Kind == store.StepTurn {
		d.run.NotesStep = r.StepCount
		return d.save(store.RunRunning, fmt.Sprintf("notes_request: step %d (%s)", r.StepCount+1, size))
	}
	d.run.HandoffStep, d.run.HandoffReason = r.StepCount, HandoffBudget
	return d.save(store.RunRunning, fmt.Sprintf("new_conversation: step %d (%s)", r.StepCount+1, size))
}

// takeNotes procesa la respuesta a la petición de notas: las guarda (si las
// trae) en un paso notes y deja el texto siguiente como traspaso por tamaño.
// Una respuesta sin notas no se corrige (cuesta otro mensaje en una
// conversación llena): el traspaso sale sin ellas.
func (d *driver) takeNotes(resp model.Response) error {
	raw, notes, ok := resp.Text, "", false
	if resp.Turn != nil {
		raw = mustJSON(resp.Turn)
	} else {
		notes, ok = protocol.ParseNotes(raw)
	}
	next := d.run
	next.StepCount++
	next.Reply, next.PendingPrompt, next.HandoffNotes = "", "", ""
	next.HandoffStep, next.HandoffReason = next.StepCount, HandoffBudget
	got := "the reply had no notes"
	if ok {
		next.HandoffNotes = clip(notes, protocol.MaxNotesBytes, "\n[notes truncated]")
		got = fmt.Sprintf("with %d bytes of notes", len(next.HandoffNotes))
	}
	next.Reason = fmt.Sprintf("new_conversation: step %d (%s, %s)", next.StepCount+1, HandoffBudget, got)
	step := &store.Step{Kind: store.StepNotes, Raw: clip(raw, maxStoredNotesRaw, "\n[reply truncated]")}
	if err := d.appendStep(&next, step, nil); err != nil {
		return err
	}
	d.r.emit(Event{Kind: EventModelTurn, Run: d.run, Text: raw})
	return nil
}

// handoffText arma el traspaso: por qué hay una conversación nueva, el
// mensaje del usuario, las notas de la IA (si las escribió), el contexto del
// proyecto y lo hecho en el ciclo.
func (d *driver) handoffText(acts []store.Action, steps []store.Step) (string, error) {
	r := d.run
	context := r.Context
	if d.r.cfg.HandoffContext != nil {
		c, err := d.r.cfg.HandoffContext(d.bg, r)
		if err != nil {
			return "", err
		}
		context = c
	}
	notes := strings.TrimSpace(r.NotesForHandoff())
	contextBytes, doneBytes := handoffContextBytes, handoffDoneBytes
	if notes != "" {
		contextBytes, doneBytes = handoffContextNotesBytes, handoffDoneNotesBytes
	}
	var b strings.Builder
	why := map[string]string{
		HandoffBudget:   "the previous conversation grew too long",
		HandoffProvider: "the chat said the previous conversation reached its limit",
		HandoffUser:     "the user asked to continue in a new conversation",
	}[r.HandoffReason]
	if why == "" {
		why = "the previous conversation cannot continue"
	}
	if r.SwitchProvider() != "" {
		// Otro chat web (TASK-040): la conversación anterior era de otro
		// asistente, en otro sitio. El chat del motor aún es el de antes:
		// cambia cuando este chat responde.
		from := "another AI chat"
		if c, err := d.st.GetChat(d.bg, r.ChatID); err == nil && c.Transport != r.HandoffProvider {
			from = fmt.Sprintf("another AI chat (%s)", providerName(c.Transport))
		}
		fmt.Fprintf(&b, "This conversation continues a task that started in %s, which could not go on (usually because it reached its usage limit), so the user moved the task here. You have not seen that conversation: the engine kept everything, and this is where the task stands.\n\n", from)
	} else {
		fmt.Fprintf(&b, "This conversation continues a task that started in another conversation with you (%s). You have not seen it: the engine kept everything, and this is where the task stands.\n\n", why)
	}
	b.WriteString("The user's message, which opened the task:\n")
	b.WriteString(clip(r.Goal, handoffGoalBytes, "\n[message truncated]"))
	b.WriteString("\n")
	if notes != "" {
		b.WriteString("\nYour notes, written at the end of the previous conversation:\n")
		b.WriteString(expandExcerpts(notes, acts, excerptBudget(r.MaxMessageBytes)))
		b.WriteString("\n")
	}
	if context = strings.TrimSpace(context); context != "" {
		b.WriteString("\n")
		b.WriteString(clip(context, contextBytes, "\n[context truncated]"))
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "\nDone so far in this task (%d replies of yours), each call with its action_id in brackets. To see a result again, call read_more {\"id\":\"<action_id>\"}: it returns the saved result without running anything again.\n", r.StepCount)
	b.WriteString(doneList(acts, doneBytes, true))
	b.WriteString(d.engineState(acts))
	b.WriteString(newsLine(steps))
	return b.String(), nil
}

// newsLine anuncia lo nuevo que sigue al traspaso: lo que respondió el motor
// a la última respuesta de la IA que no fueron notas.
func newsLine(steps []store.Step) string {
	for i := len(steps) - 1; i >= 0; i-- {
		switch st := steps[i]; st.Kind {
		case store.StepNotes:
			continue
		case store.StepTurn:
			return fmt.Sprintf("\nThe results of your last calls (step %d) follow.\n", st.N)
		case store.StepMemoryReminder:
			return "\nYour last reply closed the task without \"memory\"; the engine's reminder follows.\n"
		case store.StepContractError:
			return "\nYour last reply did not follow the protocol; the engine's correction follows.\n"
		}
		return ""
	}
	return ""
}

// doneList es una línea por llamada (herramienta, argumentos recortados y
// resultado), de la más vieja a la más nueva, en limit bytes como mucho. Si
// no caben, se omiten las más viejas. withIDs añade el action_id de cada
// una (el traspaso: read_more lee su resultado guardado, TASK-058).
func doneList(acts []store.Action, limit int, withIDs bool) string {
	if len(acts) == 0 {
		return "(no tool calls yet)\n"
	}
	lines := make([]string, len(acts))
	for i, a := range acts {
		status := string(a.State)
		if res := decodeResult(a); res != nil {
			status = string(res.Status)
			switch {
			case res.Status != protocol.ResultOK && res.Error != "":
				status += ": " + oneLine(res.Error, handoffErrorBytes)
			case res.TimedOut:
				status += " (timed out)"
			case res.ExitCode != nil:
				status += fmt.Sprintf(" (exit_code %d)", *res.ExitCode)
			}
			if res.Reason != "" {
				status += "; reason: " + oneLine(res.Reason, handoffErrorBytes)
			}
		}
		id := ""
		if withIDs {
			id = " [" + a.ID + "]"
		}
		lines[i] = fmt.Sprintf("- step %d%s: %s %s → %s\n", a.Step, id, a.Tool, oneLine(a.Args, handoffArgsBytes), status)
	}
	size, first := 0, len(lines)
	for first > 0 && size+len(lines[first-1]) <= limit {
		first--
		size += len(lines[first])
	}
	var b strings.Builder
	if first > 0 {
		fmt.Fprintf(&b, "(%d earlier calls omitted)\n", first)
	}
	for _, l := range lines[first:] {
		b.WriteString(l)
	}
	return b.String()
}

// changedPaths son las rutas que el ciclo cambió con éxito con las
// herramientas de archivos.
func changedPaths(acts []store.Action) []string {
	var out []string
	for _, a := range acts {
		if a.Tool != PatchTool && a.Tool != "delete_path" && a.Tool != "move_path" {
			continue
		}
		res := decodeResult(a)
		if res == nil || res.Status != protocol.ResultOK {
			continue
		}
		var args struct {
			Path string `json:"path"`
			From string `json:"from"`
			To   string `json:"to"`
		}
		if json.Unmarshal([]byte(a.Args), &args) != nil {
			continue
		}
		for _, p := range []string{args.Path, args.From, args.To} {
			if p != "" && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// oneLine junta las líneas de s y la recorta a n bytes.
func oneLine(s string, n int) string {
	return clip(strings.Join(strings.Fields(s), " "), n, "…")
}
