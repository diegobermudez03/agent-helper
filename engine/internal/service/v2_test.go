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
	var det api.ProjectDetail
	h.must(api.MethodProjectsSetMemory, api.SetMemoryParams{ProjectID: p.ID, Memory: "Usa pnpm.", BaseRev: 0}, &det)

	r := h.startRun(c.ID, "revisa main.go")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	first := d.Run.PendingPrompt
	if !strings.HasPrefix(first, protocol.Marker(r.ID, 1)) || !strings.Contains(first, "Tools (args") ||
		!strings.Contains(first, "Project memory:\nUsa pnpm.\n") || d.Run.ShortIntro || d.Run.MaxMessageBytes != 24000 {
		t.Fatalf("primer ciclo (short %v, max %d):\n%s", d.Run.ShortIntro, d.Run.MaxMessageBytes, first)
	}
	d = h.reply(d, "```json\n"+`{"type":"tool_calls","calls":[{"tool":"read_files","args":{"paths":["main.go"]}},{"tool":"list_dir","args":{"depth":2}}]}`+"\n```", api.RunAwaitingReply)
	if len(d.Actions) != 2 || d.Actions[0].Status != "ok" || d.Actions[1].Status != "ok" {
		t.Fatalf("acciones: %+v", d.Actions)
	}
	d = h.reply(d, "```json\n"+`{"type":"final","text":"main.go está bien.","memory":"Usa pnpm.\nmain.go revisado."}`+"\n```", api.RunCompleted)
	if d.Run.MemorySavedRev != 2 || d.Run.MemoryProposal != "" {
		t.Fatalf("run: %+v", d.Run)
	}
	h.must(api.MethodProjectsGet, api.ProjectParams{ProjectID: p.ID}, &det)
	if det.Memory != "Usa pnpm.\nmain.go revisado." || det.Project.MemoryRev != 2 {
		t.Fatalf("memoria: %q rev %d", det.Memory, det.Project.MemoryRev)
	}

	// Segundo ciclo: el chat ya tiene las instrucciones y la memoria que él
	// mismo guardó.
	r2 := h.startRun(c.ID, "ahora el README")
	d2 := h.waitState(r2.ID, api.RunAwaitingReply)
	if !d2.Run.ShortIntro || strings.Contains(d2.Run.PendingPrompt, "Tools (args") || strings.Contains(d2.Run.PendingPrompt, "Project memory") ||
		!strings.Contains(d2.Run.PendingPrompt, "New cycle in this conversation") {
		t.Fatalf("segundo ciclo:\n%s", d2.Run.PendingPrompt)
	}
	h.reply(d2, `{"type":"final","text":"ok"}`, api.RunCompleted)

	// El usuario edita la memoria: el ciclo siguiente la lleva.
	h.must(api.MethodProjectsSetMemory, api.SetMemoryParams{ProjectID: p.ID, Memory: "Usa yarn.", BaseRev: 2}, &det)
	r3 := h.startRun(c.ID, "otra cosa")
	d3 := h.waitState(r3.ID, api.RunAwaitingReply)
	if !d3.Run.ShortIntro || !strings.Contains(d3.Run.PendingPrompt, "Project memory:\nUsa yarn.\n") {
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
	r := h.startRun(c.ID, "lee big.txt")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	if d.Run.MaxMessageBytes != 16000 {
		t.Fatalf("tope de gemini: %d", d.Run.MaxMessageBytes)
	}
	if err := h.call(api.MethodRunsMessageTooLong, api.MessageTooLongParams{RunID: r.ID, Step: 0}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("primer mensaje: %v", err)
	}
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"big.txt"}}]}`, api.RunAwaitingReply)
	if n := len(d.Run.PendingPrompt); n > 16000 || !strings.Contains(d.Run.PendingPrompt, "[cut to fit the chat") {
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
