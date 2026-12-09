package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
)

// Protocolo v2 por el socket: el primer ciclo de un chat lleva las
// instrucciones y la memoria; el siguiente solo un recordatorio, y la memoria
// solo si cambió. La memoria del bloque final se guarda en el proyecto.
func TestCyclesInOneChatOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	p, c := h.chat("assisted:chatgpt")
	var det api.ChatDetail
	h.must(api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: p.ID, Memory: "Usa pnpm.", BaseRev: 0}, &det)

	r := h.startRun(c.ID, "revisa main.go")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	first := d.Run.PendingPrompt
	if !strings.HasPrefix(first, protocol.Marker(r.ID, 1)) || !strings.Contains(first, "Tools (args") ||
		!strings.Contains(first, "Chat memory:\nUsa pnpm.\n") || d.Run.ShortIntro || d.Run.MaxMessageBytes != 24000 {
		t.Fatalf("primer ciclo (short %v, max %d):\n%s", d.Run.ShortIntro, d.Run.MaxMessageBytes, first)
	}
	if !strings.Contains(first, "The user's computer: ") || strings.Contains(first, h.home) {
		t.Fatalf("el primer mensaje debe describir el equipo, sin rutas personales:\n%s", first)
	}
	d = h.reply(d, "```json\n"+`{"type":"tool_calls","calls":[{"tool":"read_files","args":{"files":[{"path":"main.go"}]}},{"tool":"list_dir","args":{"depth":2}}]}`+"\n```", api.RunAwaitingReply)
	if len(d.Actions) != 2 || d.Actions[0].Status != "ok" || d.Actions[1].Status != "ok" {
		t.Fatalf("acciones: %+v", d.Actions)
	}
	d = h.reply(d, "```json\n"+`{"type":"final","text":"main.go está bien.","memory":"Usa pnpm.\nmain.go revisado."}`+"\n```", api.RunCompleted)
	if d.Run.MemorySavedRev != 2 || d.Run.MemoryProposal != "" {
		t.Fatalf("run: %+v", d.Run)
	}
	h.must(api.MethodChatsGet, api.ChatParams{ChatID: p.ID}, &det)
	if det.Memory != "Usa pnpm.\nmain.go revisado." || det.MemoryRev != 2 {
		t.Fatalf("memoria: %q rev %d", det.Memory, det.MemoryRev)
	}

	// Segundo ciclo: el chat ya tiene las instrucciones y la memoria que él
	// mismo guardó.
	r2 := h.startRun(c.ID, "ahora el README")
	d2 := h.waitState(r2.ID, api.RunAwaitingReply)
	if !d2.Run.ShortIntro || strings.Contains(d2.Run.PendingPrompt, "Tools (args") || strings.Contains(d2.Run.PendingPrompt, "Chat memory") ||
		!strings.Contains(d2.Run.PendingPrompt, "New cycle in this conversation") {
		t.Fatalf("segundo ciclo:\n%s", d2.Run.PendingPrompt)
	}
	h.reply(d2, `{"type":"final","text":"ok"}`, api.RunCompleted)

	// El usuario edita la memoria: el ciclo siguiente la lleva.
	h.must(api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: p.ID, Memory: "Usa yarn.", BaseRev: 2}, &det)
	r3 := h.startRun(c.ID, "otra cosa")
	d3 := h.waitState(r3.ID, api.RunAwaitingReply)
	if !d3.Run.ShortIntro || !strings.Contains(d3.Run.PendingPrompt, "Chat memory:\nUsa yarn.\n") {
		t.Fatalf("tercer ciclo:\n%s", d3.Run.PendingPrompt)
	}
	h.must(api.MethodRunsCancel, api.RunParams{RunID: r3.ID}, nil)

	// Una conversación nueva del proveedor vuelve a recibir todo.
	var r4 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "de nuevo", FreshConversation: true, MaxSteps: 300}, &r4)
	d4 := h.waitState(r4.ID, api.RunAwaitingReply)
	if d4.Run.ShortIntro || !strings.Contains(d4.Run.PendingPrompt, "Tools (args") || !strings.Contains(d4.Run.PendingPrompt, "Usa yarn.") {
		t.Fatalf("conversación nueva:\n%s", d4.Run.PendingPrompt)
	}
	h.must(api.MethodRunsCancel, api.RunParams{RunID: r4.ID}, nil)
	if err := h.call(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "x", MaxSteps: 501}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("max_steps fuera de rango: %v", err)
	}
}

// runs.message_too_long baja el tope y el motor vuelve a armar el texto.
func TestMessageTooLongOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("assisted:gemini")
	big := strings.Repeat(strings.Repeat("abcdefgh", 12)+"\n", 300) // ~29 KB
	if err := os.WriteFile(filepath.Join(h.project, "big.txt"), []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	// Con plan de pago: sin presupuesto de lectura, el resultado no cabe en
	// un mensaje y se recorta para el chat.
	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "lee big.txt", PaidPlan: true}, &r)
	d := h.waitState(r.ID, api.RunAwaitingReply)
	if d.Run.MaxMessageBytes != 16000 {
		t.Fatalf("tope de gemini: %d", d.Run.MaxMessageBytes)
	}
	if err := h.call(api.MethodRunsMessageTooLong, api.MessageTooLongParams{RunID: r.ID, Step: 0}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("primer mensaje: %v", err)
	}
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"big.txt"}}]}`, api.RunAwaitingReply)
	if n := len(d.Run.PendingPrompt); n > 16000 || !strings.Contains(d.Run.PendingPrompt, `"more":{"id":"act_`) {
		t.Fatalf("mensaje de %d bytes", n)
	}
	var out api.Run
	h.must(api.MethodRunsMessageTooLong, api.MessageTooLongParams{RunID: r.ID, Step: d.Run.StepCount}, &out)
	d2 := h.waitState(r.ID, api.RunAwaitingReply)
	if d2.Run.MaxMessageBytes >= 16000 || len(d2.Run.PendingPrompt) > d2.Run.MaxMessageBytes || d2.Run.StepCount != d.Run.StepCount {
		t.Fatalf("después: tope %d, %d bytes, paso %d", d2.Run.MaxMessageBytes, len(d2.Run.PendingPrompt), d2.Run.StepCount)
	}
}

// Un mensaje que no cabe en el chat se rechaza al empezar.
func TestFirstMessageTooLargeForSite(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("assisted:gemini")
	err := h.call(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: strings.Repeat("x", 15000)}, nil)
	if code(err) != api.CodeInvalid || !strings.Contains(err.Error(), "accepts about 16000") {
		t.Fatalf("err = %v", err)
	}
}

// TASK-022 por el socket: cuando la conversación del proveedor pasa de su
// tope, el ciclo siguiente empieza en una nueva (new_conversation) con las
// instrucciones, la memoria y las tareas anteriores; al responder, el chat
// queda en la conversación 2 y los ciclos siguientes vuelven a ser cortos.
// runs.new_conversation rehace el texto pendiente como traspaso.
func TestConversationHandoffOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	// Un poco más que el primer mensaje (instrucciones, equipo y memoria):
	// si las instrucciones crecen, sube este tope con ellas.
	h.svc.cfg.Providers.ConversationOverride = convBudget
	p, c := h.chat("assisted:chatgpt")
	if err := os.WriteFile(filepath.Join(h.project, "big.txt"), []byte(strings.Repeat("0123456789abcde\n", 320)), 0o600); err != nil {
		t.Fatal(err)
	}
	var det api.ChatDetail
	h.must(api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: p.ID, Memory: "Usa pnpm.", BaseRev: 0}, &det)

	r := h.startRun(c.ID, "revisa main.go")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	if d.Run.NewConversation {
		t.Fatal("el primer ciclo no es un traspaso")
	}
	d = h.reply(d, "```json\n"+`{"type":"tool_calls","calls":[{"tool":"read_files","args":{"files":[{"path":"big.txt"}]}}]}`+"\n```", api.RunAwaitingReply)
	if d.Run.NewConversation {
		t.Fatalf("traspaso antes de tiempo (primer mensaje de %d bytes)", len(d.Run.PendingPrompt))
	}
	h.reply(d, `{"type":"final","text":"main.go está bien."}`, api.RunCompleted)
	var chats api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &chats)
	if len(chats.Chats) != 1 || chats.Chats[0].Conversation != 1 || chats.Chats[0].ConversationBytes < convBudget {
		t.Fatalf("chats = %+v", chats.Chats)
	}

	r2 := h.startRun(c.ID, "ahora el README")
	d2 := h.waitState(r2.ID, api.RunAwaitingReply)
	if !d2.Run.NewConversation || d2.Run.HandoffReason != "budget" || d2.Run.ShortIntro ||
		!strings.HasPrefix(d2.Run.PendingPrompt, protocol.Marker(r2.ID, 1)) || !strings.Contains(d2.Run.PendingPrompt, "Tools (args") ||
		!strings.Contains(d2.Run.PendingPrompt, "Usa pnpm.") || !strings.Contains(d2.Run.PendingPrompt, "1. Task: revisa main.go") {
		t.Fatalf("traspaso al empezar (%+v):\n%s", d2.Run, d2.Run.PendingPrompt)
	}
	d2 = h.reply(d2, `{"type":"final","text":"ok"}`, api.RunCompleted)
	if len(d2.Handoffs) != 1 || d2.Handoffs[0].Step != 0 || d2.Handoffs[0].Conversation != 2 || d2.Handoffs[0].Reason != "budget" || d2.Run.NewConversation {
		t.Fatalf("traspasos = %+v, run = %+v", d2.Handoffs, d2.Run)
	}
	h.must(api.MethodChatsList, api.ChatsParams{}, &chats)
	if chats.Chats[0].Conversation != 2 || chats.Chats[0].ConversationBytes >= convBudget {
		t.Fatalf("chat tras el traspaso = %+v", chats.Chats[0])
	}

	// El ciclo siguiente sigue en la conversación 2 con un recordatorio; el
	// chat avisa que está llena y la extensión pide otra.
	r3 := h.startRun(c.ID, "y el Makefile")
	d3 := h.waitState(r3.ID, api.RunAwaitingReply)
	if d3.Run.NewConversation || !d3.Run.ShortIntro {
		t.Fatalf("tercer ciclo: %+v", d3.Run)
	}
	for _, bad := range []api.NewConversationParams{
		{RunID: r3.ID, Step: 0, Reason: "budget"},
		{RunID: r3.ID, Step: 0, Reason: ""},
	} {
		if err := h.call(api.MethodRunsNewConversation, bad, nil); code(err) != api.CodeInvalid {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	if err := h.call(api.MethodRunsNewConversation, api.NewConversationParams{RunID: r3.ID, Step: 1, Reason: "provider"}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("otro paso: %v", err)
	}
	h.must(api.MethodRunsNewConversation, api.NewConversationParams{RunID: r3.ID, Step: 0, Reason: "provider"}, nil)
	var d4 api.RunDetail
	for range 200 {
		d4 = h.waitState(r3.ID, api.RunAwaitingReply)
		if d4.Run.PendingPrompt != d3.Run.PendingPrompt {
			break
		}
	}
	if !d4.Run.NewConversation || d4.Run.HandoffReason != "provider" || !strings.Contains(d4.Run.PendingPrompt, "Tools (args") ||
		!strings.Contains(d4.Run.PendingPrompt, "Usa pnpm.") || !strings.Contains(d4.Run.PendingPrompt, "y el Makefile") {
		t.Fatalf("traspaso pedido (%+v):\n%s", d4.Run, d4.Run.PendingPrompt)
	}
	if err := h.call(api.MethodRunsNewConversation, api.NewConversationParams{RunID: r3.ID, Step: 0, Reason: "user"}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("dos veces: %v", err)
	}
	d4 = h.reply(d4, `{"type":"final","text":"ok"}`, api.RunCompleted)
	h.must(api.MethodChatsList, api.ChatsParams{}, &chats)
	if chats.Chats[0].Conversation != 3 {
		t.Fatalf("chat = %+v", chats.Chats[0])
	}
}

// TASK-034: con paid_plan, el ciclo usa el tamaño de conversación del plan
// de pago del sitio (ChatGPT y Gemini); sin él, el del plan gratuito. Un
// sitio sin plan de pago (DeepSeek) y los modelos que no son chats web lo
// ignoran.
func TestPaidPlanConversationBudget(t *testing.T) {
	h := newHarness(t, 0)
	for _, c := range []struct {
		provider   string
		paid       bool
		wantBudget int
	}{
		{"assisted:chatgpt", false, 64000},
		{"assisted:chatgpt", true, 128000},
		{"assisted:gemini", true, 320000},
		{"assisted:deepseek", true, 160000},
		{"script:patch", true, 0},
	} {
		_, chat := h.chat(c.provider)
		var r api.Run
		h.must(api.MethodRunsStart, api.StartRunParams{ChatID: chat.ID, Goal: "lista la carpeta", PaidPlan: c.paid}, &r)
		if r.ConversationBudget != c.wantBudget {
			t.Errorf("%s (pago %v): tope %d, se esperaba %d", c.provider, c.paid, r.ConversationBudget, c.wantBudget)
		}
		h.must(api.MethodRunsCancel, api.RunParams{RunID: r.ID}, nil)
	}
	// El tope del motor de desarrollo manda sobre el plan.
	h.svc.cfg.Providers.ConversationOverride = 9000
	_, chat := h.chat("assisted:gemini")
	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: chat.ID, Goal: "x", PaidPlan: true}, &r)
	if r.ConversationBudget != 9000 {
		t.Fatalf("override: %d", r.ConversationBudget)
	}
}

// TASK-040 por el socket: la tarea sigue en otro chat web. El texto pendiente
// pasa a ser un traspaso para el sitio nuevo, con sus topes; el chat cambia
// de proveedor cuando ese sitio responde. Un ciclo empezado desde el sitio de
// antes vuelve a él en una conversación nueva.
func TestSwitchProviderOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	p, c := h.chat("assisted:chatgpt")
	var det api.ChatDetail
	h.must(api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: p.ID, Memory: "Usa pnpm.", BaseRev: 0}, &det)
	if err := os.WriteFile(filepath.Join(h.project, "big.txt"), []byte(strings.Repeat("0123456789abcde\n", 1200)), 0o600); err != nil {
		t.Fatal(err)
	}
	r := h.startRun(c.ID, "revisa big.txt")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"big.txt"}}]}`, api.RunAwaitingReply)
	// ChatGPT rechazó un mensaje por largo: su tope bajó.
	h.must(api.MethodRunsMessageTooLong, api.MessageTooLongParams{RunID: r.ID, Step: 1}, nil)
	d = h.waitState(r.ID, api.RunAwaitingReply)
	if d.Run.MaxMessageBytes >= 24000 {
		t.Fatalf("tope tras el rechazo: %d", d.Run.MaxMessageBytes)
	}

	for _, bad := range []api.NewConversationParams{
		{RunID: r.ID, Step: 1, Reason: "switch"},
		{RunID: r.ID, Step: 1, Reason: "switch", Provider: "assisted:chatgpt"},
		{RunID: r.ID, Step: 1, Reason: "switch", Provider: "assisted:claude"},
		{RunID: r.ID, Step: 1, Reason: "switch", Provider: "script:patch"},
		{RunID: r.ID, Step: 1, Reason: "user", Provider: "assisted:gemini"},
	} {
		if err := h.call(api.MethodRunsNewConversation, bad, nil); code(err) != api.CodeInvalid {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	if err := h.call(api.MethodRunsNewConversation, api.NewConversationParams{RunID: r.ID, Step: 0, Reason: "switch", Provider: "assisted:gemini"}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("otro paso: %v", err)
	}

	// Con el presupuesto de lectura de ChatGPT gratis el resultado cabe en
	// los dos sitios: el texto puede no cambiar, el proveedor sí.
	waitNew := func(provider string) api.RunDetail {
		t.Helper()
		var x api.RunDetail
		for range 200 {
			x = h.waitState(r.ID, api.RunAwaitingReply)
			if x.Run.HandoffProvider == provider && x.Run.PendingPrompt != "" {
				return x
			}
		}
		t.Fatalf("el texto pendiente no cambió: %+v", x.Run)
		return x
	}
	h.must(api.MethodRunsNewConversation, api.NewConversationParams{RunID: r.ID, Step: 1, Reason: "switch", Provider: "assisted:deepseek"}, nil)
	d2 := waitNew("assisted:deepseek")
	if !d2.Run.NewConversation || d2.Run.HandoffReason != "switch" || d2.Run.HandoffProvider != "assisted:deepseek" || d2.Run.MaxMessageBytes != 24000 || d2.Run.ConversationBudget != 160000 {
		t.Fatalf("a DeepSeek: %+v", d2.Run)
	}
	// Ya es un traspaso, y aun así se puede elegir otro sitio (con plan de pago).
	h.must(api.MethodRunsNewConversation, api.NewConversationParams{RunID: r.ID, Step: 1, Reason: "switch", Provider: "assisted:gemini", PaidPlan: true}, nil)
	d3 := waitNew("assisted:gemini")
	pp := d3.Run.PendingPrompt
	if d3.Run.HandoffProvider != "assisted:gemini" || d3.Run.MaxMessageBytes != 16000 || d3.Run.ConversationBudget != 320000 || len(pp) > 16000 {
		t.Fatalf("a Gemini (%d bytes): %+v", len(pp), d3.Run)
	}
	if !strings.HasPrefix(pp, protocol.Marker(r.ID, 2)) || !strings.Contains(pp, "Tools (args") ||
		!strings.Contains(pp, "started in another AI chat (chatgpt), which could not go on") || !strings.Contains(pp, "revisa big.txt") ||
		!strings.Contains(pp, "Usa pnpm.") || !strings.Contains(pp, "The results of your last calls (step 1) follow.") || !strings.Contains(pp, "0123456789abcde") {
		t.Fatalf("traspaso a Gemini:\n%s", pp)
	}
	var chats api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &chats)
	if chats.Chats[0].Provider != "assisted:chatgpt" {
		t.Fatalf("el chat cambia de proveedor antes de que Gemini responda: %+v", chats.Chats[0])
	}
	d3 = h.reply(d3, `{"type":"final","text":"big.txt revisado.","memory":"Usa pnpm."}`, api.RunCompleted)
	if len(d3.Handoffs) != 1 || d3.Handoffs[0].Reason != "switch" || d3.Handoffs[0].Provider != "assisted:gemini" ||
		d3.Handoffs[0].FromProvider != "assisted:chatgpt" || d3.Handoffs[0].Step != 1 || d3.Handoffs[0].Conversation != 2 {
		t.Fatalf("traspasos = %+v", d3.Handoffs)
	}
	h.must(api.MethodChatsList, api.ChatsParams{}, &chats)
	if len(chats.Chats) != 1 || chats.Chats[0].Provider != "assisted:gemini" || chats.Chats[0].Conversation != 2 {
		t.Fatalf("chat tras el cambio = %+v", chats.Chats)
	}

	// El ciclo siguiente desde Gemini sigue en su conversación.
	var r2 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "y el README", Provider: "assisted:gemini"}, &r2)
	if r2.NewConversation || !r2.ShortIntro || r2.MaxMessageBytes != 16000 {
		t.Fatalf("ciclo en Gemini: %+v", r2)
	}
	h.must(api.MethodRunsCancel, api.RunParams{RunID: r2.ID}, nil)
	// Desde ChatGPT otra vez: conversación nueva de ChatGPT con todo.
	var r3 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "vuelvo a ChatGPT", Provider: "assisted:chatgpt"}, &r3)
	d4 := h.waitState(r3.ID, api.RunAwaitingReply)
	if !d4.Run.NewConversation || d4.Run.HandoffReason != "switch" || d4.Run.HandoffProvider != "assisted:chatgpt" || d4.Run.ShortIntro ||
		d4.Run.MaxMessageBytes != 24000 || !strings.Contains(d4.Run.PendingPrompt, "Tools (args") || !strings.Contains(d4.Run.PendingPrompt, "1. Task: revisa big.txt") {
		t.Fatalf("vuelta a ChatGPT (%+v):\n%s", d4.Run, d4.Run.PendingPrompt)
	}
	// Antes de que ChatGPT responda, el usuario vuelve a Gemini: el texto va
	// a una conversación nueva del sitio del chat, sin cambiar de proveedor.
	h.must(api.MethodRunsNewConversation, api.NewConversationParams{RunID: r3.ID, Step: 0, Reason: "switch", Provider: "assisted:gemini"}, nil)
	d5 := h.waitState(r3.ID, api.RunAwaitingReply)
	for range 200 {
		if d5.Run.HandoffProvider == "assisted:gemini" {
			break
		}
		d5 = h.waitState(r3.ID, api.RunAwaitingReply)
	}
	d5 = h.reply(d5, `{"type":"final","text":"ok"}`, api.RunCompleted)
	h.must(api.MethodChatsList, api.ChatsParams{}, &chats)
	if chats.Chats[0].Provider != "assisted:gemini" || chats.Chats[0].Conversation != 3 || len(d5.Handoffs) != 1 || d5.Handoffs[0].Provider != "" {
		t.Fatalf("chat = %+v, traspasos = %+v", chats.Chats[0], d5.Handoffs)
	}
	// Un modelo que no es un chat web no tiene a dónde pasar.
	_, sc := h.chat("script:patch")
	if err := h.call(api.MethodRunsStart, api.StartRunParams{ChatID: sc.ID, Goal: "x", Provider: "assisted:gemini"}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("simulado: %v", err)
	}
}

// Una tarea que el usuario empieza en una conversación nueva del sitio
// (fresh_conversation, p. ej. al volver a un chat desde "Chats recientes")
// no traspasa por tamaño aunque la anterior estuviera llena: la conversación
// ya es nueva y su tamaño empieza en ella (ADR-0043).
func TestFreshConversationResetsSize(t *testing.T) {
	h := newHarness(t, 0)
	h.svc.cfg.Providers.ConversationOverride = convBudget
	_, c := h.chat("assisted:chatgpt")
	if err := os.WriteFile(filepath.Join(h.project, "big.txt"), []byte(strings.Repeat("0123456789abcde\n", 320)), 0o600); err != nil {
		t.Fatal(err)
	}
	r := h.startRun(c.ID, "revisa big.txt")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	d = h.reply(d, "```json\n"+`{"type":"tool_calls","calls":[{"tool":"read_files","args":{"files":[{"path":"big.txt"}]}}]}`+"\n```", api.RunAwaitingReply)
	h.reply(d, `{"type":"final","text":"ok"}`, api.RunCompleted)

	var r2 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "ahora el README", FreshConversation: true, WithSummary: true}, &r2)
	d2 := h.waitState(r2.ID, api.RunAwaitingReply)
	if d2.Run.NewConversation || d2.Run.ShortIntro || !strings.Contains(d2.Run.PendingPrompt, "Tools (args") {
		t.Fatalf("conversación abierta por el usuario tratada como traspaso: %+v", d2.Run)
	}
	h.reply(d2, `{"type":"final","text":"ok"}`, api.RunCompleted)
	var chats api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &chats)
	if chats.Chats[0].Conversation != 2 || chats.Chats[0].ConversationBytes >= convBudget {
		t.Fatalf("chat = %+v", chats.Chats[0])
	}
}
