package model

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
)

func TestManualPromptMarksAndFitsResults(t *testing.T) {
	big := strings.Repeat("línea con \"comillas\" y ñ\n", 800) // ~21 KB, con escapes
	results := []protocol.ToolResult{
		{ActionID: "act_small", Tool: "list_dir", Status: protocol.ResultOK, Output: "a.go\nb.go\n"},
		{ActionID: "act_big1", Tool: "read_file", Status: protocol.ResultOK, Output: big},
		{ActionID: "act_big2", Tool: "read_file", Status: protocol.ResultOK, Output: big + big},
	}
	req := Request{RunID: "run_x", Step: 3, MaxMessageBytes: 8000, Messages: []Message{
		{Role: RoleUser, Content: "goal"},
		{Role: RoleAssistant, Content: "{}"},
		{Role: RoleTool, Content: mustJSON(results), Results: results},
	}}
	p := ManualPrompt(req)
	if len(p) > req.MaxMessageBytes {
		t.Fatalf("prompt de %d bytes, tope %d", len(p), req.MaxMessageBytes)
	}
	if !strings.HasPrefix(p, protocol.Notice+"\n[agent-helper:4 run=run_x step=3]\n") {
		t.Fatalf("sin marca:\n%s", p[:80])
	}
	start := strings.Index(p, "[{")
	end := strings.LastIndex(p, "}]") + 2
	var got []protocol.ToolResult
	if err := json.Unmarshal([]byte(p[start:end]), &got); err != nil {
		t.Fatal(err)
	}
	if got[0].Output != results[0].Output || got[0].Truncated {
		t.Errorf("el resultado corto se recortó: %+v", got[0])
	}
	// El aviso va en el campo more (TASK-051), nunca dentro del texto.
	for i := 1; i < 3; i++ {
		m := got[i].More
		if m == nil || !got[i].Truncated || strings.Contains(got[i].Output, "read_") {
			t.Fatalf("resultado %d sin more: %+v", i, got[i].More)
		}
		if m.ID != results[i].ActionID || m.Offset != len(got[i].Output) || m.Offset == 0 || m.Offset >= len(results[i].Output) {
			t.Errorf("more %d incoherente: %+v (mostrados %d de %d)", i, m, len(got[i].Output), len(results[i].Output))
		}
		if !strings.HasPrefix(results[i].Output, got[i].Output) {
			t.Errorf("la parte mostrada %d no es el principio de la salida", i)
		}
	}

	// Sin tope, el mensaje lleva todo.
	req.MaxMessageBytes = 0
	if p := ManualPrompt(req); !strings.Contains(p, mustJSON(results)) {
		t.Fatal("sin tope los resultados deberían ir completos")
	}
}

func TestManualPromptFirstMessageMarker(t *testing.T) {
	p := ManualPrompt(Request{RunID: "run_y", Step: 1, WebSystem: "SHORT", Messages: []Message{{Role: RoleUser, Content: "task"}}})
	if !strings.HasPrefix(p, protocol.Notice+"\n[agent-helper:4 run=run_y step=1]\nSHORT\nThe user's message:\ntask\n") {
		t.Fatalf("prompt:\n%s", p)
	}
	id, step, ok := protocol.ParseMarker(p)
	if !ok || id != "run_y" || step != 1 {
		t.Fatalf("marca: %q %d %v", id, step, ok)
	}
}

func TestWaterLevel(t *testing.T) {
	for _, c := range []struct {
		sizes        []int
		total, level int
	}{
		{[]int{10, 100, 100}, 110, 50},
		{[]int{10, 20}, 100, 100},
		{[]int{100, 100}, 0, 0},
	} {
		if got := waterLevel(c.sizes, c.total); got != c.level {
			t.Errorf("waterLevel(%v, %d) = %d, want %d", c.sizes, c.total, got, c.level)
		}
	}
}
