package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

// El mismo proyecto usado desde dos chats con proveedores distintos: el
// historial junta las ejecuciones de ambos y una tarea nueva en otro chat
// puede empezar con el resumen de lo hecho (TASK-016).
func TestProjectHistoryAcrossChats(t *testing.T) {
	h := newHarness(t, 0)
	p, c1 := h.chat("script:patch")

	// Sin ejecuciones anteriores, with_summary no añade nada.
	_, c0 := h.chat("assisted:chatgpt")
	var r0 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c0.ID, Goal: "primera", WithSummary: true}, &r0)
	d0 := h.waitState(r0.ID, api.RunAwaitingReply)
	if d0.Run.WithSummary || strings.Contains(d0.Run.PendingPrompt, "Context from earlier work") {
		t.Fatalf("summary without earlier runs:\n%s", d0.Run.PendingPrompt)
	}
	h.must(api.MethodRunsCancel, api.RunParams{RunID: r0.ID}, nil)
	h.waitState(r0.ID, api.RunCancelled)

	r1 := h.startRun(c1.ID, "crea notes.txt")
	act := awaitingAction(t, h.waitState(r1.ID, api.RunAwaitingApproval))
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r1.ID, ActionID: act.ID, Approve: true}, nil)
	h.waitState(r1.ID, api.RunCompleted)

	// Otro chat, otro proveedor, mismo proyecto, con el resumen.
	_, c2 := h.chat("assisted:gemini")
	var r2 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c2.ID, Goal: "sigue con notes.txt", WithSummary: true}, &r2)
	d2 := h.waitState(r2.ID, api.RunAwaitingReply)
	prompt := d2.Run.PendingPrompt
	task := strings.Index(prompt, "sigue con notes.txt")
	ctx := strings.Index(prompt, "Context from earlier work")
	if !d2.Run.WithSummary || task < 0 || ctx < task || !strings.Contains(prompt, "Task: crea notes.txt") || !strings.Contains(prompt, "Files changed: notes.txt") {
		t.Fatalf("first prompt with summary:\n%s", prompt)
	}
	if d2.Run.Goal != "sigue con notes.txt" {
		t.Fatalf("goal changed: %q", d2.Run.Goal)
	}
	h.reply(d2, `{"type":"final","text":"Nada más."}`, api.RunCompleted)

	// Un cambio rechazado en un tercer chat.
	if err := os.Remove(filepath.Join(h.project, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	_, c3 := h.chat("script:patch")
	r3 := h.startRun(c3.ID, "crea notes.txt otra vez")
	act = awaitingAction(t, h.waitState(r3.ID, api.RunAwaitingApproval))
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r3.ID, ActionID: act.ID, Approve: false}, nil)
	h.waitState(r3.ID, api.RunCompleted)

	var hist api.HistoryResult
	h.must(api.MethodProjectsHistory, api.HistoryParams{ProjectID: p.ID}, &hist)
	if hist.Total != 4 || len(hist.Runs) != 4 {
		t.Fatalf("history = %+v", hist)
	}
	got := hist.Runs
	if got[0].ID != r3.ID || got[1].ID != r2.ID || got[2].ID != r1.ID || got[3].ID != r0.ID {
		t.Fatalf("order: %s %s %s %s", got[0].ID, got[1].ID, got[2].ID, got[3].ID)
	}
	if got[2].Provider != "script:patch" || got[2].ChatID != c1.ID || got[2].ChangesApplied != 1 || got[2].ChangesDenied != 0 || got[2].Actions != 2 {
		t.Fatalf("first task: %+v", got[2])
	}
	if got[1].Provider != "assisted:gemini" || got[1].ChatTitle != "chat assisted:gemini" || !got[1].WithSummary || got[1].State != api.RunCompleted {
		t.Fatalf("second task: %+v", got[1])
	}
	if got[0].ChangesApplied != 0 || got[0].ChangesDenied != 1 {
		t.Fatalf("denied task: %+v", got[0])
	}
	if got[3].State != api.RunCancelled {
		t.Fatalf("cancelled task: %+v", got[3])
	}

	h.must(api.MethodProjectsHistory, api.HistoryParams{ProjectID: p.ID, Limit: 1}, &hist)
	if hist.Total != 4 || len(hist.Runs) != 1 || hist.Runs[0].ID != r3.ID {
		t.Fatalf("limited history = %+v", hist)
	}
	if err := h.call(api.MethodProjectsHistory, api.HistoryParams{ProjectID: "prj_x"}, nil); code(err) != api.CodeNotFound {
		t.Fatalf("unknown project: %v", err)
	}
	if err := h.call(api.MethodProjectsHistory, api.HistoryParams{ProjectID: p.ID, Limit: -1}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("negative limit: %v", err)
	}
}
