package run

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// TASK-022 y TASK-034: cuando la conversación del proveedor llega a su tope a
// mitad de un ciclo, el motor pide a la IA notas en esa conversación (sin los
// resultados nuevos) y el siguiente texto va a una conversación nueva con un
// traspaso (instrucciones completas, mensaje del usuario, las notas,
// contexto, lo hecho y los resultados nuevos). Si la respuesta no trae notas,
// el traspaso sale sin ellas. El ciclo sigue y termina bien. No hay dos
// traspasos seguidos aunque el tope sea menor que el propio traspaso.
func TestHandoffWhenConversationGrows(t *testing.T) {
	h := newHarness(t)
	h.write("a.go", "package a\n// TODO: uno\n")
	c := newChatSim(h)
	c.r.cfg.HandoffContext = func(context.Context, store.Run) (string, error) {
		return "Context from earlier work on project \"demo\".\nProject memory:\n- usa tabs\n", nil
	}
	run := c.start(StartRequest{ConversationBudget: 3000, MaxMessageBytes: 24000})
	h.setMode(store.PermissionAcceptEdits)
	notes := "- a.go tiene un TODO en la línea 2\n- falta: cambiarlo por \"hecho\""
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return turn(tc("read_files", obj{"files": []obj{{"path": "a.go"}}}))
		case 2:
			return mustJSON(map[string]string{"type": "notes", "text": notes})
		case 3:
			return turn(tc("apply_patch", patchArgs(h, "a.go", "// TODO: uno", "// hecho")))
		case 4:
			return turn(tc("list_dir", obj{}))
		case 5:
			return turn(tc("list_dir", obj{})) // no son notas
		case 6:
			return finalWithMemory("Listo.", "Goal: arreglar a.go\nState: hecho")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if len(c.prompts) != 6 {
		t.Fatalf("mensajes = %d, se esperaban 6 (dos peticiones de notas y dos traspasos que reemplazan al mensaje que tocaba)", len(c.prompts))
	}
	ask := c.prompts[1]
	for _, want := range []string{protocol.Marker(run.ID, 2) + "\nEngine message (same conversation).", "write notes for yourself", "~~~~\n@notes\n<your notes>\n~~~~"} {
		if !strings.Contains(ask, want) {
			t.Fatalf("la petición de notas no trae %q:\n%s", want, ask)
		}
	}
	if strings.Contains(ask, "// TODO: uno") || strings.Contains(ask, "agent-helper protocol v3") {
		t.Fatalf("la petición de notas lleva los resultados o las instrucciones:\n%s", ask)
	}
	handoff := c.prompts[2]
	acts, _ := h.st.Actions(context.Background(), run.ID)
	for _, want := range []string{
		"Done so far in this task (2 replies of yours), each call with its action_id in brackets. To see a result again, call read_more {\"id\":\"<action_id>\"}",
		"- step 1 [" + acts[0].ID + "]: read_files {\"files\":[{\"path\":\"a.go\"}]} → ok\n",
		"@excerpt <action_id> <first line>-<last line>",
	} {
		if !strings.Contains(handoff+ask, want) {
			t.Fatalf("el traspaso no trae %q:\n%s", want, handoff)
		}
	}
	for _, want := range []string{
		protocol.Marker(run.ID, 3) + "\n", "agent-helper protocol v3", "- read_more {", "- project_history {",
		"continues a task that started in another conversation with you (the previous conversation grew too long)",
		"The user's message, which opened the task:\nfix it\n",
		"Your notes, written at the end of the previous conversation:\n" + notes + "\n", "Project memory:\n- usa tabs",
		"The results of your last calls (step 1) follow.", "// TODO: uno", "Continue the task from where it stands",
	} {
		if !strings.Contains(handoff, want) {
			t.Fatalf("el traspaso no trae %q:\n%s", want, handoff)
		}
	}
	if strings.Contains(handoff, "Engine message (same conversation)") {
		t.Fatalf("el traspaso dice que es la misma conversación:\n%s", handoff)
	}
	// Después del traspaso, la conversación nueva sigue con mensajes normales
	// (sin pedir notas ni traspasar seguido aunque ya pase del tope)…
	if fourth := c.prompts[3]; !strings.Contains(fourth, "Engine message (same conversation)") || strings.Contains(fourth, "agent-helper protocol v3") ||
		strings.Contains(fourth, "write notes") {
		t.Fatalf("cuarto mensaje:\n%s", fourth)
	}
	// …luego vuelve a pedir notas; la respuesta no las trae y el traspaso
	// sale sin ellas, con el archivo cambiado y los resultados del paso 4.
	if !strings.Contains(c.prompts[4], "write notes for yourself") {
		t.Fatalf("quinto mensaje:\n%s", c.prompts[4])
	}
	sixth := c.prompts[5]
	if !strings.Contains(sixth, "the previous conversation grew too long") || !strings.Contains(sixth, "Files changed in this task: a.go") ||
		strings.Contains(sixth, "Your notes") || !strings.Contains(sixth, "The results of your last calls (step 4) follow.") {
		t.Fatalf("sexto mensaje:\n%s", sixth)
	}
	chat, _ := h.st.GetChat(context.Background(), run.ChatID)
	hs, _ := h.st.Handoffs(context.Background(), run.ID)
	if chat.Conversation != 3 || len(hs) != 2 || hs[0].Step != 2 || hs[1].Step != 5 || hs[0].Reason != HandoffBudget ||
		hs[0].NotesBytes != len(notes) || hs[1].NotesBytes != 0 {
		t.Fatalf("chat = %+v, traspasos = %+v", chat, hs)
	}
	steps, _ := h.st.Steps(context.Background(), run.ID)
	if len(steps) != 6 || steps[1].Kind != store.StepNotes || steps[4].Kind != store.StepNotes {
		t.Fatalf("pasos = %+v", steps)
	}
}

// Si el chat ya no acepta la petición de notas (avisa que la conversación
// está llena, o la rechaza por larga) o el usuario pide seguir en otra, el
// texto pasa a ser el traspaso sin notas: no se insiste en la conversación
// llena y el tope de mensaje no baja.
func TestNotesRequestFallsBack(t *testing.T) {
	ctx := context.Background()
	for _, how := range []string{HandoffProvider, HandoffUser, "too_long"} {
		h := newHarness(t)
		h.write("a.go", "package a\n")
		c := newChatSim(h)
		run := c.start(StartRequest{ConversationBudget: 3000, MaxMessageBytes: 24000})
		r, err := c.r.Resume(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.r.Reply(ctx, r.ID, 0, "```json\n"+turn(tc("read_files", obj{"files": []obj{{"path": "a.go"}}}))+"\n```"); err != nil {
			t.Fatal(err)
		}
		r, err = c.r.Resume(ctx, r.ID)
		if err != nil || !r.NotesRequest() || r.NewConversation() || !strings.Contains(r.PendingPrompt, "write notes for yourself") {
			t.Fatalf("%s: run = %+v, %v", how, r, err)
		}
		if how == "too_long" {
			if limit, err := c.r.MessageTooLong(ctx, r.ID, 1); err != nil || limit != 24000 {
				t.Fatalf("too_long: %d, %v", limit, err)
			}
		} else if err := c.r.NewConversation(ctx, r.ID, 1, how); err != nil {
			t.Fatal(err)
		}
		r, err = c.r.Resume(ctx, r.ID)
		if err != nil || r.State != store.RunAwaitingReply || !r.NewConversation() || r.NotesRequest() || r.StepCount != 1 || r.MaxMessageBytes != 24000 {
			t.Fatalf("%s: run = %+v, %v", how, r, err)
		}
		p := r.PendingPrompt
		if !strings.Contains(p, protocol.Marker(r.ID, 2)) || !strings.Contains(p, "continues a task") || strings.Contains(p, "Your notes") ||
			!strings.Contains(p, "package a") {
			t.Fatalf("%s: traspaso:\n%s", how, p)
		}
		if err := c.r.Reply(ctx, r.ID, 1, "```json\n"+final("ok")+"\n```"); err != nil {
			t.Fatal(err)
		}
		r, _ = c.r.Resume(ctx, r.ID)
		h.want(r, store.RunCompleted, "")
		if hs, _ := h.st.Handoffs(ctx, r.ID); len(hs) != 1 || hs[0].NotesBytes != 0 {
			t.Fatalf("%s: traspasos = %+v", how, hs)
		}
	}
}

// Tras una corrección del contrato la IA no está trabajando: si la
// conversación ya pasó del tope, el traspaso sale sin pedir notas, con la
// corrección como lo nuevo.
func TestHandoffAfterContractErrorSkipsNotes(t *testing.T) {
	h := newHarness(t)
	c := newChatSim(h)
	run := c.start(StartRequest{ConversationBudget: 3000, MaxMessageBytes: 24000})
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return "no es JSON"
		case 2:
			if strings.Contains(prompt, "write notes") || !strings.Contains(prompt, "the engine's correction follows") {
				t.Fatalf("segundo mensaje:\n%s", prompt)
			}
			return final("ok")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
}

// La extensión pide la conversación nueva (el chat avisó del límite o el
// usuario lo pidió): el texto pendiente se rehace como traspaso. Pedirlo dos
// veces, o para otro paso, es wrong_state. Un rechazo por largo del traspaso
// lo rehace más corto y sigue siendo traspaso.
func TestNewConversationRequested(t *testing.T) {
	h := newHarness(t)
	h.write("a.go", "package a\n"+strings.Repeat("// relleno\n", 2000))
	c := newChatSim(h)
	ctx := context.Background()
	run := c.start(StartRequest{MaxMessageBytes: 24000})
	r, err := c.r.Resume(ctx, run.ID)
	if err != nil || r.State != store.RunAwaitingReply || r.StepCount != 0 {
		t.Fatalf("run = %+v, %v", r, err)
	}
	if err := c.r.Reply(ctx, r.ID, 0, "```json\n"+turn(tc("read_files", obj{"files": []obj{{"path": "a.go"}}}))+"\n```"); err != nil {
		t.Fatal(err)
	}
	r, err = c.r.Resume(ctx, r.ID)
	if err != nil || r.State != store.RunAwaitingReply || r.StepCount != 1 || r.NewConversation() {
		t.Fatalf("run = %+v, %v", r, err)
	}
	if err := c.r.NewConversation(ctx, r.ID, 0, HandoffUser); !errors.Is(err, ErrWrongState) {
		t.Fatalf("otro paso: %v", err)
	}
	if err := c.r.NewConversation(ctx, r.ID, 1, "whim"); err == nil {
		t.Fatal("motivo desconocido aceptado")
	}
	if err := c.r.NewConversation(ctx, r.ID, 1, HandoffProvider); err != nil {
		t.Fatal(err)
	}
	if err := c.r.NewConversation(ctx, r.ID, 1, HandoffUser); !errors.Is(err, ErrWrongState) {
		t.Fatalf("dos veces: %v", err)
	}
	r, err = c.r.Resume(ctx, r.ID)
	if err != nil || r.State != store.RunAwaitingReply || !r.NewConversation() || r.HandoffReason != HandoffProvider {
		t.Fatalf("run = %+v, %v", r, err)
	}
	if !strings.Contains(r.PendingPrompt, "the chat said the previous conversation reached its limit") || !strings.Contains(r.PendingPrompt, protocol.Marker(r.ID, 2)) {
		t.Fatalf("traspaso:\n%s", r.PendingPrompt)
	}
	if err := c.r.NewConversation(ctx, r.ID, 1, HandoffUser); !errors.Is(err, ErrWrongState) {
		t.Fatalf("ya es traspaso: %v", err)
	}
	long := len(r.PendingPrompt)
	if _, err := c.r.MessageTooLong(ctx, r.ID, 1); err != nil {
		t.Fatal(err)
	}
	r, err = c.r.Resume(ctx, r.ID)
	if err != nil || !r.NewConversation() || len(r.PendingPrompt) >= long || !strings.Contains(r.PendingPrompt, "reached its limit") ||
		!strings.Contains(r.PendingPrompt, `"more":{"id":"act_`) {
		t.Fatalf("rehecho (%d bytes, antes %d) = %+v, %v", len(r.PendingPrompt), long, r.State, err)
	}
	if err := c.r.Reply(ctx, r.ID, 1, "```json\n"+final("ok")+"\n```"); err != nil {
		t.Fatal(err)
	}
	r, err = c.r.Resume(ctx, r.ID)
	h.want(r, store.RunCompleted, "")
	if chat, _ := h.st.GetChat(ctx, r.ChatID); chat.Conversation != 2 {
		t.Fatalf("chat = %+v", chat)
	}
}

// El traspaso dice cómo terminó cada comando y el motivo de un rechazo
// (TASK-051): "ok" solo dice que la llamada corrió.
func TestDoneListShowsExitCodeAndReason(t *testing.T) {
	one, three := 1, 3
	act := func(step int, tool string, res protocol.ToolResult) store.Action {
		return store.Action{Step: step, Tool: tool, Args: `{}`, State: store.ActionDone, Result: mustJSON(res)}
	}
	got := doneList([]store.Action{
		act(1, "run_command", protocol.ToolResult{Status: protocol.ResultOK, ExitCode: &three}),
		act(1, "run_command", protocol.ToolResult{Status: protocol.ResultOK, TimedOut: true}),
		act(2, "run_command", protocol.ToolResult{Status: protocol.ResultDenied, Error: "The user rejected this command.", Reason: "usa docs"}),
		act(2, "read_files", protocol.ToolResult{Status: protocol.ResultOK}),
		act(3, "run_command", protocol.ToolResult{Status: protocol.ResultOK, ExitCode: &one}),
	}, 4000, false)
	for _, want := range []string{"→ ok (exit_code 3)\n", "→ ok (timed out)\n", "→ denied: The user rejected this command.; reason: usa docs\n", "read_files {} → ok\n", "→ ok (exit_code 1)\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %q en:\n%s", want, got)
		}
	}
}

// TASK-058: los extractos citados en las notas respetan su tope; pasado el
// tope, el traspaso dice cómo leer el resultado con read_more.
func TestExcerptsBudget(t *testing.T) {
	big := strings.Repeat("0123456789\n", 400)
	acts := []store.Action{
		{ID: "act_aa", Tool: "run_command", State: store.ActionDone, Result: mustJSON(protocol.ToolResult{Status: protocol.ResultOK, Output: big})},
		{ID: "act_bb", Tool: "run_command", State: store.ActionDone, Result: mustJSON(protocol.ToolResult{Status: protocol.ResultOK, Output: "uno\ndos\ntres\n"})},
	}
	if b := excerptBudget(16000); b != 2666 {
		t.Fatalf("budget for 16000 = %d", b)
	}
	got := expandExcerpts("nota\n@excerpt act_aa\n@excerpt act_bb lines 2-3", acts, 2666)
	if !strings.Contains(got, "[excerpt of act_aa (run_command), lines 1-400]\n0123456789") || !strings.Contains(got, "[excerpt truncated]") ||
		!strings.Contains(got, `[excerpt act_bb omitted: the excerpts reached their limit; read it with read_more {"id":"act_bb"}]`) || len(got) > 2666+400 {
		t.Fatalf("excerpts (%d bytes):\n%s", len(got), got)
	}
	got = expandExcerpts("@excerpt act_bb 2-3\n@excerpt act_bb 9-12", acts, 6000)
	if !strings.Contains(got, "lines 2-3]\ndos\ntres\n[end of excerpt]") || !strings.Contains(got, "[excerpt act_bb: lines 9-12 are not in the result]") {
		t.Fatalf("excerpts:\n%s", got)
	}
}
