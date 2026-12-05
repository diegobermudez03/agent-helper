package model

import (
	"encoding/json"
	"regexp"
	"strconv"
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
	if !strings.HasPrefix(p, "[agent-helper:3 run=run_x step=3]\n") {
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
	re := regexp.MustCompile(`\[cut to fit the chat: showing bytes 0-(\d+) of (\d+); read the rest with read_output \{"action_id":"(act_big\d)","offset":(\d+)\}\]$`)
	for i := 1; i < 3; i++ {
		m := re.FindStringSubmatch(got[i].Output)
		if m == nil || !got[i].Truncated {
			t.Fatalf("resultado %d sin aviso: …%s", i, got[i].Output[max(0, len(got[i].Output)-200):])
		}
		n, _ := strconv.Atoi(m[1])
		total, _ := strconv.Atoi(m[2])
		if m[3] != results[i].ActionID || m[4] != m[1] || total != len(results[i].Output) || n == 0 {
			t.Errorf("aviso %d incoherente: %v", i, m)
		}
		if !strings.HasPrefix(results[i].Output, strings.TrimSuffix(got[i].Output, "\n"+m[0])) {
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
	if !strings.HasPrefix(p, "[agent-helper:3 run=run_y step=1]\nSHORT\nThe user's message:\ntask\n") {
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
