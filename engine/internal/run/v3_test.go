package run

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// driveRaw es drive con la respuesta tal cual la escribió el chat, sin
// envolverla en un bloque ```json (protocolo v3, TASK-049).
func (c *chatSim) driveRaw(id string, reply func(n int, prompt string) string) store.Run {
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
		if err := c.r.Reply(ctx, id, run.StepCount, reply(len(c.prompts), run.PendingPrompt)); err != nil {
			c.h.t.Fatalf("reply: %v", err)
		}
	}
}

// v3File es un archivo de 300 líneas con comillas, barras, \n literales,
// cercas de código y líneas vacías seguidas: lo que una cadena JSON escrita a
// mano rompería.
func v3File() string {
	var b strings.Builder
	for i := 1; i <= 300; i++ {
		switch i % 5 {
		case 0:
			fmt.Fprintf(&b, "print(\"línea %d\\n\") # \"comillas\" y \\n literal\n", i)
		case 1:
			b.WriteString("```python\n")
		case 2:
			b.WriteString("\tpath = 'C:\\\\Users\\\\x' + \"\\\\\" # {\"type\":\"final\"}\n")
		case 3:
			b.WriteString("\n")
		default:
			fmt.Fprintf(&b, "línea %d ~~~ con ñ\n", i)
		}
	}
	return b.String()
}

// Criterio de TASK-049: apply_patch crea un archivo de 300 líneas desde un
// bloque con nombre, idéntico byte a byte; dos objetos tool_calls en una
// respuesta se ejecutan en orden; la respuesta final llega en su bloque con
// cercas anidadas y tablas, y tras el recordatorio de memoria basta el bloque
// @memory (la respuesta final se conserva).
func TestV3Cycle(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.write("a.py", "x = 1\n")
	h.setMode(store.PermissionAcceptEdits)
	c := newChatSim(h)
	content := v3File()
	answer := "Listo: creé `big.py`.\n\n| Archivo | Líneas |\n|---|---|\n| big.py | 300 |\n\n```python\nprint(\"hola\")\n```\n\nCon \"comillas\" y \\n."

	run := c.start(StartRequest{MaxMessageBytes: 24000})
	run = c.driveRaw(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			for _, want := range []string{protocol.Marker(run.ID, 1), "agent-helper protocol v3", "~~~~\n@b1\n", "content_block", "~~~~\n@final\n", "@memory"} {
				if !strings.Contains(prompt, want) {
					t.Fatalf("las instrucciones no traen %q:\n%s", want, prompt)
				}
			}
			return "Leo y creo el archivo.\n```json\n" +
				turn(tc("read_files", obj{"files": []obj{{"path": "a.py"}}})) + "\n```\nY además:\n```json\n" +
				`{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"big.py","base_version":"new","content_block":"b1"}}]}` +
				"\n```\n~~~~\n@b1\n" + content + "~~~~\n"
		case 2:
			res := resultsIn(t, prompt)
			if len(res) != 2 || res[0].Tool != "read_files" || res[1].Tool != "apply_patch" || res[1].Status != protocol.ResultOK {
				t.Fatalf("resultados = %+v", res)
			}
			return "~~~~\n@final\n" + answer + "\n~~~~\n"
		case 3:
			if !strings.Contains(prompt, "Reply with only a @memory block") {
				t.Fatalf("recordatorio:\n%s", prompt)
			}
			return "Aquí va la memoria:\n~~~~\n@memory\nGoal: big.py\nState: creado\n~~~~"
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if got := h.read("big.py"); got != content {
		t.Fatalf("big.py no es idéntico (%d bytes, want %d)", len(got), len(content))
	}
	if run.FinalText != answer {
		t.Fatalf("respuesta final = %q", run.FinalText)
	}
	if p, _ := h.st.GetProject(ctx, h.project.ID); p.Memory != "## Goal\nbig.py\n\n## State\ncreado" {
		t.Fatalf("memoria = %q", p.Memory)
	}

	// Una edición con old_text y new_text en bloques sobre el archivo creado.
	c.prompts = nil
	run = c.start(StartRequest{MaxMessageBytes: 24000, Intro: store.IntroShort})
	run = c.driveRaw(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			if !strings.Contains(prompt, "New cycle in this conversation") || !strings.Contains(prompt, "@final") {
				t.Fatalf("recordatorio de ciclo:\n%s", prompt)
			}
			return "```json\n" + `{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"big.py","base_version":"` +
				workspace.Version([]byte(content)) + `","edits":[{"old_text_block":"old","new_text_block":"new"}]}}]}` +
				"\n```\n~~~~\n@old\nlínea 4 ~~~ con ñ\nprint(\"línea 5\\n\") # \"comillas\" y \\n literal\n~~~~\n~~~~\n@new\nlínea 4: \"cambiada\"\n~~~~\n"
		case 2:
			if res := resultsIn(t, prompt); len(res) != 1 || res[0].Status != protocol.ResultOK {
				t.Fatalf("resultados = %+v", res)
			}
			return "~~~~\n@final\nCambié la línea 4.\n~~~~\n~~~~\n@memory\nGoal: big.py\nState: editado\n~~~~"
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	want := strings.Replace(content, "línea 4 ~~~ con ñ\nprint(\"línea 5\\n\") # \"comillas\" y \\n literal\n", "línea 4: \"cambiada\"\n", 1)
	if got := h.read("big.py"); got != want {
		t.Fatalf("big.py tras la edición:\n%s", got[:200])
	}
}

// Un bloque con nombre sin cerrar no escribe nada: la IA recibe una
// corrección y el archivo no existe.
func TestV3UnclosedBlockWritesNothing(t *testing.T) {
	h := newHarness(t)
	h.setMode(store.PermissionAcceptEdits)
	c := newChatSim(h)
	run := c.start(StartRequest{MaxMessageBytes: 24000})
	run = c.driveRaw(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return "```json\n" + `{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"x.txt","base_version":"new","content_block":"b1"}}]}` +
				"\n```\n~~~~\n@b1\nmedio arch"
		case 2:
			if !strings.Contains(prompt, "block @b1 is not closed") {
				t.Fatalf("corrección:\n%s", prompt)
			}
			return "~~~~\n@final\nNo pude.\n~~~~"
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if acts := h.actions(run.ID); len(acts) != 0 {
		t.Fatalf("acciones = %+v", acts)
	}
	steps, _ := h.st.Steps(context.Background(), run.ID)
	if len(steps) != 2 || steps[0].Code != string(protocol.CodeUnclosedBlock) {
		t.Fatalf("pasos = %+v", steps)
	}
}
