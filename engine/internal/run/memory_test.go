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
			for _, want := range []string{protocol.Marker(run.ID, 3) + "\nEngine message (same conversation).", "changed files (a.go)", "Reply with only a @memory block", "send the @memory block empty", "## Goal, ## State, ## Decisions, ## Next steps"} {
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
	if p, _ := h.st.GetProject(ctx, h.project.ID); p.Memory != "## Goal\narreglar a.go\n\n## State\nhecho" || run.MemorySavedRev != 0 {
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

// TASK-058: la IA manda solo las secciones que cambian y el motor conserva
// las demás. Una Decisions más corta no se guarda sola: queda como propuesta
// y lo demás se guarda.
func TestMemorySectionsMerge(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	stored := "## Goal\ntienda\n\n## State\ncarrito\n\n## Decisions\n- Go en el motor\n- SQLite\n- sin cgo\n\n## Next steps\npagos"
	rev, err := h.st.SetMemory(ctx, h.project.ID, stored, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := newChatSim(h)
	cycle := func(memory string) store.Run {
		t.Helper()
		p, _ := h.st.GetProject(ctx, h.project.ID)
		base := p.MemoryRev
		run := c.start(StartRequest{MaxMessageBytes: 24000, MemoryBaseRev: &base})
		return c.drive(run.ID, func(n int, prompt string) string { return finalWithMemory("Listo.", memory) })
	}

	// Solo State y Next steps: Goal y Decisions siguen.
	run := cycle("## State\ncarrito y pagos\n\n## Next steps\nenvíos")
	h.want(run, store.RunCompleted, "")
	p, _ := h.st.GetProject(ctx, h.project.ID)
	want := "## Goal\ntienda\n\n## State\ncarrito y pagos\n\n## Decisions\n- Go en el motor\n- SQLite\n- sin cgo\n\n## Next steps\nenvíos"
	if p.Memory != want || run.MemorySavedRev != rev+1 || run.MemoryProposal != "" {
		t.Fatalf("memoria = %q, run = saved %d proposal %q", p.Memory, run.MemorySavedRev, run.MemoryProposal)
	}
	goalAt := p.MemorySectionTimes["Goal"]
	if p.MemorySectionTimes["State"].IsZero() || p.MemorySectionTimes["Next steps"].IsZero() || p.MemorySectionTimes["Decisions"] != goalAt {
		t.Fatalf("tiempos = %v", p.MemorySectionTimes)
	}

	// Decisions más corta, junto con un cambio de State: State se guarda,
	// Decisions queda como propuesta.
	run = cycle("## State\npagos hechos\n\n## Decisions\n- Go en el motor")
	h.want(run, store.RunCompleted, "")
	p, _ = h.st.GetProject(ctx, h.project.ID)
	if !strings.Contains(p.Memory, "## State\npagos hechos") || !strings.Contains(p.Memory, "- SQLite\n- sin cgo") {
		t.Fatalf("memoria guardada = %q", p.Memory)
	}
	if run.MemorySavedRev == 0 || !strings.Contains(run.MemoryProposal, "## Decisions\n- Go en el motor\n\n## Next steps") ||
		strings.Contains(run.MemoryProposal, "SQLite") || !strings.Contains(run.MemoryProposal, "pagos hechos") {
		t.Fatalf("run = saved %d proposal %q", run.MemorySavedRev, run.MemoryProposal)
	}

	// Solo una Decisions más corta: nada se guarda, queda la propuesta.
	before := p.MemoryRev
	run = cycle("## Decisions\n")
	h.want(run, store.RunCompleted, "")
	p, _ = h.st.GetProject(ctx, h.project.ID)
	if p.MemoryRev != before || run.MemorySavedRev != 0 || run.MemoryProposal == "" || strings.Contains(run.MemoryProposal, "## Decisions") {
		t.Fatalf("rev %d→%d, run = saved %d proposal %q", before, p.MemoryRev, run.MemorySavedRev, run.MemoryProposal)
	}

	// Una sección que pasa de su tope es un error de formato.
	c.prompts = nil
	run = c.start(StartRequest{MaxMessageBytes: 24000})
	run = c.drive(run.ID, func(n int, prompt string) string {
		if n == 1 {
			return finalWithMemory("Listo.", "## Goal\n"+strings.Repeat("x", 1100))
		}
		if !strings.Contains(prompt, "the Goal section of the memory is 1100 bytes, over its limit of 1024") {
			t.Fatalf("corrección:\n%s", prompt)
		}
		return finalWithMemory("Listo.", "## Goal\ntienda online")
	})
	h.want(run, store.RunCompleted, "")
	if p, _ := h.st.GetProject(ctx, h.project.ID); !strings.Contains(p.Memory, "## Goal\ntienda online") {
		t.Fatalf("memoria = %q", p.Memory)
	}
}
