package run

import (
	"context"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

const cardEnd = `help {"tool":"<name>"} shows a tool's arguments.` + "\n"

// fenced envuelve una llamada como la escribe el chat.
func fenced(s string) string { return "```json\n" + s + "\n```" }

// Criterio 1 de TASK-050, en el protocolo v4: tras varios mensajes, cada
// texto del motor trae la tarjeta del protocolo; pedir una herramienta que no
// existe provoca el reenvío de las instrucciones completas una vez, y no dos
// en la misma conversación. Una respuesta en prosa ya no es un error: cierra
// el ciclo (TASK-091).
func TestProtocolCardAndRecoveryOnce(t *testing.T) {
	h := newHarness(t)
	h.write("a.txt", "hola\n")
	c := newChatSim(h)
	run := c.start(StartRequest{})
	run = c.driveRaw(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return fenced(call("read_file", obj{"path": "a.txt"}))
		case 2, 3:
			return fenced(call("list_dir", obj{}))
		case 4:
			return fenced(call("open_file", obj{"path": "a.txt"})) // herramienta inexistente
		case 5:
			return fenced(call("read_file", obj{"path": "a.txt"}))
		case 6:
			return fenced(call("open_file", obj{"path": "a.txt"})) // y otra vez
		case 7:
			return "Listo."
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if len(c.prompts) != 7 {
		t.Fatalf("mensajes = %d", len(c.prompts))
	}
	first := c.prompts[0]
	if !strings.Contains(first, "Tools (args") || strings.Contains(first, "---\nagent-helper protocol:") {
		t.Fatalf("el primer mensaje lleva las instrucciones completas, sin tarjeta:\n%s", first)
	}
	for i, p := range c.prompts[1:] {
		if !strings.HasSuffix(p, cardEnd) || !strings.Contains(p, "---\nagent-helper protocol: to act") {
			t.Fatalf("mensaje %d sin la tarjeta al final:\n%s", i+2, p)
		}
		for _, name := range []string{"read_files", "read_more", "apply_patch", "run_command", "help"} {
			if !strings.Contains(p[strings.LastIndex(p, "Tools: "):], name) {
				t.Fatalf("la tarjeta del mensaje %d no nombra %s", i+2, name)
			}
		}
	}
	card := c.prompts[1][strings.LastIndex(c.prompts[1], "---\nagent-helper protocol:"):]
	if len(card) >= 600 {
		t.Fatalf("la tarjeta ocupa %d bytes (tope 600):\n%s", len(card), card)
	}
	// Mensaje 5: tras la herramienta inexistente, las instrucciones completas.
	if p := c.prompts[4]; !strings.Contains(p, recoveryMark+` (calls[0]: unknown tool "open_file"`) || !strings.Contains(p, "Tools (args") ||
		!strings.Contains(p, "Continue the task from where it stands") {
		t.Fatalf("recuperación:\n%s", p)
	}
	// Mensaje 7: la corrección corta, aunque vuelva a perder el protocolo.
	if p := c.prompts[6]; strings.Contains(p, recoveryMark) || strings.Contains(p, "Tools (args") ||
		!strings.Contains(p, "did not follow the protocol") || !strings.Contains(p, `unknown tool "open_file"`) {
		t.Fatalf("se esperaba la corrección corta:\n%s", p)
	}
	steps, err := h.st.Steps(context.Background(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, st := range steps {
		if st.Kind == store.StepContractError {
			codes = append(codes, st.Code)
		}
	}
	if strings.Join(codes, ",") != "unknown_tool,unknown_tool" {
		t.Fatalf("códigos = %v", codes)
	}
}

// Una herramienta inexistente también provoca el reenvío, una vez por
// ejecución; la ejecución siguiente vuelve a tener derecho al suyo.
func TestRecoveryOncePerRun(t *testing.T) {
	h := newHarness(t)
	c := newChatSim(h)
	run := c.start(StartRequest{})
	run = c.driveRaw(run.ID, func(n int, _ string) string {
		switch n {
		case 1:
			return fenced(call("open_file", obj{"path": "a.txt"})) // herramienta inexistente
		case 2:
			return fenced(call("open_file", obj{"path": "a.txt"}))
		}
		return "Listo."
	})
	h.want(run, store.RunCompleted, "")
	if len(c.prompts) != 3 {
		t.Fatalf("mensajes = %d", len(c.prompts))
	}
	if !strings.Contains(c.prompts[1], recoveryMark+` (calls[0]: unknown tool "open_file"`) {
		t.Fatalf("herramienta inexistente:\n%s", c.prompts[1])
	}
	if p := c.prompts[2]; strings.Contains(p, recoveryMark) || !strings.Contains(p, "did not follow the protocol") {
		t.Fatalf("segundo fallo de la misma ejecución: se esperaba la corrección corta:\n%s", p)
	}
	// Otra ejecución: su propio reenvío.
	c.prompts = nil
	run = c.start(StartRequest{Goal: "sigue"})
	run = c.driveRaw(run.ID, func(n int, _ string) string {
		if n == 1 {
			return fenced(call("open_file", obj{"path": "a.txt"}))
		}
		return "Listo."
	})
	h.want(run, store.RunCompleted, "")
	if !strings.Contains(c.prompts[1], recoveryMark) {
		t.Fatalf("ejecución nueva:\n%s", c.prompts[1])
	}
}

// Los modelos que no son chats web no reciben el reenvío.
func TestNoRecoveryForLocalModels(t *testing.T) {
	h := newHarness(t, `{"type":"tool_calls","calls":[{"tool":"open_file"}]}`, `{"type":"final","text":"ok"}`)
	run, err := h.r.Create(context.Background(), StartRequest{Provider: "script:test", Workdir: h.root, Goal: "x"})
	if err != nil {
		t.Fatal(err)
	}
	run = h.resume(run.ID)
	h.want(run, store.RunCompleted, "")
	steps, _ := h.st.Steps(context.Background(), run.ID)
	if len(steps) != 2 || strings.HasPrefix(steps[0].Feedback, recoveryMark) {
		t.Fatalf("pasos = %+v", steps)
	}
}

// help lista las herramientas con su firma, o explica una.
func TestHelpTool(t *testing.T) {
	h := newHarness(t)
	c := newChatSim(h)
	run := c.start(StartRequest{})
	run = c.drive(run.ID, func(n int, _ string) string {
		if n == 1 {
			return turn(tc("help", obj{}), tc("help", obj{"tool": "apply_patch"}), tc("help", obj{"tool": "nope"}))
		}
		return `{"type":"final","text":"ok"}`
	})
	h.want(run, store.RunCompleted, "")
	res := resultsIn(t, c.prompts[1])
	if len(res) != 3 {
		t.Fatalf("resultados = %+v", res)
	}
	all, one, none := res[0].Output, res[1].Output, res[2].Output
	for _, want := range []string{"- read_files {files*: [{end_line: integer, formulas: boolean, path*: string, start_line: integer}]}: Read several files at once as numbered lines", "- help {tool: string}", "- read_more {"} {
		if !strings.Contains(all, want) {
			t.Fatalf("help sin argumentos no trae %q:\n%s", want, all)
		}
	}
	// Los alias retirados se aceptan, pero no se anuncian (TASK-051).
	for _, alias := range []string{"- read_file ", "- read_output ", "- read_command_output "} {
		if strings.Contains(all, alias) {
			t.Fatalf("help anuncia el alias %q:\n%s", alias, all)
		}
	}
	for _, want := range []string{"apply_patch {", "base_version is the version shown by read_files", "- edits ([{new_text*", "  - old_text (string, required): Exact text"} {
		if !strings.Contains(one, want) {
			t.Fatalf("help apply_patch no trae %q:\n%s", want, one)
		}
	}
	if !strings.Contains(none, `There is no tool "nope". Tools: `) {
		t.Fatalf("help nope:\n%s", none)
	}
}
