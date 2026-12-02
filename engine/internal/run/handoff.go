package run

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Traspaso a una conversación nueva del chat web (TASK-022, ADR-0023).
//
// Un chat lógico del motor puede ocupar varias conversaciones del proveedor
// seguidas. Cuando la actual crece demasiado (Chat.ConversationBytes llega a
// Run.ConversationBudget), el chat avisa que llegó a su límite o el usuario lo
// pide, el siguiente texto del ciclo va a una conversación nueva: lleva las
// instrucciones completas, un traspaso (mensaje del usuario, contexto del
// proyecto, lo hecho en el ciclo) y los resultados nuevos. El texto del
// traspaso no gasta un mensaje más: reemplaza al que tocaba.

// Topes del traspaso: va dentro de un mensaje con tope de tamaño.
const (
	handoffGoalBytes    = 4 << 10
	handoffContextBytes = 6 << 10
	handoffDoneBytes    = 6 << 10
	handoffArgsBytes    = 160
	handoffErrorBytes   = 160
	handoffFiles        = 30
)

// checkConversation marca el paso actual como traspaso si la conversación
// del proveedor llegó a su tope. Solo a mitad del ciclo: el primer mensaje lo
// decide el servicio al crear la ejecución.
func (d *driver) checkConversation() error {
	r := d.run
	// Nunca dos traspasos seguidos: con un tope menor que el propio texto
	// del traspaso, cada mensaje abriría otra conversación.
	if r.ConversationBudget <= 0 || r.StepCount == 0 || r.Reply != "" || r.NewConversation() || r.HandoffStep == r.StepCount-1 {
		return nil
	}
	c, err := d.st.GetChat(d.bg, r.ChatID)
	if err != nil {
		return err
	}
	if c.ConversationBytes < r.ConversationBudget {
		return nil
	}
	d.run.HandoffStep, d.run.HandoffReason = r.StepCount, HandoffBudget
	return d.save(store.RunRunning, fmt.Sprintf("new_conversation: step %d (conversation %d has %d bytes, limit %d)",
		r.StepCount+1, c.Conversation, c.ConversationBytes, r.ConversationBudget))
}

// handoffText arma el traspaso: por qué hay una conversación nueva, el
// mensaje del usuario, el contexto del proyecto y lo hecho en el ciclo.
func (d *driver) handoffText(acts []store.Action) (string, error) {
	r := d.run
	context := r.Context
	if d.r.cfg.HandoffContext != nil {
		c, err := d.r.cfg.HandoffContext(d.bg, r)
		if err != nil {
			return "", err
		}
		context = c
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
	fmt.Fprintf(&b, "This conversation continues a task that started in another conversation with you (%s). You have not seen it: the engine kept everything, and this is where the task stands.\n\n", why)
	b.WriteString("The user's message, which opened the task:\n")
	b.WriteString(clip(r.Goal, handoffGoalBytes, "\n[message truncated]"))
	b.WriteString("\n")
	if context = strings.TrimSpace(context); context != "" {
		b.WriteString("\n")
		b.WriteString(clip(context, handoffContextBytes, "\n[context truncated]"))
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "\nDone so far in this task (%d replies of yours):\n", r.StepCount)
	b.WriteString(doneList(acts))
	if files := changedPaths(acts); len(files) > 0 {
		more := ""
		if len(files) > handoffFiles {
			more = fmt.Sprintf(" and %d more", len(files)-handoffFiles)
			files = files[:handoffFiles]
		}
		fmt.Fprintf(&b, "Files changed in this task: %s%s\n", strings.Join(files, ", "), more)
	}
	if dir := currentDir(acts); dir != "" {
		fmt.Fprintf(&b, "The terminal is in %s (the next run_command starts there).\n", dir)
	}
	if r.StepCount > 0 {
		last := lastStep(acts)
		if last == r.StepCount {
			fmt.Fprintf(&b, "\nThe results of your last calls (step %d) follow.\n", last)
		} else {
			b.WriteString("\nYour last reply did not follow the protocol; the engine's correction follows.\n")
		}
	}
	return b.String(), nil
}

// doneList es una línea por llamada (herramienta, argumentos recortados y
// resultado), de la más vieja a la más nueva. Si no caben, se omiten las
// más viejas.
func doneList(acts []store.Action) string {
	if len(acts) == 0 {
		return "(no tool calls yet)\n"
	}
	lines := make([]string, len(acts))
	for i, a := range acts {
		status := string(a.State)
		if res := decodeResult(a); res != nil {
			status = string(res.Status)
			if res.Status != protocol.ResultOK && res.Error != "" {
				status += ": " + oneLine(res.Error, handoffErrorBytes)
			}
		}
		lines[i] = fmt.Sprintf("- step %d: %s %s → %s\n", a.Step, a.Tool, oneLine(a.Args, handoffArgsBytes), status)
	}
	size, first := 0, len(lines)
	for first > 0 && size+len(lines[first-1]) <= handoffDoneBytes {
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

func lastStep(acts []store.Action) int {
	n := 0
	for _, a := range acts {
		n = max(n, a.Step)
	}
	return n
}

// oneLine junta las líneas de s y la recorta a n bytes.
func oneLine(s string, n int) string {
	return clip(strings.Join(strings.Fields(s), " "), n, "…")
}
