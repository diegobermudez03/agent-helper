package run

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// ADR-0044: en un chat de origen site (nació en una conversación en la que
// la persona ya escribía a mano), un ciclo que cambia archivos y cierra sin
// memoria no recibe el recordatorio: la memoria es la propia conversación.
func TestNoMemoryReminderInSiteChat(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	if err := h.st.SetChatOrigin(ctx, h.chat.ID, store.OriginSite); err != nil {
		t.Fatal(err)
	}
	h.write("a.go", "package a\n// TODO\n")
	h.setMode(store.PermissionAcceptEdits)
	c := newChatSim(h)
	run := c.start(StartRequest{MaxMessageBytes: 24000})
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return turn(tc("apply_patch", patchArgs(h, "a.go", "// TODO", "// hecho")))
		case 2:
			return final("Listo.")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if steps, _ := h.st.Steps(ctx, run.ID); len(steps) != 2 {
		t.Fatalf("pasos = %+v", steps)
	}
}

// Las instrucciones dicen que el protocolo vale solo para los mensajes con
// marca y que lo demás es contexto (ADR-0044); la tarjeta no cambia.
func TestWebPromptHybridRule(t *testing.T) {
	p := WebSystemPrompt(nil)
	for _, want := range []string{"start with an [agent-helper:…] mark", "without the mark, answer normally", "without the mark is context"} {
		if !strings.Contains(p, want) {
			t.Fatalf("las instrucciones no traen %q", want)
		}
	}
}

// runs.cancel con motivo: la persona siguió escribiendo a mano durante la
// tarea (ADR-0044). Un motivo desconocido no cancela.
func TestCancelUserTookOver(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	c := newChatSim(h)
	run := c.start(StartRequest{MaxMessageBytes: 24000})
	if _, err := c.r.CancelAs(ctx, run.ID, "otro"); err == nil {
		t.Fatal("aceptó un motivo desconocido")
	}
	got, err := c.r.CancelAs(ctx, run.ID, ReasonUserTookOver)
	if err != nil {
		t.Fatal(err)
	}
	h.want(got, store.RunCancelled, ReasonUserTookOver)
}

// Un ciclo que reenvía las instrucciones tras mensajes escritos a mano sigue
// en la misma conversación del proveedor: la guarda de contenido externo
// (ADR-0029) sigue con él, y con el ciclo siguiente de intro corta.
func TestGuardFollowsResentIntro(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.setMode(store.PermissionNoAsk)
	h.writeBytes("factura.pdf", injectedPDF())
	start := func(req StartRequest, replies ...string) store.Run {
		t.Helper()
		h.model.inner = &model.Scripted{Replies: replies}
		req.ChatID, req.Goal = h.chat.ID, "next"
		run, err := h.r.Start(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	h.want(start(StartRequest{Intro: store.IntroFull}, turn(tc("read_file", obj{"path": "factura.pdf"})), final("resumen")), store.RunCompleted, "")
	for i, req := range []StartRequest{{Intro: store.IntroFull, Resent: true, OutsideMessages: 2}, {Intro: store.IntroShort}} {
		run := start(req, turn(tc("run_command", cmdArgs("true"))), final("ok"))
		h.want(run, store.RunAwaitingApproval, ReasonApproval)
		if got := GuardSources(h.actions(run.ID)[0]); !slices.Equal(got, []string{"factura.pdf"}) {
			t.Fatalf("ciclo %d: guarda = %q", i+2, got)
		}
		h.approveAll(run.ID, true)
		h.want(h.resume(run.ID), store.RunCompleted, "")
	}
	if _, err := h.r.Create(ctx, StartRequest{ChatID: h.chat.ID, Goal: "x", Intro: store.IntroShort, Resent: true}); err == nil {
		t.Fatal("aceptó un reenvío con intro corta")
	}
}
