package run

import (
	"context"
	"encoding/json"
	"fmt"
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
	req.Provider = "assisted:chatgpt"
	req.Workdir = c.h.root
	if req.Goal == "" {
		req.Goal = "fix it"
	}
	run, err := c.r.Create(context.Background(), req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	return run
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
// termina con la respuesta final en un solo mensaje.
func TestCycleManyToolsThenFinal(t *testing.T) {
	h := newHarness(t)
	h.write("a.go", "package a\n// TODO: uno\n")
	h.write("b.go", "package b\n")
	c := newChatSim(h)
	run := c.start(StartRequest{})
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return turn(
				tc("read_files", obj{"files": []obj{{"path": "a.go"}, {"path": "b.go"}}}),
				tc("search_files", obj{"query": "TODO", "context": 1}),
				tc("list_dir", obj{"depth": 2}),
				tc("count_read", obj{}),
			)
		case 2:
			return final("Revisé a.go y b.go.")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if len(c.prompts) != 2 || run.StepCount != 2 {
		t.Fatalf("mensajes al chat = %d, pasos = %d; se esperaban 2", len(c.prompts), run.StepCount)
	}
	first, second := c.prompts[0], c.prompts[1]
	if !strings.Contains(first, protocol.Marker(run.ID, 1)+"\n") || !strings.Contains(first, "agent-helper protocol v4") ||
		!strings.Contains(first, "- read_more {") || strings.Contains(first, "- read_output ") || strings.Contains(first, "- read_file ") || !strings.Contains(first, "The user's message:\nfix it\n") {
		t.Fatalf("primer mensaje:\n%s", first)
	}
	if !strings.Contains(second, protocol.Marker(run.ID, 2)+"\n") || strings.Contains(second, "agent-helper protocol v4") {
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
	if run.FinalText != "Revisé a.go y b.go." {
		t.Fatalf("respuesta final = %q", run.FinalText)
	}
}

// Un resultado que no cabe en el mensaje se recorta: el campo more da el id
// y el offset (TASK-051) y la IA lo lee por partes con read_more. La última
// parte devuelve el more del resultado original (aquí, seguir el archivo).
func TestLargeResultArrivesInParts(t *testing.T) {
	h := newHarness(t)
	var body strings.Builder
	for i := range 900 {
		fmt.Fprintf(&body, "línea %03d: \"texto\" con acentos — ñ\n", i)
	}
	h.write("big.txt", body.String()) // ~35 KB
	c := newChatSim(h)
	const limit = 10500 // el primer mensaje (instrucciones completas) ocupa ~9,6 KB
	run := c.start(StartRequest{MaxMessageBytes: limit})

	var got strings.Builder
	var fileMore *tools.More
	run = c.drive(run.ID, func(n int, prompt string) string {
		if len(prompt) > limit {
			t.Fatalf("mensaje %d de %d bytes, tope %d", n, len(prompt), limit)
		}
		if n == 1 {
			return call("read_files", obj{"files": []obj{{"path": "big.txt"}}})
		}
		res := resultsIn(t, prompt)
		if len(res) != 1 || res[0].Status != protocol.ResultOK {
			t.Fatalf("resultado %d: %+v", n, res)
		}
		out := res[0].Output
		if strings.Contains(out, "read_") || strings.Contains(out, "[cut") {
			t.Fatalf("el aviso de recorte va dentro del texto (mensaje %d):\n%s", n, out[max(0, len(out)-300):])
		}
		got.WriteString(out)
		if m := res[0].More; m != nil && m.ID != "" {
			if !res[0].Truncated {
				t.Fatalf("more sin truncated: %+v", res[0])
			}
			return call("read_more", obj{"id": m.ID, "offset": m.Offset})
		}
		fileMore = res[0].More
		return final("leído")
	})
	h.want(run, store.RunCompleted, "")
	acts := h.actions(run.ID)
	full := decodeResult(acts[0]).Output
	if acts[0].Tool != "read_files" || !strings.Contains(full, "of 900") {
		t.Fatalf("primera acción: %s", acts[0].Tool)
	}
	if got.String() != full {
		t.Fatalf("lo recibido por partes (%d bytes) no es el resultado completo (%d bytes)", got.Len(), len(full))
	}
	if len(c.prompts) < 4 {
		t.Fatalf("se esperaban varias partes, hubo %d mensajes", len(c.prompts))
	}
	if fileMore == nil || fileMore.Path != "big.txt" || fileMore.StartLine < 2 {
		t.Fatalf("la última parte no trae el more del archivo: %+v", fileMore)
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

func TestWebPromptMentionsMCPOnlyWhenOffered(t *testing.T) {
	defs := []tools.Definition{{Name: "list_dir", Description: "x", Params: &tools.Schema{Type: "object"}}}
	if strings.Contains(WebSystemPrompt(defs), "MCP") {
		t.Fatal("sin herramientas MCP no debería mencionarlas")
	}
	defs = append(defs, tools.Definition{Name: "mcp_list", Description: "x", Params: &tools.Schema{Type: "object"}})
	if !strings.Contains(WebSystemPrompt(defs), "MCP connectors") {
		t.Fatal("con herramientas MCP debería mencionarlas")
	}
}

// El equipo, la carpeta y su mapa van entre las instrucciones y las
// herramientas (TASK-091).
func TestWebPromptIncludesEnvBeforeTools(t *testing.T) {
	defs := []tools.Definition{{Name: "list_dir", Description: "x", Params: &tools.Schema{Type: "object"}}}
	if p := WebSystemPrompt(defs); strings.Contains(p, "The user's computer") || strings.Contains(p, "The working folder") {
		t.Fatal("sin entorno no debería haber sección")
	}
	p := WebSystemPromptEnv(defs, WebEnv{
		Host:    "The user's computer: Windows 11.\n",
		Workdir: `C:\proj`,
		Map:     "Map of the project folder:\nKind: code.",
	})
	last := -1
	for _, want := range []string{"The user's computer: Windows 11.", `The working folder: C:\proj`, "Map of the project folder:", "Tools (args"} {
		i := strings.Index(p, want)
		if i < 0 || i < last {
			t.Fatalf("falta o va fuera de orden %q:\n%s", want, p)
		}
		last = i
	}
}
