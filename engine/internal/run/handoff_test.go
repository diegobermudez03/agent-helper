package run

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// TASK-022: cuando la conversación del proveedor llega a su tope a mitad de
// un ciclo, el siguiente texto va a una conversación nueva con un traspaso
// (instrucciones completas, mensaje del usuario, contexto, lo hecho y los
// resultados nuevos). El ciclo sigue ahí y termina bien. No hay dos traspasos
// seguidos aunque el tope sea menor que el propio traspaso.
func TestHandoffWhenConversationGrows(t *testing.T) {
	h := newHarness(t)
	h.write("a.go", "package a\n// TODO: uno\n")
	c := newChatSim(h)
	c.r.cfg.HandoffContext = func(context.Context, store.Run) (string, error) {
		return "Context from earlier work on project \"demo\".\nProject memory:\n- usa tabs\n", nil
	}
	run := c.start(StartRequest{ConversationBudget: 3000, MaxMessageBytes: 24000})
	h.setMode(store.PermissionAcceptEdits)
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return turn(tc("read_files", obj{"paths": []string{"a.go"}}))
		case 2:
			return turn(tc("apply_patch", patchArgs(h, "a.go", "// TODO: uno", "// hecho")))
		case 3:
			return turn(tc("list_dir", obj{}))
		case 4:
			return final("Listo.")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if len(c.prompts) != 4 {
		t.Fatalf("mensajes = %d, se esperaban 4 (el traspaso no gasta uno más)", len(c.prompts))
	}
	handoff := c.prompts[1]
	for _, want := range []string{
		protocol.Marker(run.ID, 2) + "\n", "agent-helper protocol v2", "- read_output {action_id*",
		"continues a task that started in another conversation with you (the previous conversation grew too long)",
		"The user's message, which opened the task:\nfix it\n", "Project memory:\n- usa tabs",
		"Done so far in this task (1 replies of yours):\n- step 1: read_files {\"paths\":[\"a.go\"]} → ok\n",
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
	// (sin traspaso seguido aunque ya pase del tope)…
	if third := c.prompts[2]; !strings.Contains(third, "Engine message (same conversation)") || strings.Contains(third, "agent-helper protocol v2") {
		t.Fatalf("tercer mensaje:\n%s", third)
	}
	// …y el siguiente vuelve a pasar a otra, con el archivo cambiado.
	if fourth := c.prompts[3]; !strings.Contains(fourth, "the previous conversation grew too long") || !strings.Contains(fourth, "Files changed in this task: a.go") {
		t.Fatalf("cuarto mensaje:\n%s", fourth)
	}
	chat, _ := h.st.GetChat(context.Background(), run.ChatID)
	hs, _ := h.st.Handoffs(context.Background(), run.ID)
	if chat.Conversation != 3 || len(hs) != 2 || hs[0].Step != 1 || hs[1].Step != 3 || hs[0].Reason != HandoffBudget {
		t.Fatalf("chat = %+v, traspasos = %+v", chat, hs)
	}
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
	if err := c.r.Reply(ctx, r.ID, 0, "```json\n"+turn(tc("read_files", obj{"paths": []string{"a.go"}}))+"\n```"); err != nil {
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
		!strings.Contains(r.PendingPrompt, "read_output") {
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
