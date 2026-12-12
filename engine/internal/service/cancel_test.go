package service

import (
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

const finalBlock = "~~~~\n@final\nok\n~~~~"

// runs.cancel {reason: user_took_over}: la persona escribió a mano durante la
// tarea; el motivo queda en la tarea (ADR-0044).
func TestCancelUserTookOverOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	r := h.startRun("assisted:chatgpt", "crea notas.md")
	h.waitState(r.ID, api.RunAwaitingReply)
	if err := h.call(api.MethodRunsCancel, api.CancelParams{RunID: r.ID, Reason: "otro"}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("motivo desconocido: %v", err)
	}
	h.must(api.MethodRunsCancel, api.CancelParams{RunID: r.ID, Reason: api.CancelUserTookOver}, nil)
	d := h.waitState(r.ID, api.RunCancelled)
	if d.Run.Reason != "user_took_over" {
		t.Fatalf("motivo = %q", d.Run.Reason)
	}
}
