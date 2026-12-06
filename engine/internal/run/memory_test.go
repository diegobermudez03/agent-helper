package run

import (
	"context"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// TASK-034: en un chat web, un ciclo que cambió archivos y cierra sin
// "memory" recibe un recordatorio (una vez por ciclo); la respuesta final
// repetida guarda la memoria. "memory" vacío es "sin cambios" (no borra la
// memoria) y, tras el recordatorio, el ciclo cierra igual.
func TestMemoryReminderAfterFileChanges(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.write("a.go", "package a\n// TODO\n")
	h.setMode(store.PermissionAcceptEdits)
	if _, err := h.st.SetMemory(ctx, h.project.ID, "Goal: vieja", 0); err != nil {
		t.Fatal(err)
	}
	c := newChatSim(h)

	// Primer ciclo: olvida la memoria, recibe el recordatorio y la manda.
	run := c.start(StartRequest{MaxMessageBytes: 24000})
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return turn(tc("apply_patch", patchArgs(h, "a.go", "// TODO", "// hecho")))
		case 2:
			return final("Listo.")
		case 3:
			for _, want := range []string{protocol.Marker(run.ID, 3) + "\nEngine message (same conversation).", "changed files (a.go)", "Reply with only a @memory block", "send the @memory block empty", "Goal, State, Decisions, Next steps"} {
				if !strings.Contains(prompt, want) {
					t.Fatalf("el recordatorio no trae %q:\n%s", want, prompt)
				}
			}
			return finalWithMemory("Listo.", "Goal: arreglar a.go\nState: hecho")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if run.FinalText != "Listo." || run.MemorySavedRev != 2 {
		t.Fatalf("run = %+v", run)
	}
	steps, _ := h.st.Steps(ctx, run.ID)
	if len(steps) != 3 || steps[1].Kind != store.StepMemoryReminder || !strings.Contains(steps[1].Feedback, "a.go") {
		t.Fatalf("pasos = %+v", steps)
	}

	// Segundo ciclo: tras el recordatorio responde con "memory" vacío; el
	// ciclo cierra y la memoria no se borra.
	c.prompts = nil
	run = c.start(StartRequest{MaxMessageBytes: 24000})
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return turn(tc("apply_patch", patchArgs(h, "a.go", "// hecho", "// hecho 2")))
		case 2:
			return finalWithMemory("Listo otra vez.", "  ")
		case 3:
			if !strings.Contains(prompt, "changed files (a.go)") {
				t.Fatalf("recordatorio:\n%s", prompt)
			}
			return finalWithMemory("Listo otra vez.", "")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if p, _ := h.st.GetProject(ctx, h.project.ID); p.Memory != "Goal: arreglar a.go\nState: hecho" || run.MemorySavedRev != 0 {
		t.Fatalf("memoria = %q (rev guardada %d)", p.Memory, run.MemorySavedRev)
	}

	// Tercer ciclo: solo lee; cerrar sin memoria no pide nada.
	c.prompts = nil
	run = c.start(StartRequest{MaxMessageBytes: 24000})
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return turn(tc("read_files", obj{"files": []obj{{"path": "a.go"}}}))
		case 2:
			return final("a.go está bien.")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
}

// Un modelo que no recibe el prompt del chat web (Ollama, simulados) no
// conoce "memory": no se le recuerda.
func TestNoMemoryReminderOutsideWebChats(t *testing.T) {
	h := newHarness(t)
	h.write("a.go", "package a\n// TODO\n")
	h.setMode(store.PermissionAcceptEdits)
	h.model.inner = &model.Scripted{Replies: []string{
		turn(tc("apply_patch", patchArgs(h, "a.go", "// TODO", "// hecho"))),
		final("Listo."),
	}}
	run := h.start(Limits{})
	h.want(run, store.RunCompleted, "")
}
