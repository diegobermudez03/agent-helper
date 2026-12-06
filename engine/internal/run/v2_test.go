package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// chatSim hace de chat web en una sesión asistida: lee el texto pendiente de
// la ejecución, decide la respuesta con reply y la entrega como lo haría la
// extensión (runs.reply).
type chatSim struct {
	h       *harness
	r       *Runner
	prompts []string
}

func newChatSim(h *harness) *chatSim {
	return &chatSim{h: h, r: New(Config{Store: h.st, Model: model.Assisted(), OpenEnv: h.openEnv})}
}

// drive avanza la ejecución hasta que termina o deja de esperar al chat.
func (c *chatSim) drive(id string, reply func(n int, prompt string) string) store.Run {
	c.h.t.Helper()
	ctx := context.Background()
	for {
		run, err := c.r.Resume(ctx, id)
		if err != nil {
			c.h.t.Fatalf("resume: %v", err)
		}
		if run.State != store.RunAwaitingReply {
			return run
		}
		c.prompts = append(c.prompts, run.PendingPrompt)
		text := reply(len(c.prompts), run.PendingPrompt)
		if err := c.r.Reply(ctx, id, run.StepCount, "```json\n"+text+"\n```"); err != nil {
			c.h.t.Fatalf("reply: %v", err)
		}
	}
}

func (c *chatSim) start(req StartRequest) store.Run {
	c.h.t.Helper()
	req.ProjectID, req.ChatID = c.h.project.ID, c.h.chat.ID
	if req.Goal == "" {
		req.Goal = "fix it"
	}
	run, err := c.r.Create(context.Background(), req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	return run
}

func finalWithMemory(text, memory string) string {
	return mustJSON(protocol.ModelTurn{Type: protocol.TurnFinal, Text: text, Memory: &memory})
}

// resultsIn extrae el JSON de resultados de un mensaje del motor.
func resultsIn(t *testing.T, prompt string) []protocol.ToolResult {
	t.Helper()
	// Los resultados van en una línea, tras su encabezado (la tarjeta del
	// protocolo, después, también trae "}]").
	_, after, ok := strings.Cut(prompt, "Results of your tool calls, as JSON:\n")
	line, _, _ := strings.Cut(after, "\n")
	if !ok || !strings.HasPrefix(line, "[{") {
		t.Fatalf("sin resultados en:\n%s", prompt)
	}
	var res []protocol.ToolResult
	if err := json.Unmarshal([]byte(line), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

// Criterio 1 de TASK-019: un ciclo con varias herramientas por mensaje
// termina con la respuesta y la memoria actualizada en un solo mensaje final.
func TestCycleManyToolsThenFinalWithMemory(t *testing.T) {
	h := newHarness(t)
	h.write("a.go", "package a\n// TODO: uno\n")
	h.write("b.go", "package b\n")
	c := newChatSim(h)
	run := c.start(StartRequest{})
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return turn(
				tc("read_files", obj{"paths": []string{"a.go", "b.go"}}),
				tc("search_files", obj{"query": "TODO", "context": 1}),
				tc("list_dir", obj{"depth": 2}),
				tc("count_read", obj{}),
			)
		case 2:
			return finalWithMemory("Revisé a.go y b.go.", "- objetivo: arreglar el TODO de a.go")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if len(c.prompts) != 2 || run.StepCount != 2 {
		t.Fatalf("mensajes al chat = %d, pasos = %d; se esperaban 2", len(c.prompts), run.StepCount)
	}
	first, second := c.prompts[0], c.prompts[1]
	if !strings.HasPrefix(first, protocol.Marker(run.ID, 1)+"\n") || !strings.Contains(first, "agent-helper protocol v3") ||
		!strings.Contains(first, "- read_output {action_id*: string") || !strings.Contains(first, "The user's message:\nfix it\n") {
		t.Fatalf("primer mensaje:\n%s", first)
	}
	if !strings.HasPrefix(second, protocol.Marker(run.ID, 2)+"\n") || strings.Contains(second, "agent-helper protocol v3") {
		t.Fatalf("segundo mensaje:\n%s", second)
	}
	res := resultsIn(t, second)
	if len(res) != 4 {
		t.Fatalf("resultados = %+v", res)
	}
	for _, want := range []string{"== a.go (lines 1-2 of 2", "a.go:2: // TODO: uno", "a.go  (", "read #1"} {
		found := false
		for _, r := range res {
			found = found || strings.Contains(r.Output, want)
		}
		if !found {
			t.Errorf("falta %q en los resultados", want)
		}
	}
	p, err := h.st.GetProject(context.Background(), h.project.ID)
	if err != nil || p.Memory != "- objetivo: arreglar el TODO de a.go" || p.MemoryRev != 1 {
		t.Fatalf("memoria del proyecto = %q rev %d (%v)", p.Memory, p.MemoryRev, err)
	}
	if run.MemorySavedRev != 1 || run.MemoryProposal != "" || run.FinalText != "Revisé a.go y b.go." {
		t.Fatalf("run = saved %d, proposal %q, final %q", run.MemorySavedRev, run.MemoryProposal, run.FinalText)
	}

	// El ciclo siguiente en el mismo chat no repite las instrucciones y parte
	// de la revisión 1: su memoria se guarda como revisión 2.
	run2 := c.start(StartRequest{Goal: "sigue", Intro: store.IntroShort})
	c.prompts = nil
	run2 = c.drive(run2.ID, func(n int, prompt string) string { return finalWithMemory("ok", "- v2") })
	h.want(run2, store.RunCompleted, "")
	if !strings.Contains(c.prompts[0], "New cycle in this conversation") || strings.Contains(c.prompts[0], "Tools (args") {
		t.Fatalf("recordatorio:\n%s", c.prompts[0])
	}
	if run2.MemoryBaseRev != 1 || run2.MemorySavedRev != 2 {
		t.Fatalf("run2 base %d saved %d", run2.MemoryBaseRev, run2.MemorySavedRev)
	}
}

// Si el usuario edita la memoria durante el ciclo, la de la IA no la pisa:
// queda como propuesta en la ejecución.
func TestCycleMemoryConflictKeepsUserEdit(t *testing.T) {
	h := newHarness(t)
	c := newChatSim(h)
	run := c.start(StartRequest{})
	run = c.drive(run.ID, func(n int, _ string) string {
		if n == 1 {
			if _, err := h.st.SetMemory(context.Background(), h.project.ID, "nota del usuario", 0); err != nil {
				t.Fatal(err)
			}
			return call("count_read", obj{})
		}
		return finalWithMemory("listo", "nota de la IA")
	})
	h.want(run, store.RunCompleted, "")
	p, _ := h.st.GetProject(context.Background(), h.project.ID)
	if p.Memory != "nota del usuario" || p.MemoryRev != 1 {
		t.Fatalf("memoria = %q rev %d", p.Memory, p.MemoryRev)
	}
	if run.MemoryProposal != "nota de la IA" || run.MemorySavedRev != 0 {
		t.Fatalf("propuesta %q saved %d", run.MemoryProposal, run.MemorySavedRev)
	}
}

var cutRE = regexp.MustCompile(`\[cut to fit the chat: [^\]]*read_output \{"action_id":"([a-z0-9_]+)","offset":(\d+)\}\]$`)

// Criterio 2 de TASK-019: un resultado más grande que el tope del mensaje se
// parte y la IA lo recibe completo en pasos, pidiendo el resto con
// read_output.
func TestLargeResultArrivesInParts(t *testing.T) {
	h := newHarness(t)
	var body strings.Builder
	for i := range 900 {
		fmt.Fprintf(&body, "línea %03d: \"texto\" con acentos — ñ\n", i)
	}
	h.write("big.txt", body.String()) // ~35 KB
	c := newChatSim(h)
	const limit = 10000 // el primer mensaje (instrucciones completas) ocupa ~8,5 KB
	run := c.start(StartRequest{MaxMessageBytes: limit})

	var readID string
	var got strings.Builder
	run = c.drive(run.ID, func(n int, prompt string) string {
		if len(prompt) > limit {
			t.Fatalf("mensaje %d de %d bytes, tope %d", n, len(prompt), limit)
		}
		if n == 1 {
			return call("read_file", obj{"path": "big.txt"})
		}
		res := resultsIn(t, prompt)
		if len(res) != 1 || res[0].Status != protocol.ResultOK {
			t.Fatalf("resultado %d: %+v", n, res)
		}
		out := res[0].Output
		if n == 2 {
			readID = res[0].ActionID
		}
		if m := cutRE.FindStringSubmatch(out); m != nil {
			// Recorte para caber en el chat: lo mostrado y dónde seguir.
			if n > 2 {
				t.Fatalf("read_output debería caber sin recorte (mensaje %d, %d bytes):\n%s", n, len(prompt), prompt[len(prompt)-400:])
			}
			got.WriteString(out[:strings.LastIndex(out, "\n[cut to fit the chat")])
			return call("read_output", obj{"action_id": m[1], "offset": mustAtoi(t, m[2])})
		}
		if i := strings.LastIndex(out, "\n[bytes "); i >= 0 {
			got.WriteString(out[:i])
			m := regexp.MustCompile(`"offset":(\d+)\}\]$`).FindStringSubmatch(out)
			return call("read_output", obj{"action_id": readID, "offset": mustAtoi(t, m[1])})
		}
		got.WriteString(out)
		return final("leído")
	})
	h.want(run, store.RunCompleted, "")
	acts := h.actions(run.ID)
	full := decodeResult(acts[0]).Output
	if acts[0].Tool != "read_file" || !strings.Contains(full, "of 900") {
		t.Fatalf("primera acción: %s", acts[0].Tool)
	}
	if got.String() != full {
		t.Fatalf("lo recibido por partes (%d bytes) no es el resultado completo (%d bytes)", got.Len(), len(full))
	}
	if len(c.prompts) < 4 {
		t.Fatalf("se esperaban varias partes, hubo %d mensajes", len(c.prompts))
	}
	t.Logf("resultado de %d bytes entregado en %d mensajes de hasta %d bytes", len(full), len(c.prompts)-1, limit)
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Si el sitio rechaza un mensaje por largo, el tope baja y el mensaje se
// vuelve a armar recortado; el primer mensaje del ciclo no se puede partir.
func TestMessageTooLongShrinksPendingPrompt(t *testing.T) {
	h := newHarness(t)
	h.write("big.txt", strings.Repeat(strings.Repeat("0123456789abcdef", 8)+"\n", 400)) // ~52 KB
	c := newChatSim(h)
	ctx := context.Background()
	run := c.start(StartRequest{})
	run, _ = c.r.Resume(ctx, run.ID)
	if _, err := c.r.MessageTooLong(ctx, run.ID, 0); !errors.Is(err, ErrWrongState) {
		t.Fatalf("primer mensaje: %v", err)
	}
	if err := c.r.Reply(ctx, run.ID, 0, call("read_file", obj{"path": "big.txt"})); err != nil {
		t.Fatal(err)
	}
	run, _ = c.r.Resume(ctx, run.ID)
	before := len(run.PendingPrompt)
	if run.State != store.RunAwaitingReply || before < 40000 {
		t.Fatalf("sin tope el mensaje lleva todo: %s, %d bytes", run.State, before)
	}
	if _, err := c.r.MessageTooLong(ctx, run.ID, run.StepCount+1); !errors.Is(err, ErrWrongState) {
		t.Fatalf("paso equivocado: %v", err)
	}
	limit, err := c.r.MessageTooLong(ctx, run.ID, run.StepCount)
	if err != nil || limit != before/2 {
		t.Fatalf("tope nuevo %d (%v), se esperaba %d", limit, err, before/2)
	}
	run, _ = c.r.Resume(ctx, run.ID)
	if run.State != store.RunAwaitingReply || len(run.PendingPrompt) > limit || !strings.Contains(run.PendingPrompt, "[cut to fit the chat") ||
		run.MaxMessageBytes != limit {
		t.Fatalf("mensaje rehecho: %s, %d bytes (tope %d)", run.State, len(run.PendingPrompt), limit)
	}
	for range 10 {
		if _, err = c.r.MessageTooLong(ctx, run.ID, run.StepCount); err != nil {
			break
		}
		run, _ = c.r.Resume(ctx, run.ID)
		if len(run.PendingPrompt) > run.MaxMessageBytes {
			t.Fatalf("%d bytes con tope %d", len(run.PendingPrompt), run.MaxMessageBytes)
		}
	}
	if !errors.Is(err, ErrWrongState) || run.MaxMessageBytes != MinMessageBytes {
		t.Fatalf("en el mínimo: %v, tope %d", err, run.MaxMessageBytes)
	}
}

func TestWebPromptMentionsMCPOnlyWhenOffered(t *testing.T) {
	defs := []tools.Definition{{Name: "list_dir", Description: "x", Params: &tools.Schema{Type: "object"}}}
	if strings.Contains(WebSystemPrompt(defs), "MCP") {
		t.Fatal("sin herramientas MCP no debería mencionarlas")
	}
	defs = append(defs, tools.Definition{Name: "mcp_list", Description: "x", Params: &tools.Schema{Type: "object"}})
	if !strings.Contains(WebSystemPrompt(defs), "MCP servers") {
		t.Fatal("con herramientas MCP debería mencionarlas")
	}
}

func TestWebPromptIncludesHostEnvBeforeTools(t *testing.T) {
	defs := []tools.Definition{{Name: "list_dir", Description: "x", Params: &tools.Schema{Type: "object"}}}
	if strings.Contains(WebSystemPromptEnv(defs, ""), "The user's computer") {
		t.Fatal("sin descripción no debería haber sección")
	}
	p := WebSystemPromptEnv(defs, "The user's computer: macOS 15.1.\n")
	i, j := strings.Index(p, "The user's computer: macOS 15.1."), strings.Index(p, "Tools (args")
	if i < 0 || j < 0 || i > j {
		t.Fatalf("la descripción debe ir antes de las herramientas:\n%s", p)
	}
}
