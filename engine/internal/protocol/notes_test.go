package protocol_test

import (
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
)

// ADR-0026: la respuesta a la petición de notas vale como objeto notes (en
// un bloque ```json o con texto alrededor) o como prosa sin JSON. Un turno
// del contrato, JSON mal formado o notas vacías no son notas; y "notes" no es
// un turno válido fuera de esa petición.
func TestParseNotes(t *testing.T) {
	for _, c := range []struct {
		name, in, want string
		ok             bool
	}{
		{"bloque", "```json\n{\"type\":\"notes\",\"text\":\" - falta b.go\\n- usa tabs \"}\n```", "- falta b.go\n- usa tabs", true},
		{"con texto", "Aquí van.\n{\"type\": \"notes\", \"text\": \"hecho: a.go\"}\nSaludos", "hecho: a.go", true},
		{"prosa", "\n## Notas\n- falta b.go\n", "## Notas\n- falta b.go", true},
		{"tool_calls", "```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"list_dir\"}]}\n```", "", false},
		{"final", `{"type":"final","text":"listo"}`, "", false},
		{"vacías", `{"type":"notes","text":"  "}`, "", false},
		{"mal formado", "```json\n{\"type\":\"notes\",\"text\":\"sin cerrar\n```", "", false},
		{"dos objetos", `{"type":"notes","text":"a"} {"type":"notes","text":"b"}`, "", false},
		{"nada", "   ", "", false},
	} {
		got, ok := protocol.ParseNotes(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: ParseNotes = %q, %v; se esperaba %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}
	_, err := protocol.ParseText(`{"type":"notes","text":"a"}`, testCatalog(t))
	if ce, ok := protocol.AsContractError(err); !ok || ce.Code != protocol.CodeUnknownType || !strings.Contains(ce.Message, "notes") {
		t.Fatalf("notes como turno: %v", err)
	}
}
