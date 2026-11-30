package run

import (
	"os"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// El guion por defecto del sitio de pruebas del chat (TASK-014) debe cumplir
// el contrato del motor: si cambia el contrato, esta prueba lo avisa.
func TestTestsiteDefaultScriptFollowsContract(t *testing.T) {
	f, err := os.Open("../../../testsite/scripts/default.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	replies, err := model.LoadScript(f)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.New([]workspace.RootSpec{{Name: "project", Path: t.TempDir()}}, workspace.Options{})
	if err != nil {
		t.Fatal(err)
	}
	reg := tools.NewRegistry()
	if err := ws.Register(reg); err != nil {
		t.Fatal(err)
	}
	want := []string{"read_file", "apply_patch", ""}
	for i, text := range replies {
		turn, err := protocol.ParseText(text, reg)
		if err != nil {
			t.Fatalf("reply %d does not follow the contract: %v", i, err)
		}
		if want[i] == "" {
			if turn.Type != "final" {
				t.Errorf("reply %d: want final, got %q", i, turn.Type)
			}
			continue
		}
		if len(turn.Calls) != 1 || turn.Calls[0].Tool != want[i] {
			t.Errorf("reply %d: want tool %s, got %+v", i, want[i], turn.Calls)
		}
	}
	if len(replies) != len(want) {
		t.Errorf("want %d replies, got %d", len(want), len(replies))
	}
}
