package service

import (
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
)

const finalBlock = "~~~~\n@final\nok\n~~~~"

// ADR-0044: un pedido desde el panel en una conversación en la que la
// persona ya conversaba a mano crea un chat de origen site, que no sale en
// "Chats recientes". Un ciclo siguiente sin mensajes de fuera recibe el
// recordatorio corto; con mensajes de fuera, las instrucciones completas
// otra vez (y cuenta como reenvío en las métricas).
func TestHybridChatResendsInstructions(t *testing.T) {
	h := newHarness(t, 0)
	var r1 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{Provider: "assisted:chatgpt", Goal: "crea notas.md", OutsideMessages: 2}, &r1)
	d := h.waitState(r1.ID, api.RunAwaitingReply)
	if d.Run.ShortIntro || d.Run.Resent || d.Run.OutsideMessages != 2 || !strings.Contains(d.Run.PendingPrompt, "without the mark is context") {
		t.Fatalf("primer ciclo: %+v", d.Run)
	}
	h.reply(d, finalBlock, api.RunCompleted)

	var chat api.ChatDetail
	h.must(api.MethodChatsGet, api.ChatParams{ChatID: r1.ChatID}, &chat)
	if chat.Origin != "site" {
		t.Fatalf("origen = %q", chat.Origin)
	}
	var list api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &list)
	for _, c := range list.Chats {
		if c.ID == r1.ChatID {
			t.Fatal("un chat site sale en Chats recientes")
		}
	}
	list = api.ChatsResult{}
	h.must(api.MethodChatsList, api.ChatsParams{IncludeSite: true}, &list)
	if len(list.Chats) != 1 || list.Chats[0].ID != r1.ChatID {
		t.Fatalf("con include_site: %+v", list.Chats)
	}

	// Sin mensajes de fuera: recordatorio corto.
	var r2 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: r1.ChatID, Goal: "y otra cosa"}, &r2)
	d = h.waitState(r2.ID, api.RunAwaitingReply)
	if !d.Run.ShortIntro || strings.Contains(d.Run.PendingPrompt, "Tools (args") || !strings.Contains(d.Run.PendingPrompt, run.WebCycleIntro) {
		t.Fatalf("segundo ciclo:\n%s", d.Run.PendingPrompt)
	}
	h.reply(d, finalBlock, api.RunCompleted)

	// Con un mensaje escrito a mano desde el último ciclo: instrucciones
	// completas, sin traspaso.
	var r3 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: r1.ChatID, Goal: "ahora el índice", OutsideMessages: 1}, &r3)
	d = h.waitState(r3.ID, api.RunAwaitingReply)
	if d.Run.ShortIntro || !d.Run.Resent || d.Run.NewConversation || !strings.Contains(d.Run.PendingPrompt, "Tools (args") || strings.Contains(d.Run.PendingPrompt, run.WebCycleIntro) {
		t.Fatalf("tercer ciclo: %+v", d.Run)
	}
	h.reply(d, finalBlock, api.RunCompleted)

	var m api.Metrics
	h.must(api.MethodMetricsGet, api.MetricsParams{ChatID: r1.ChatID}, &m)
	if len(m.Tasks) != 3 || m.Tasks[0].Resends != 0 || m.Tasks[1].Resends != 0 || m.Tasks[2].Resends != 1 || m.Totals[0].Resends != 1 {
		t.Fatalf("métricas: %+v", m)
	}
	if err := h.call(api.MethodRunsStart, api.StartRunParams{ChatID: r1.ChatID, Goal: "x", OutsideMessages: -1}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("outside_messages negativo: %v", err)
	}
}

// Un chat creado antes del primer mensaje (para darle carpeta) cuyo primer
// pedido llega tras mensajes a mano pasa a origen site; uno sin mensajes de
// fuera sigue siendo panel.
func TestCreatedChatBecomesSite(t *testing.T) {
	h := newHarness(t, 0)
	_, site := h.chat("assisted:chatgpt")
	_, panel := h.chat("assisted:gemini")
	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: site.ID, Goal: "hola", OutsideMessages: 3}, &r)
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: panel.ID, Goal: "hola"}, &r)
	for id, want := range map[string]string{site.ID: "site", panel.ID: "panel"} {
		var c api.ChatDetail
		h.must(api.MethodChatsGet, api.ChatParams{ChatID: id}, &c)
		if c.Origin != want {
			t.Fatalf("chat %s: origen %q, quiero %q", id, c.Origin, want)
		}
	}
}

// runs.cancel {reason: user_took_over}: la persona escribió a mano durante la
// tarea; el motivo queda en la tarea (ADR-0044).
func TestCancelUserTookOverOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("assisted:chatgpt")
	r := h.startRun(c.ID, "crea notas.md")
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
