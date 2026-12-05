package protocol_test

import (
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
)

func TestFinalMemory(t *testing.T) {
	cat := testCatalog(t)
	turn, err := protocol.ParseText("```json\n{\"type\":\"final\",\"text\":\"Listo.\",\"memory\":\"- objetivo: X\"}\n```", cat)
	if err != nil || turn.Memory == nil || *turn.Memory != "- objetivo: X" {
		t.Fatalf("final con memoria: %+v, %v", turn, err)
	}
	turn, err = protocol.ParseText(`{"type":"final","text":"Listo."}`, cat)
	if err != nil || turn.Memory != nil {
		t.Fatalf("final sin memoria: %+v, %v", turn, err)
	}
	_, err = protocol.ParseText(`{"type":"tool_calls","calls":[{"tool":"list_dir"}],"memory":"x"}`, cat)
	if ce, ok := protocol.AsContractError(err); !ok || ce.Code != protocol.CodeMixedTurn {
		t.Fatalf("memoria en tool_calls: %v", err)
	}
	long := strings.Repeat("a", protocol.MaxMemoryBytes+1)
	_, err = protocol.ParseText(`{"type":"final","text":"ok","memory":"`+long+`"}`, cat)
	if ce, ok := protocol.AsContractError(err); !ok || ce.Code != protocol.CodeMemoryTooLong {
		t.Fatalf("memoria larga: %v", err)
	}
}

func TestMarker(t *testing.T) {
	m := protocol.Marker("run_0123abcd", 7)
	if m != "[agent-helper:3 run=run_0123abcd step=7]" {
		t.Fatalf("marca = %q", m)
	}
	id, step, ok := protocol.ParseMarker("texto previo\n" + m + "\nresto")
	if !ok || id != "run_0123abcd" || step != 7 {
		t.Fatalf("ParseMarker = %q %d %v", id, step, ok)
	}
	// Las marcas v2 siguen en conversaciones ya empezadas.
	if id, step, ok := protocol.ParseMarker("[agent-helper:2 run=run_v2 step=3]"); !ok || id != "run_v2" || step != 3 {
		t.Fatalf("ParseMarker v2 = %q %d %v", id, step, ok)
	}
	for _, bad := range []string{"", "x [agent-helper:2 run=r step=1]", "[agent-helper:1 run=r step=1]", "[agent-helper:4 run=r step=1]", "[agent-helper:2 run=r step=0]", "[agent-helper:2 run=a b step=1]"} {
		if _, _, ok := protocol.ParseMarker(bad); ok {
			t.Errorf("ParseMarker(%q) aceptó una marca inválida", bad)
		}
	}
}
