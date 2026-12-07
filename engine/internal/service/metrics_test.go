package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

// TASK-048: metrics.get cuenta, por tarea y por sitio y plan, los mensajes
// al chat, sus bytes, los rechazos por largo, los errores de formato por
// código, las aprobaciones y los traspasos, y no lleva textos de las tareas.
func TestMetricsTwoSites(t *testing.T) {
	h := newHarness(t, 0)
	p, chatgpt := h.chat("assisted:chatgpt")
	_, gemini := h.chat("assisted:gemini")
	var sent int64

	// A, ChatGPT gratis: prosa (no_json), list_dir, rechazo por largo,
	// parche rechazado y final.
	a := h.startRun(chatgpt.ID, "tarea secreta A en /Users/ana/privado")
	d := h.waitState(a.ID, api.RunAwaitingReply)
	sent += int64(len(d.Run.PendingPrompt))
	d = h.reply(d, "Claro, primero miro.", api.RunAwaitingReply)
	sent += int64(len(d.Run.PendingPrompt))
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"list_dir","args":{"path":"."}}]}`, api.RunAwaitingReply)
	sent += int64(len(d.Run.PendingPrompt)) // el rechazado también se envió
	h.must(api.MethodRunsMessageTooLong, api.MessageTooLongParams{RunID: a.ID, Step: d.Run.StepCount}, nil)
	d = h.waitState(a.ID, api.RunAwaitingReply)
	sent += int64(len(d.Run.PendingPrompt))
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"x.txt","base_version":"new","content":"x\n"}}]}`, api.RunAwaitingApproval)
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: a.ID, ActionID: awaitingAction(t, d).ID, Approve: false}, nil)
	d = h.waitState(a.ID, api.RunAwaitingReply)
	sent += int64(len(d.Run.PendingPrompt))
	h.reply(d, `{"type":"final","text":"respuesta privada"}`, api.RunCompleted)

	// B, Gemini de pago: final directo.
	var b api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: gemini.ID, Goal: "tarea B", PaidPlan: true}, &b)
	d = h.waitState(b.ID, api.RunAwaitingReply)
	sent += int64(len(d.Run.PendingPrompt))
	h.reply(d, `{"type":"final","text":"listo","memory":"m"}`, api.RunCompleted)

	// C, empieza en ChatGPT gratis y sigue en Gemini de pago (TASK-040).
	c := h.startRun(chatgpt.ID, "tarea C")
	d = h.waitState(c.ID, api.RunAwaitingReply)
	sent += int64(len(d.Run.PendingPrompt))
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"list_dir","args":{}}]}`, api.RunAwaitingReply)
	h.must(api.MethodRunsNewConversation, api.NewConversationParams{RunID: c.ID, Step: d.Run.StepCount, Reason: "switch", Provider: "assisted:gemini", PaidPlan: true}, nil)
	d = h.waitState(c.ID, api.RunAwaitingReply)
	sent += int64(len(d.Run.PendingPrompt))
	h.reply(d, `{"type":"final","text":"hecho"}`, api.RunCompleted)

	// Sin chat: las tareas de todos.
	var m api.Metrics
	h.must(api.MethodMetricsGet, api.MetricsParams{}, &m)
	if len(m.Tasks) != 3 {
		t.Fatalf("tasks = %+v", m.Tasks)
	}
	ta, tb, tc := m.Tasks[0], m.Tasks[1], m.Tasks[2]
	if ta.Run != a.ID || ta.Site != "chatgpt" || ta.Paid || ta.Result != api.RunCompleted || ta.Messages != 4 || ta.TooLong != 1 ||
		ta.FormatErrors["no_json"] != 1 || ta.Actions != 2 || ta.ApprovalsAsked != 1 || ta.ApprovalsRejected != 1 || ta.ReplyBytes == 0 {
		t.Fatalf("A = %+v", ta)
	}
	if tb.Site != "gemini" || !tb.Paid || tb.Messages != 1 || len(tb.FormatErrors) != 0 || tb.Actions != 0 {
		t.Fatalf("B = %+v", tb)
	}
	if tc.Site != "chatgpt" || tc.Paid || strings.Join(tc.Sites, ",") != "chatgpt,gemini" || tc.Messages != 2 || tc.Handoffs["switch"] != 1 {
		t.Fatalf("C = %+v", tc)
	}
	if got := ta.SentBytes + tb.SentBytes + tc.SentBytes; got != sent {
		t.Fatalf("sent bytes = %d, want %d", got, sent)
	}
	if len(m.Totals) != 2 {
		t.Fatalf("totals = %+v", m.Totals)
	}
	free, paid := m.Totals[0], m.Totals[1]
	if free.Site != "chatgpt" || free.Paid || free.Tasks != 2 || free.Completed != 2 || free.Messages != 6 || free.TooLong != 1 ||
		free.FormatErrors["no_json"] != 1 || free.Handoffs["switch"] != 1 || free.ApprovalsRejected != 1 || free.SentBytes != ta.SentBytes+tc.SentBytes {
		t.Fatalf("chatgpt gratis = %+v", free)
	}
	if paid.Site != "gemini" || !paid.Paid || paid.Tasks != 1 || paid.Messages != 1 {
		t.Fatalf("gemini pago = %+v", paid)
	}
	for _, want := range []string{"| chatgpt | gratis | 2 | 2 | 6 | 3.0 | 1 |", "| gemini | pago | 1 | 1 | 1 |", "1 (no_json 1)", "chatgpt → gemini", "1/1"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, m.Text)
		}
	}
	for _, leak := range []string{"secreta", "/Users", "privad", "listo", "hecho", h.project, "main.go", "x.txt"} {
		if strings.Contains(m.Text, leak) {
			t.Errorf("text leaks %q:\n%s", leak, m.Text)
		}
	}

	// Con un chat: solo sus tareas; con uno desconocido: no encontrado.
	var one api.Metrics
	h.must(api.MethodMetricsGet, api.MetricsParams{ChatID: p.ID}, &one)
	if len(one.Tasks) != 2 || one.Tasks[0].Run != a.ID || one.Tasks[1].Run != c.ID {
		t.Fatalf("chat = %+v", one.Tasks)
	}
	if err := h.call(api.MethodMetricsGet, api.MetricsParams{ChatID: "chat_x"}, nil); code(err) != api.CodeNotFound {
		t.Fatalf("unknown chat: %v", err)
	}
}

// Las métricas de una tarea viajan en el archivo del chat (ADR-0038):
// mensajes, códigos de error, aprobaciones y plan.
func TestMetricsSurviveExportImport(t *testing.T) {
	h := newHarness(t, 0)
	p, c := h.chat("assisted:gemini")
	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "tarea", PaidPlan: true}, &r)
	d := h.waitState(r.ID, api.RunAwaitingReply)
	d = h.reply(d, "prosa", api.RunAwaitingReply)
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"x.txt","base_version":"new","content":"x\n"}}]}`, api.RunAwaitingApproval)
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: awaitingAction(t, d).ID, Approve: false}, nil)
	d = h.waitState(r.ID, api.RunAwaitingReply)
	h.reply(d, `{"type":"final","text":"no"}`, api.RunCompleted)

	_, data := h.exportBytes(p.ID)
	up, err := h.upload(data, 1)
	if err != nil {
		t.Fatal(err)
	}
	var im api.ImportResult
	h.must(api.MethodChatsImport, api.ImportParams{TransferID: up.TransferID, Name: "copia"}, &im)
	var orig, copied api.Metrics
	h.must(api.MethodMetricsGet, api.MetricsParams{ChatID: p.ID}, &orig)
	h.must(api.MethodMetricsGet, api.MetricsParams{ChatID: im.Chats[0].ID}, &copied)
	if len(orig.Tasks) != 1 || len(copied.Tasks) != 1 {
		t.Fatalf("tasks: %d, %d", len(orig.Tasks), len(copied.Tasks))
	}
	a, b := orig.Tasks[0], copied.Tasks[0]
	if a.Messages != 3 || !a.Paid || a.FormatErrors["no_json"] != 1 || a.ApprovalsRejected != 1 {
		t.Fatalf("original = %+v", a)
	}
	b.Run, b.StartedAt = a.Run, a.StartedAt
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatalf("copy differs:\n%+v\n%+v", a, b)
	}
}
