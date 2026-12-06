package run

import (
	"context"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

const cardEnd = `help {"tool":"<name>"} shows a tool's arguments.` + "\n"

// fenced envuelve una llamada como la escribe el chat.
func fenced(s string) string { return "```json\n" + s + "\n```" }

// Criterio 1 de TASK-050: tras varios mensajes, cada texto del motor trae la
// tarjeta del protocolo; una respuesta en prosa provoca el reenvío de las
// instrucciones completas una vez, y no dos en la misma conversación.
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
			return "Lo siento, no tengo herramientas para leer archivos de tu equipo."
		case 5:
			return fenced(call("read_file", obj{"path": "a.txt"}))
		case 6:
			return "No puedo acceder a tu computadora."
		case 7:
			return fenced(call("open_file", obj{"path": "a.txt"})) // herramienta inexistente
		case 8:
			return "~~~~\n@final\nListo.\n~~~~"
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if len(c.prompts) != 8 {
		t.Fatalf("mensajes = %d", len(c.prompts))
	}
	first := c.prompts[0]
	if !strings.Contains(first, "Tools (args") || strings.Contains(first, "---\nagent-helper protocol:") {
		t.Fatalf("el primer mensaje lleva las instrucciones completas, sin tarjeta:\n%s", first)
	}
	for i, p := range c.prompts[1:] {
		if !strings.HasSuffix(p, cardEnd) || !strings.Contains(p, "---\nagent-helper protocol: reply with tool calls") {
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
	// Mensaje 5: tras la prosa, las instrucciones completas.
	if p := c.prompts[4]; !strings.Contains(p, recoveryMark+" (reply contains no tool calls") || !strings.Contains(p, "Tools (args") ||
		!strings.Contains(p, "Continue the task from where it stands") {
		t.Fatalf("recuperación:\n%s", p)
	}
	// Mensajes 7 y 8: la corrección corta, aunque vuelva a perder el
	// protocolo (prosa, herramienta inexistente).
	for _, i := range []int{6, 7} {
		if p := c.prompts[i]; strings.Contains(p, recoveryMark) || strings.Contains(p, "Tools (args") || !strings.Contains(p, "did not follow the protocol") {
			t.Fatalf("mensaje %d: se esperaba la corrección corta:\n%s", i+1, p)
		}
	}
	if !strings.Contains(c.prompts[7], `unknown tool "open_file"`) {
		t.Fatalf("herramienta inexistente:\n%s", c.prompts[7])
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
	if strings.Join(codes, ",") != "no_json,no_json,unknown_tool" {
		t.Fatalf("códigos = %v", codes)
	}
}

// Una herramienta inexistente también provoca el reenvío; y una conversación
// nueva del proveedor (traspaso) vuelve a tener derecho a uno.
func TestRecoveryOncePerConversation(t *testing.T) {
	h := newHarness(t)
	c := newChatSim(h)
	ctx := context.Background()
	run := c.start(StartRequest{})
	var handedOff bool
	for n := 1; ; n++ {
		r, err := c.r.Resume(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if r.State != store.RunAwaitingReply {
			run = r
			break
		}
		c.prompts = append(c.prompts, r.PendingPrompt)
		var reply string
		switch n {
		case 1:
			reply = fenced(call("open_file", obj{"path": "a.txt"}))
		case 2:
			reply = fenced(call("list_dir", obj{}))
		case 3:
			// El usuario pide seguir en una conversación nueva.
			if err := c.r.NewConversation(ctx, r.ID, r.StepCount, HandoffUser); err != nil {
				t.Fatal(err)
			}
			handedOff = true
			continue
		case 4:
			reply = "No tengo acceso a herramientas."
		case 5:
			reply = "~~~~\n@final\nListo.\n~~~~"
		default:
			t.Fatalf("mensaje %d de más", n)
		}
		if err := c.r.Reply(ctx, r.ID, r.StepCount, reply); err != nil {
			t.Fatal(err)
		}
	}
	h.want(run, store.RunCompleted, "")
	if !handedOff || len(c.prompts) != 5 {
		t.Fatalf("mensajes = %d", len(c.prompts))
	}
	if !strings.Contains(c.prompts[1], recoveryMark+` (calls[0]: unknown tool "open_file"`) {
		t.Fatalf("herramienta inexistente:\n%s", c.prompts[1])
	}
	if !strings.Contains(c.prompts[3], "Tools (args") || strings.Contains(c.prompts[3], recoveryMark) {
		t.Fatalf("traspaso:\n%s", c.prompts[3])
	}
	if !strings.Contains(c.prompts[4], recoveryMark) {
		t.Fatalf("la conversación nueva recibe su propio reenvío:\n%s", c.prompts[4])
	}
}

// Un ciclo que sigue en la conversación de uno anterior (intro corta) no
// recibe otro reenvío si el anterior ya lo usó.
func TestRecoveryCountsEarlierCyclesOfTheConversation(t *testing.T) {
	h := newHarness(t)
	c := newChatSim(h)
	run := c.start(StartRequest{})
	run = c.driveRaw(run.ID, func(n int, _ string) string {
		if n == 1 {
			return "Hola, ¿en qué te ayudo?"
		}
		return "~~~~\n@final\nListo.\n~~~~"
	})
	h.want(run, store.RunCompleted, "")
	if !strings.Contains(c.prompts[1], recoveryMark) {
		t.Fatalf("primer ciclo:\n%s", c.prompts[1])
	}
	c.prompts = nil
	run = c.start(StartRequest{Intro: store.IntroShort})
	run = c.driveRaw(run.ID, func(n int, _ string) string {
		if n == 1 {
			return "No tengo herramientas."
		}
		return "~~~~\n@final\nListo.\n~~~~"
	})
	h.want(run, store.RunCompleted, "")
	if p := c.prompts[0]; !strings.HasPrefix(p, protocol.Marker(run.ID, 1)+"\n"+WebCycleIntro) || strings.Contains(p, "Tools (args") || !strings.HasSuffix(p, cardEnd) {
		t.Fatalf("ciclo en la misma conversación:\n%s", p)
	}
	if p := c.prompts[1]; strings.Contains(p, recoveryMark) || !strings.Contains(p, "did not follow the protocol") {
		t.Fatalf("segundo ciclo, misma conversación: se esperaba la corrección corta:\n%s", p)
	}
	// Un ciclo con las instrucciones completas es otra conversación.
	c.prompts = nil
	run = c.start(StartRequest{})
	run = c.driveRaw(run.ID, func(n int, _ string) string {
		if n == 1 {
			return "No tengo herramientas."
		}
		return "~~~~\n@final\nListo.\n~~~~"
	})
	if !strings.Contains(c.prompts[1], recoveryMark) {
		t.Fatalf("conversación nueva:\n%s", c.prompts[1])
	}
}

// Los modelos que no son chats web no reciben el reenvío.
func TestNoRecoveryForLocalModels(t *testing.T) {
	h := newHarness(t, "Hola.", `{"type":"final","text":"ok"}`)
	run, err := h.r.Create(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "x"})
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
	for _, want := range []string{"- read_files {files*: [{end_line: integer, path*: string, start_line: integer}]}: Read one or more files as numbered lines, each with its own line range.", "- help {tool: string}", "- read_more {"} {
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

// El cupo de mensajes que da la extensión llega a la IA en el primer mensaje
// y baja en cada uno; al acabarse, se le pide cerrar.
func TestMessagesLeftInEveryMessage(t *testing.T) {
	h := newHarness(t)
	c := newChatSim(h)
	left := 3
	run := c.start(StartRequest{Limits: Limits{MessagesLeft: &left}})
	run = c.drive(run.ID, func(n int, _ string) string {
		if n < 4 {
			return call("list_dir", obj{})
		}
		return `{"type":"final","text":"ok"}`
	})
	h.want(run, store.RunCompleted, "")
	want := []string{
		"About 2 more messages are left in this chat's usage window",
		"About 1 more message is left in this chat's usage window: finish with your final answer in your next reply.",
		"This chat is at its estimated message limit: finish now",
		"This chat is at its estimated message limit: finish now",
	}
	for i, w := range want {
		if !strings.Contains(c.prompts[i], w) {
			t.Fatalf("mensaje %d sin %q:\n%s", i+1, w, c.prompts[i])
		}
	}
	if !strings.Contains(c.prompts[0], w0) {
		t.Fatalf("primer mensaje:\n%s", c.prompts[0])
	}
	// Sin cupo conocido, nada.
	c.prompts = nil
	run = c.start(StartRequest{})
	c.drive(run.ID, func(int, string) string { return `{"type":"final","text":"ok"}` })
	if strings.Contains(c.prompts[0], "usage window") {
		t.Fatalf("sin cupo:\n%s", c.prompts[0])
	}
}

const w0 = "About 2 more messages are left in this chat's usage window: group calls and finish before they run out.\nStart now. "

// Los topes de lectura de la ejecución llegan a las herramientas.
func TestReadBudgetReachesTools(t *testing.T) {
	h := newHarness(t)
	var b strings.Builder
	for i := range 100 {
		b.WriteString(strings.Repeat("x", 10) + string(rune('a'+i%26)) + "\n")
	}
	h.write("big.txt", b.String())
	c := newChatSim(h)
	run := c.start(StartRequest{Limits: Limits{MaxReadLines: 30, MaxSearchResults: 5}})
	run = c.drive(run.ID, func(n int, _ string) string {
		if n == 1 {
			return turn(tc("read_file", obj{"path": "big.txt"}), tc("search_files", obj{"query": "xxxxx"}))
		}
		return `{"type":"final","text":"ok"}`
	})
	h.want(run, store.RunCompleted, "")
	res := resultsIn(t, c.prompts[1])
	if !strings.Contains(res[0].Output, "; more from start_line 31)") || res[0].More == nil || res[0].More.StartLine != 31 {
		t.Fatalf("read_file con tope 30:\n%s", res[0].Output)
	}
	if !strings.Contains(res[1].Output, "max_results=5") {
		t.Fatalf("search_files con tope 5:\n%s", res[1].Output)
	}
	if err := (Limits{MaxReadLines: -1}).withDefaults().Validate(); err == nil {
		t.Fatal("max_read_lines negativo aceptado")
	}
	neg := -1
	if err := (Limits{MessagesLeft: &neg}).withDefaults().Validate(); err == nil {
		t.Fatal("messages_left negativo aceptado")
	}
}
