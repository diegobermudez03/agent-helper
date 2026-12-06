package service

import (
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

// TASK-058 por el socket: projects.get da la memoria por secciones con la
// fecha de cada una, la IA manda solo las secciones que cambian y una
// Decisions más corta queda como propuesta con su motivo.
func TestMemorySectionsOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	p, c := h.chat("assisted:chatgpt")
	var det api.ProjectDetail
	h.must(api.MethodProjectsSetMemory, api.SetMemoryParams{ProjectID: p.ID, Memory: "Usa pnpm.\n\n## Goal\ntienda\n\n## Decisions\n- Go\n- SQLite", BaseRev: 0}, &det)
	if len(det.MemorySections) != 3 || det.MemorySections[0].Name != "Other" || det.MemorySections[1].Name != "Goal" ||
		det.MemorySections[2].Text != "- Go\n- SQLite" || det.MemorySections[2].UpdatedAt == 0 {
		t.Fatalf("secciones = %+v", det.MemorySections)
	}
	goalAt := det.MemorySections[1].UpdatedAt

	r := h.startRun(c.ID, "sigue")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	d = h.reply(d, "~~~~\n@final\nListo.\n~~~~\n~~~~\n@memory\n## State\ncarrito hecho\n\n## Decisions\n- Go\n~~~~", api.RunCompleted)
	if d.Run.MemorySavedRev == 0 || d.Run.MemoryProposalReason != "decisions" || !strings.Contains(d.Run.MemoryProposal, "## Decisions\n- Go") {
		t.Fatalf("run = saved %d reason %q proposal %q", d.Run.MemorySavedRev, d.Run.MemoryProposalReason, d.Run.MemoryProposal)
	}
	h.must(api.MethodProjectsGet, api.ProjectParams{ProjectID: p.ID}, &det)
	names := []string{}
	for _, s := range det.MemorySections {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "Other,Goal,State,Decisions" || det.MemorySections[1].UpdatedAt != goalAt ||
		det.MemorySections[2].Text != "carrito hecho" || det.MemorySections[3].Text != "- Go\n- SQLite" {
		t.Fatalf("secciones = %+v", det.MemorySections)
	}
}
