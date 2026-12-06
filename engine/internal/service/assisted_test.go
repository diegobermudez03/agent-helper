package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// reply entrega la respuesta del chat al texto pendiente y espera el
// siguiente estado estable.
func (h *harness) reply(d api.RunDetail, text, want string) api.RunDetail {
	h.t.Helper()
	h.must(api.MethodRunsReply, api.ReplyParams{RunID: d.Run.ID, Step: d.Run.StepCount, Text: text}, nil)
	return h.waitState(d.Run.ID, want)
}

// Recorrido de la sesión asistida por el socket, como lo haría la extensión:
// leer el texto a insertar, entregar respuestas del chat (una inválida),
// aprobar un parche y terminar.
func TestAssistedRunOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("assisted:chatgpt")
	r := h.startRun(c.ID, "crea notes.txt")

	d := h.waitState(r.ID, api.RunAwaitingReply)
	first := d.Run.PendingPrompt
	for _, want := range []string{"```json", "crea notes.txt", "apply_patch {base_version: string", "files: [{base_version*: string", "read_files {", "read_more {"} {
		if !strings.Contains(first, want) {
			t.Fatalf("first prompt lacks %q:\n%s", want, first)
		}
	}
	if d.Run.StepCount != 0 || d.Run.ReplyDelivered || d.Run.Driving {
		t.Fatalf("run = %+v", d.Run)
	}
	var chats api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{ProjectID: c.ProjectID}, &chats)
	if chats.Chats[0].ActiveRunState != api.RunAwaitingReply {
		t.Fatalf("chats = %+v", chats.Chats)
	}

	// El chat contesta en prosa: perdió el protocolo, así que la corrección
	// lleva las instrucciones completas (TASK-050).
	d = h.reply(d, "Claro, primero voy a mirar la carpeta.", api.RunAwaitingReply)
	if d.ContractErrors != 1 || d.Run.StepCount != 1 || len(d.Actions) != 0 || d.Run.FormatErrorsInRow != 1 {
		t.Fatalf("after invalid reply: %+v", d)
	}
	if p := d.Run.PendingPrompt; !strings.HasPrefix(p, protocol.Marker(r.ID, 2)+"\nEngine message") || !strings.Contains(p, "did not follow the agent-helper protocol") ||
		!strings.Contains(p, "read_files {") || !strings.Contains(p, "The user's computer:") || !strings.HasSuffix(p, "shows a tool's arguments.\n") {
		t.Fatalf("correction prompt:\n%s", p)
	}

	// Respuesta válida, tal como se lee de la página: texto y bloque de código.
	d = h.reply(d, "```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"list_dir\",\"args\":{\"path\":\".\"}}]}\n```", api.RunAwaitingReply)
	if len(d.Actions) != 1 || d.Actions[0].Status != string(protocol.ResultOK) || !strings.Contains(d.Actions[0].Output, "main.go") {
		t.Fatalf("list_dir: %+v", d.Actions)
	}
	if p := d.Run.PendingPrompt; !strings.Contains(p, "Results of your tool calls") || !strings.Contains(p, "main.go") {
		t.Fatalf("results prompt:\n%s", p)
	}

	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"notes.txt","base_version":"new","content":"hola\n"}}]}`, api.RunAwaitingApproval)
	act := awaitingAction(t, d)
	if d.Run.PendingPrompt != "" {
		t.Fatalf("pending prompt while awaiting approval: %q", d.Run.PendingPrompt)
	}
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: act.ID, Approve: true}, nil)
	d = h.waitState(r.ID, api.RunAwaitingReply)
	if b, err := os.ReadFile(filepath.Join(h.project, "notes.txt")); err != nil || string(b) != "hola\n" {
		t.Fatalf("notes.txt = %q, %v", b, err)
	}
	if !strings.Contains(d.Run.PendingPrompt, `\"status\":\"ok\"`) && !strings.Contains(d.Run.PendingPrompt, `"status":"ok"`) {
		t.Fatalf("patch result prompt:\n%s", d.Run.PendingPrompt)
	}

	// Cierra sin memoria tras crear un archivo: el motor se lo recuerda una
	// vez (ADR-0026) y la respuesta repetida con memoria la guarda.
	d = h.reply(d, `{"type":"final","text":"Creé notes.txt."}`, api.RunAwaitingReply)
	if p := d.Run.PendingPrompt; !strings.Contains(p, "changed files (notes.txt)") || !strings.Contains(p, "@memory") || d.Run.StepCount != 4 {
		t.Fatalf("memory reminder (step %d):\n%s", d.Run.StepCount, p)
	}
	d = h.reply(d, `{"type":"final","text":"Creé notes.txt.","memory":"Goal: notas\nState: notes.txt creado"}`, api.RunCompleted)
	if d.Run.FinalText != "Creé notes.txt." || d.Run.PendingPrompt != "" || d.ContractErrors != 1 || d.Run.MemorySavedRev == 0 {
		t.Fatalf("final = %+v", d)
	}
}

// Una respuesta repetida (reintento de la extensión) o de otro paso no se
// toma como respuesta del paso actual.
func TestAssistedReplyGuards(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("assisted:gemini")
	r := h.startRun(c.ID, "lista la carpeta")
	d := h.waitState(r.ID, api.RunAwaitingReply)

	bad := []api.ReplyParams{
		{RunID: r.ID, Step: 1, Text: `{"type":"final","text":"x"}`},
		{RunID: r.ID, Step: 0, Text: "  "},
		{RunID: "run_x", Step: 0, Text: "x"},
	}
	for i, want := range []string{api.CodeWrongState, api.CodeInvalid, api.CodeNotFound} {
		if err := h.call(api.MethodRunsReply, bad[i], nil); code(err) != want {
			t.Errorf("reply %+v: %v, want %s", bad[i], err, want)
		}
	}
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"list_dir","args":{}}]}`, api.RunAwaitingReply)
	// La misma respuesta otra vez (paso 0) ya no corresponde.
	if err := h.call(api.MethodRunsReply, api.ReplyParams{RunID: r.ID, Step: 0, Text: `{"type":"final","text":"x"}`}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("stale reply: %v", err)
	}
	if d.Run.StepCount != 1 || d.Run.State != api.RunAwaitingReply {
		t.Fatalf("run = %+v", d.Run)
	}
	// Una ejecución que no es asistida no acepta respuestas.
	_, c2 := h.chat("script:patch")
	r2 := h.startRun(c2.ID, "crea notes.txt")
	h.waitState(r2.ID, api.RunAwaitingApproval)
	if err := h.call(api.MethodRunsReply, api.ReplyParams{RunID: r2.ID, Step: 1, Text: "x"}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("reply to awaiting_approval: %v", err)
	}
}

// Reiniciar el motor mientras espera la respuesta no pierde el texto
// pendiente; una respuesta entregada justo antes del apagado tampoco se pierde.
func TestAssistedSurvivesRestart(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("assisted:deepseek")
	r := h.startRun(c.ID, "lista la carpeta")
	before := h.waitState(r.ID, api.RunAwaitingReply)
	h.stop()
	h.start(0)
	after := h.waitState(r.ID, api.RunAwaitingReply)
	if after.Run.PendingPrompt == "" || after.Run.PendingPrompt != before.Run.PendingPrompt || after.Run.StepCount != 0 {
		t.Fatalf("pending prompt changed across restart:\nbefore %q\nafter %q", before.Run.PendingPrompt, after.Run.PendingPrompt)
	}

	// Respuesta guardada pero sin procesar (corte entre runs.reply y el
	// driver): al arrancar, el motor la procesa sin pedirla otra vez.
	h.stop()
	st, err := store.Open(context.Background(), filepath.Join(h.base, "agentd.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetReply(context.Background(), r.ID, 0, `{"type":"final","text":"Hecho."}`); err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetRun(context.Background(), r.ID)
	run := got
	run.State = store.RunRunning // el driver la había tomado cuando se cortó
	if err := st.SaveRun(context.Background(), &run, store.RunAwaitingReply); err != nil {
		t.Fatal(err)
	}
	st.Close()
	h.start(0)
	d := h.waitState(r.ID, api.RunCompleted)
	if d.Run.FinalText != "Hecho." {
		t.Fatalf("run = %+v", d.Run)
	}
}

func TestAssistedCancelWhileAwaitingReply(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("assisted:chatgpt")
	r := h.startRun(c.ID, "algo")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	h.must(api.MethodRunsCancel, api.RunParams{RunID: r.ID}, nil)
	d2 := h.waitState(r.ID, api.RunCancelled)
	if d2.Run.PendingPrompt != "" {
		t.Fatalf("cancelled run still shows a pending prompt")
	}
	if err := h.call(api.MethodRunsReply, api.ReplyParams{RunID: r.ID, Step: d.Run.StepCount, Text: `{"type":"final","text":"x"}`}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("reply after cancel: %v", err)
	}
	// El chat queda libre.
	h.startRun(c.ID, "otra")
}

func TestProjectSummary(t *testing.T) {
	h := newHarness(t, 0)
	p, c := h.chat("script:patch")
	var sum api.SummaryResult
	h.must(api.MethodProjectsSummary, api.ProjectParams{ProjectID: p.ID}, &sum)
	if !strings.Contains(sum.Text, "No earlier tasks") {
		t.Fatalf("empty summary:\n%s", sum.Text)
	}
	r := h.startRun(c.ID, "crea\nnotes.txt")
	act := awaitingAction(t, h.waitState(r.ID, api.RunAwaitingApproval))
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: act.ID, Approve: true}, nil)
	h.waitState(r.ID, api.RunCompleted)

	h.must(api.MethodProjectsSummary, api.ProjectParams{ProjectID: p.ID}, &sum)
	for _, want := range []string{`project "proj"`, "1. Task: crea notes.txt", "Outcome: completed. Listo.", "Files changed: notes.txt"} {
		if !strings.Contains(sum.Text, want) {
			t.Fatalf("summary lacks %q:\n%s", want, sum.Text)
		}
	}
	if err := h.call(api.MethodProjectsSummary, api.ProjectParams{ProjectID: "prj_x"}, nil); code(err) != api.CodeNotFound {
		t.Fatalf("unknown project: %v", err)
	}
}
