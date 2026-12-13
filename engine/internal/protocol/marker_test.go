package protocol_test

import (
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
)

func TestMarker(t *testing.T) {
	m := protocol.Marker("run_0123abcd", 7)
	if m != "[agent-helper:4 run=run_0123abcd step=7]" {
		t.Fatalf("marca = %q", m)
	}
	// La marca va tras la línea de aviso para la persona (TASK-091).
	id, step, ok := protocol.ParseMarker(protocol.Notice + "\n" + m + "\nresto")
	if !ok || id != "run_0123abcd" || step != 7 {
		t.Fatalf("ParseMarker = %q %d %v", id, step, ok)
	}
	// Las marcas de los protocolos anteriores ya no valen (ADR-0053: no hay
	// conversaciones guardadas que seguir).
	for _, bad := range []string{"", "x [agent-helper:4 run=r step=1]", "[agent-helper:2 run=r step=1]", "[agent-helper:3 run=r step=1]", "[agent-helper:5 run=r step=1]", "[agent-helper:4 run=r step=0]", "[agent-helper:4 run=a b step=1]"} {
		if _, _, ok := protocol.ParseMarker(bad); ok {
			t.Errorf("ParseMarker(%q) aceptó una marca inválida", bad)
		}
	}
}
