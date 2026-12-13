package protocol_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

func testCatalog(t *testing.T) *tools.Registry {
	t.Helper()
	reg := tools.NewRegistry()
	defs := []tools.Definition{
		{
			Name:        "read_file",
			Description: "Read a range of numbered lines from a file.",
			Params: &tools.Schema{
				Type: "object",
				Properties: map[string]*tools.Schema{
					"path":       {Type: "string", MinLength: tools.Ptr(1)},
					"start_line": {Type: "integer", Minimum: tools.Ptr(1.0)},
					"end_line":   {Type: "integer", Minimum: tools.Ptr(1.0)},
				},
				Required: []string{"path"},
			},
		},
		{
			Name:        "list_dir",
			Description: "List a directory.",
			Params: &tools.Schema{
				Type:       "object",
				Properties: map[string]*tools.Schema{"path": {Type: "string"}},
			},
		},
	}
	for _, d := range defs {
		if err := reg.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

func TestParse(t *testing.T) {
	cat := testCatalog(t)
	tests := []struct {
		name    string
		in      string
		want    protocol.Code // vacío = válido
		msgPart string        // fragmento esperado del mensaje para el modelo
		check   func(t *testing.T, turn protocol.ModelTurn)
	}{
		{
			name: "tool_calls válido",
			in:   `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"internal/balance.go","start_line":37,"end_line":70}}]}`,
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if turn.Type != protocol.TurnToolCalls || len(turn.Calls) != 1 || turn.Calls[0].Tool != "read_file" {
					t.Fatalf("turno inesperado: %+v", turn)
				}
			},
		},
		{
			name: "varias llamadas válidas",
			in:   `{"type":"tool_calls","calls":[{"tool":"list_dir","args":{"path":"."}},{"tool":"read_file","args":{"path":"a.go"}}]}`,
		},
		{
			name: "args ausentes se normalizan a objeto vacío",
			in:   `{"type":"tool_calls","calls":[{"tool":"list_dir"}]}`,
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if string(turn.Calls[0].Args) != "{}" {
					t.Fatalf("args = %s, want {}", turn.Calls[0].Args)
				}
			},
		},
		{
			name: "entero escrito como 37.0 se acepta",
			in:   `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"a.go","start_line":37.0}}]}`,
		},
		{
			name: "final válido",
			in:   `{"type":"final","text":"Corregí el cálculo y las pruebas pasaron."}`,
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if turn.Type != protocol.TurnFinal || !strings.HasPrefix(turn.Text, "Corregí") {
					t.Fatalf("turno inesperado: %+v", turn)
				}
			},
		},
		{name: "tipo desconocido", in: `{"type":"thinking","text":"hmm"}`, want: protocol.CodeUnknownType, msgPart: `"thinking"`},
		{name: "sin tipo", in: `{"text":"hola"}`, want: protocol.CodeUnknownType, msgPart: `missing "type"`},
		{name: "campo desconocido", in: `{"type":"final","text":"x","confidence":0.9}`, want: protocol.CodeUnknownField, msgPart: "confidence"},
		{name: "campo desconocido en la llamada", in: `{"type":"tool_calls","calls":[{"tool":"list_dir","id":"1"}]}`, want: protocol.CodeUnknownField},
		{name: "JSON parcial (streaming cortado)", in: `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"a.g`, want: protocol.CodeIncompleteJSON},
		{name: "JSON parcial tras una clave", in: `{"type":"final","text":`, want: protocol.CodeIncompleteJSON},
		{name: "JSON mal formado", in: `{"type":"final" "text":"x"}`, want: protocol.CodeInvalidJSON},
		{name: "vacío", in: "  \n", want: protocol.CodeNoJSON},
		{name: "dos valores JSON seguidos", in: `{"type":"final","text":"a"} {"type":"final","text":"b"}`, want: protocol.CodeMultipleJSON},
		{name: "basura tras el objeto", in: `{"type":"final","text":"a"} gracias`, want: protocol.CodeInvalidJSON, msgPart: "after the JSON object"},
		{name: "calls vacío", in: `{"type":"tool_calls","calls":[]}`, want: protocol.CodeEmptyCalls},
		{name: "llamada sin herramienta", in: `{"type":"tool_calls","calls":[{"args":{"path":"a"}}]}`, want: protocol.CodeMissingTool, msgPart: "calls[0]"},
		{name: "herramienta no registrada", in: `{"type":"tool_calls","calls":[{"tool":"delete_all","args":{}}]}`, want: protocol.CodeUnknownTool, msgPart: "available: list_dir, read_file"},
		{name: "argumento con tipo incorrecto", in: `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"a.go","start_line":"37"}}]}`, want: protocol.CodeInvalidArgs, msgPart: "args.start_line: expected integer, got string"},
		{name: "argumento requerido ausente", in: `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"start_line":1}}]}`, want: protocol.CodeInvalidArgs, msgPart: `missing required property "path"`},
		{name: "argumento desconocido", in: `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"a","mode":"rw"}}]}`, want: protocol.CodeInvalidArgs, msgPart: `unknown property "mode"`},
		{name: "argumento fuera de rango", in: `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"a","start_line":0}}]}`, want: protocol.CodeInvalidArgs, msgPart: "must be >= 1"},
		{name: "entero con decimales", in: `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"a","start_line":3.5}}]}`, want: protocol.CodeInvalidArgs, msgPart: "expected integer"},
		{name: "args no es objeto", in: `{"type":"tool_calls","calls":[{"tool":"read_file","args":["a"]}]}`, want: protocol.CodeInvalidArgs, msgPart: "expected object, got array"},
		{name: "error en la segunda llamada", in: `{"type":"tool_calls","calls":[{"tool":"list_dir"},{"tool":"read_file","args":{}}]}`, want: protocol.CodeInvalidArgs, msgPart: "calls[1] read_file"},
		{name: "final vacío", in: `{"type":"final","text":"   "}`, want: protocol.CodeEmptyFinal},
		{name: "final con llamadas", in: `{"type":"final","text":"x","calls":[{"tool":"list_dir"}]}`, want: protocol.CodeMixedTurn},
		{name: "tool_calls con texto", in: `{"type":"tool_calls","text":"voy a leer","calls":[{"tool":"list_dir"}]}`, want: protocol.CodeMixedTurn},
		{name: "tipo de campo incorrecto", in: `{"type":"tool_calls","calls":{"tool":"list_dir"}}`, want: protocol.CodeInvalidJSON, msgPart: "calls"},
		{name: "demasiadas llamadas", in: manyCalls(protocol.MaxCallsPerTurn + 1), want: protocol.CodeTooManyCalls},
		{name: "máximo de llamadas permitido", in: manyCalls(protocol.MaxCallsPerTurn)},
		{name: "turno demasiado grande", in: `{"type":"final","text":"` + strings.Repeat("a", protocol.MaxTurnBytes) + `"}`, want: protocol.CodeTooLarge},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			turn, err := protocol.Parse([]byte(tc.in), cat)
			assertResult(t, turn, err, tc.want, tc.msgPart, tc.check)
		})
	}
}

func TestParseText(t *testing.T) {
	cat := testCatalog(t)
	tests := []struct {
		name    string
		in      string
		want    protocol.Code
		msgPart string
		check   func(t *testing.T, turn protocol.ModelTurn)
	}{
		// Una respuesta que es solo el objeto final se acepta con su texto;
		// el mismo objeto dentro de prosa es parte de la respuesta final.
		{
			name: "un objeto final a solas",
			in:   "```json\n" + `{"type":"final","text":"listo"}` + "\n```",
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if turn.Type != protocol.TurnFinal || turn.Text != "listo" {
					t.Fatalf("turno = %+v", turn)
				}
			},
		},
		{
			name: "un objeto final dentro de prosa",
			in:   "Ya está: " + `{"type":"final","text":"listo"}`,
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if turn.Type != protocol.TurnFinal || !strings.Contains(turn.Text, `"text":"listo"`) {
					t.Fatalf("turno = %+v", turn)
				}
			},
		},
		{
			name: "JSON rodeado de texto",
			in:   "Voy a leer el archivo.\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"read_file\",\"args\":{\"path\":\"a.go\"}}]}\nEspero el resultado.",
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if turn.Calls[0].Tool != "read_file" {
					t.Fatalf("turno inesperado: %+v", turn)
				}
			},
		},
		{
			name: "cerca json con llaves y comillas dentro de una cadena",
			in:   "Aquí va:\n```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"read_file\",\"args\":{\"path\":\"a {b} \\\"c\\\".go\"}}]}\n```\n",
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if got := argString(t, turn, 0, "path"); got != `a {b} "c".go` {
					t.Fatalf("path = %q", got)
				}
			},
		},
		{name: "llaves sueltas en la prosa se ignoran", in: "Uso la sintaxis {x} de plantillas.\nYa está."},
		{
			name: "llamadas y final en la misma respuesta cuentan como llamadas",
			in:   "```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"list_dir\"}]}\n```\nY luego:\n```json\n{\"type\":\"final\",\"text\":\"x\"}\n```",
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if turn.Type != protocol.TurnToolCalls || len(turn.Calls) != 1 {
					t.Fatalf("turno inesperado: %+v", turn)
				}
			},
		},
		{name: "JSON parcial (streaming cortado)", in: "Leo el archivo:\n```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"read_f", want: protocol.CodeIncompleteJSON},
		{name: "bloque completo seguido de uno cortado", in: manyCalls(1) + ` y {"type":"tool_calls","ca`, want: protocol.CodeIncompleteJSON},
		{name: "herramienta no registrada dentro de cerca", in: "```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"rm\"}]}\n```", want: protocol.CodeUnknownTool},
		{name: "argumentos inválidos dentro de texto", in: `Llamo: {"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":5}}]}`, want: protocol.CodeInvalidArgs, msgPart: "args.path: expected string, got number"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			turn, err := protocol.ParseText(tc.in, cat)
			assertResult(t, turn, err, tc.want, tc.msgPart, tc.check)
		})
	}
}

func TestValidateNativeTurn(t *testing.T) {
	// Un adaptador de function calling construye el turno directamente.
	cat := testCatalog(t)
	turn := protocol.ModelTurn{Type: protocol.TurnToolCalls, Calls: []protocol.ToolCall{{Tool: "list_dir", Args: json.RawMessage("null")}}}
	if err := protocol.Validate(turn, cat); err != nil {
		t.Fatal(err)
	}
	if string(turn.Calls[0].Args) != "{}" {
		t.Fatalf("args = %s, want {}", turn.Calls[0].Args)
	}
}

func TestFeedback(t *testing.T) {
	_, err := protocol.Parse([]byte(`{"type":"x"}`), testCatalog(t))
	ce, ok := protocol.AsContractError(err)
	if !ok {
		t.Fatalf("err = %v, want ContractError", err)
	}
	fb := ce.Feedback()
	for _, part := range []string{`unknown type "x"`, `"type":"tool_calls"`, "```json", "final answer"} {
		if !strings.Contains(fb, part) {
			t.Errorf("feedback %q no contiene %q", fb, part)
		}
	}
	if len(fb) > 400 {
		t.Errorf("feedback demasiado largo: %d bytes", len(fb))
	}
}

func assertResult(t *testing.T, turn protocol.ModelTurn, err error, want protocol.Code, msgPart string, check func(*testing.T, protocol.ModelTurn)) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if check != nil {
			check(t, turn)
		}
		return
	}
	ce, ok := protocol.AsContractError(err)
	if !ok {
		t.Fatalf("err = %v, want ContractError %s", err, want)
	}
	if ce.Code != want {
		t.Fatalf("code = %s (%s), want %s", ce.Code, ce.Message, want)
	}
	if msgPart != "" && !strings.Contains(ce.Message, msgPart) {
		t.Fatalf("mensaje %q no contiene %q", ce.Message, msgPart)
	}
}

func manyCalls(n int) string {
	calls := make([]string, n)
	for i := range calls {
		calls[i] = `{"tool":"list_dir"}`
	}
	return `{"type":"tool_calls","calls":[` + strings.Join(calls, ",") + `]}`
}
