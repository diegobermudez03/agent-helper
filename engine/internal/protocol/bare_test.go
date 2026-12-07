package protocol_test

import (
	"testing"

	. "github.com/diegobermudez03/agent-helper/engine/internal/protocol"
)

// TASK-058: en ChatGPT real la extensión entregó la respuesta final sin las
// cercas de cuatro tildes ("@final" como primera línea de texto normal): se
// acepta sin gastar un mensaje en una corrección, con @memory suelta o en
// bloque, y conservando los bloques de código de dentro.
func TestBareFinal(t *testing.T) {
	cat := testCatalog(t)
	turn, err := ParseText("@final\nNo pude completar la tarea.\n\n**Pendiente:** la ruta.", cat)
	if err != nil || turn.Type != TurnFinal || turn.Text != "No pude completar la tarea.\n\n**Pendiente:** la ruta." || turn.Memory != nil {
		t.Fatalf("turn = %+v, %v", turn, err)
	}
	turn, err = ParseText("Listo.\n\n@final\nHecho:\n~~~\nprint(1)\n@memory\n~~~\nfin\n\n@memory\n## State\nhecho", cat)
	if err != nil || turn.Text != "Hecho:\n~~~\nprint(1)\n@memory\n~~~\nfin" || turn.Memory == nil || *turn.Memory != "## State\nhecho" {
		t.Fatalf("turn = %+v (memory %v), %v", turn, turn.Memory, err)
	}
	turn, err = ParseText("@final\nHecho.\n~~~~\n@memory\n## Goal\ng\n~~~~", cat)
	if err != nil || turn.Text != "Hecho." || turn.Memory == nil || *turn.Memory != "## Goal\ng" {
		t.Fatalf("turn = %+v, %v", turn, err)
	}
	// Las llamadas mandan; un @final dentro de un bloque de código no cuenta.
	if turn, err := ParseText("@final\nluego\n```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"read_file\",\"args\":{\"path\":\"a\"}}]}\n```", cat); err != nil || turn.Type != TurnToolCalls {
		t.Fatalf("calls = %+v, %v", turn, err)
	}
	if _, err := ParseText("texto\n```\nx = 1\n@final\nno\n```", cat); err == nil {
		t.Fatal("@final inside a code block was taken as the final answer")
	}
	if _, err := ParseText("@final\n   \n", cat); err == nil {
		t.Fatal("empty bare final accepted")
	}
	if mem, ok := MemoryOnly("@memory\n## State\nhecho"); !ok || mem != "## State\nhecho" {
		t.Fatalf("MemoryOnly = %q %v", mem, ok)
	}
}
