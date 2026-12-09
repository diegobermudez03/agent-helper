package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// Los guiones del sitio de pruebas del chat (TASK-014) deben cumplir el
// contrato del motor: si cambia el contrato, esta prueba lo avisa.
func TestTestsiteScriptsFollowContract(t *testing.T) {
	root := t.TempDir()
	ws, err := workspace.New([]workspace.RootSpec{{Name: "project", Path: root}}, workspace.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// En Windows una carpeta abierta no se puede borrar: sin esto falla la
	// limpieza de t.TempDir() (TASK-043).
	t.Cleanup(func() { ws.Close() })
	reg := tools.NewRegistry()
	if err := ws.Register(reg); err != nil {
		t.Fatal(err)
	}
	cmds, err := command.New(command.Config{Workdir: root, OutputDir: filepath.Join(t.TempDir(), "o"), Shell: testShell})
	if err != nil {
		t.Fatal(err)
	}
	if err := cmds.Register(reg); err != nil {
		t.Fatal(err)
	}
	// Cada respuesta con llamadas: sus herramientas, en orden ("" = final).
	for name, want := range map[string][][]string{
		"default": {{"read_files"}, {"apply_patch"}, nil},
		"command": {{"run_command"}, {"run_command"}, {"run_command"}, {"run_command"}, nil},
	} {
		f, err := os.Open("../../../testsite/scripts/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		replies, err := model.LoadScript(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if len(replies) != len(want) {
			t.Fatalf("%s: want %d replies, got %d", name, len(want), len(replies))
		}
		for i, text := range replies {
			turn, err := protocol.ParseText(text, reg)
			if err != nil {
				t.Fatalf("%s reply %d does not follow the contract: %v", name, i, err)
			}
			if want[i] == nil {
				if turn.Type != "final" {
					t.Errorf("%s reply %d: want final, got %q", name, i, turn.Type)
				}
				continue
			}
			var got []string
			for _, c := range turn.Calls {
				got = append(got, c.Tool)
			}
			if strings.Join(got, ",") != strings.Join(want[i], ",") {
				t.Errorf("%s reply %d: want tools %v, got %v", name, i, want[i], got)
			}
		}
	}

	// El guion del protocolo v3 (TASK-049): dos objetos de llamadas, un
	// archivo en un bloque con nombre y la respuesta final en su bloque.
	f, err := os.Open("../../../testsite/scripts/v3.json")
	if err != nil {
		t.Fatal(err)
	}
	replies, err := model.LoadScript(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, text := range replies {
		turn, err := protocol.ParseText(text, reg)
		if err != nil {
			t.Fatalf("v3 reply %d does not follow the contract: %v", i, err)
		}
		names := string(turn.Type)
		for _, c := range turn.Calls {
			names += " " + c.Tool
		}
		if turn.Memory != nil {
			names += " memory"
		}
		got = append(got, names)
	}
	if want := []string{"tool_calls read_files list_dir", "tool_calls apply_patch", "final memory"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("v3 script: %q", got)
	}
}
