package protocol_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// v4Catalog añade a testCatalog una herramienta con la forma de apply_patch
// (content y edits[].old_text/new_text) para probar los bloques con nombre.
func v4Catalog(t *testing.T) *tools.Registry {
	t.Helper()
	reg := testCatalog(t)
	err := reg.Register(tools.Definition{
		Name: "write",
		Params: &tools.Schema{Type: "object", Required: []string{"path"}, Properties: map[string]*tools.Schema{
			"path":    {Type: "string"},
			"content": {Type: "string"},
			"edits": {Type: "array", Items: &tools.Schema{Type: "object", Required: []string{"old_text", "new_text"}, Properties: map[string]*tools.Schema{
				"old_text": {Type: "string"},
				"new_text": {Type: "string"},
			}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// richFinal tiene todo lo que en una cadena JSON habría que escapar.
const richFinal = "Listo. Cambié `config.json` y \"main.go\".\n\n" +
	"| Archivo | Cambio |\n|---|---|\n| a\\b.txt | ruta con \\ y \\n literal |\n\n" +
	"```go\nfmt.Println(\"hola\\n\") // {\"type\":\"tool_calls\",\"calls\":[]}\n```\n\n" +
	"~~~\ncerca de tres tildes\n~~~\n\nFin con comillas 'simples' y \"dobles\"."

// TASK-091: en el protocolo v4 la respuesta final es prosa. Cualquier
// respuesta que no traiga un objeto de llamadas cierra el ciclo, con su texto
// tal cual (Markdown, tablas, cercas y todo).
func TestV4Final(t *testing.T) {
	cat := testCatalog(t)
	tests := []struct{ name, in, text string }{
		{"prosa con Markdown y cercas", richFinal, richFinal},
		{"una línea", "Listo: creé notes.txt.", "Listo: creé notes.txt."},
		{"se recortan los espacios de los extremos", "\n\nHecho.\n\n", "Hecho."},
		{"un bloque de código suelto es la respuesta", "```\nx = 1\n```", "```\nx = 1\n```"},
		{"un bloque con nombre sin llamadas no es un bloque de protocolo", "Esto es todo:\n~~~~\n@b1\nhola\n~~~~", "Esto es todo:\n~~~~\n@b1\nhola\n~~~~"},
		{"un objeto JSON que no es una llamada", "El resultado fue `{\"ok\": true}`.", "El resultado fue `{\"ok\": true}`."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			turn, err := protocol.ParseText(tc.in, cat)
			if err != nil {
				t.Fatalf("error: %v", err)
			}
			if turn.Type != protocol.TurnFinal || turn.Text != tc.text {
				t.Fatalf("turno = %s\ntexto:\n%q\nwant:\n%q", turn.Type, turn.Text, tc.text)
			}
		})
	}
	// Una respuesta vacía no cierra el ciclo.
	if _, err := protocol.ParseText("   \n\n", cat); err == nil {
		t.Fatal("una respuesta vacía se tomó por respuesta final")
	}
}

func TestV4ToolCalls(t *testing.T) {
	cat := v4Catalog(t)
	tests := []struct {
		name    string
		in      string
		want    protocol.Code
		msgPart string
		check   func(t *testing.T, turn protocol.ModelTurn)
	}{
		{
			name: "dos objetos tool_calls se unen en orden",
			in: "Primero:\n```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"list_dir\"},{\"tool\":\"read_file\",\"args\":{\"path\":\"a\"}}]}\n```\n" +
				"Y también:\n```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"read_file\",\"args\":{\"path\":\"b\"}}]}\n```",
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if got := toolsOf(turn); got != "list_dir,read_file:a,read_file:b" {
					t.Fatalf("llamadas = %s", got)
				}
			},
		},
		{name: "la unión respeta el máximo de llamadas", in: manyCalls(10) + "\n" + manyCalls(protocol.MaxCallsPerTurn-9), want: protocol.CodeTooManyCalls},
		{name: "un objeto cortado tras uno completo se rechaza", in: manyCalls(1) + "\n```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"read_f", want: protocol.CodeIncompleteJSON},
		{name: "un objeto cortado tras prosa se rechaza", in: "Ya casi.\n{\"type\":\"tool_calls\",\"calls\":[", want: protocol.CodeIncompleteJSON},
		{
			name: "la prosa alrededor de las llamadas no cierra el ciclo",
			in:   "Voy a mirar el archivo.\n" + manyCalls(1) + "\nY luego sigo.",
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if turn.Type != protocol.TurnToolCalls || turn.Text != "" {
					t.Fatalf("turno = %+v", turn)
				}
			},
		},
		{
			name: "un JSON de ejemplo en una cerca con lenguaje no es una llamada",
			in:   "El formato es:\n```text\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"rm\"}]}\n```",
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if turn.Type != protocol.TurnFinal || !strings.Contains(turn.Text, `"tool":"rm"`) {
					t.Fatalf("turno = %+v", turn)
				}
			},
		},
		{
			name: "salto de línea sin escapar dentro de una cadena",
			in:   "```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"write\",\"args\":{\"path\":\"a.txt\",\"content\":\"línea 1\nlínea 2\n\"}}]}\n```",
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if got := argString(t, turn, 0, "content"); got != "línea 1\nlínea 2\n" {
					t.Fatalf("content = %q", got)
				}
			},
		},
		{name: "coma final", in: `{"type":"tool_calls","calls":[{"tool":"list_dir","args":{"path":"."},},],}`},
		{
			name: "barra invertida que no es un escape",
			in:   `{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"C:\Users\ana\datos.txt"}}]}`,
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if got := argString(t, turn, 0, "path"); got != `C:\Users\ana\datos.txt` {
					t.Fatalf("path = %q", got)
				}
			},
		},
		{name: "cerca sin cerrar con el objeto completo", in: "```json\n" + manyCalls(1) + "\n"},
		// Un objeto que quiso ser una llamada no se toma por respuesta final:
		// cerraría el ciclo sin hacer nada (TASK-091).
		{name: "una llamada suelta, sin envoltorio", in: "```json\n{\"tool\":\"list_dir\"}\n```", want: protocol.CodeUnknownType, msgPart: `"type":"tool_calls"`},
		{name: "varias llamadas sueltas", in: "```json\n{\"tool\":\"list_dir\"} {\"tool\":\"read_file\"}\n```", want: protocol.CodeUnknownType},
		{name: "calls sin type", in: `{"calls":[{"tool":"list_dir"}]}`, want: protocol.CodeUnknownType},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			turn, err := protocol.ParseText(tc.in, cat)
			assertResult(t, turn, err, tc.want, tc.msgPart, tc.check)
		})
	}
}

func TestV4NamedBlocks(t *testing.T) {
	cat := v4Catalog(t)
	// Un archivo con todo lo que rompería una cadena JSON a mano: comillas,
	// barras, \n literales, cercas, tabuladores, líneas vacías seguidas y
	// una primera línea que empieza con @.
	var file strings.Builder
	file.WriteString("@charset \"utf-8\";\n")
	for i := 1; i < 300; i++ {
		switch i % 6 {
		case 0:
			fmt.Fprintf(&file, "fmt.Printf(\"línea %%d\\n\", %d) // \"comillas\" y \\n literal\n", i)
		case 1:
			file.WriteString("```\n")
		case 2:
			file.WriteString("\tpath := `C:\\Users\\x` + '\\'' // {\"type\":\"final\"}\n")
		case 3:
			file.WriteString("\n\n")
		case 4:
			file.WriteString("~~~ no cierra: tiene menos tildes\n")
		default:
			fmt.Fprintf(&file, "línea %d con ñ, tildes y emoji 🙂\n", i)
		}
	}
	content := file.String()
	in := "Creo el archivo.\n```json\n" +
		`{"type":"tool_calls","calls":[{"tool":"write","args":{"path":"big.txt","content_block":"b1"}},` +
		`{"tool":"write","args":{"path":"x.go","edits":[{"old_text_block":"old","new_text_block":"new"},{"old_text":"a","new_text":"b"}]}}]}` +
		"\n```\n~~~~\n@b1\n" + content + "~~~~\n\n~~~~\n@old\nfunc a() {\n\treturn \"x\"\n}\n~~~~\n~~~~\n@new\nfunc a() {\n\treturn \"y\"\n}\n~~~~\n"
	turn, err := protocol.ParseText(in, cat)
	if err != nil {
		t.Fatal(err)
	}
	if got := argString(t, turn, 0, "content"); got != content {
		t.Fatalf("el contenido no llegó idéntico (%d bytes, want %d)", len(got), len(content))
	}
	if n := strings.Count(content, "\n"); n < 300 {
		t.Fatalf("el archivo de prueba tiene %d líneas", n)
	}
	var a struct {
		Edits []map[string]string `json:"edits"`
	}
	if err := json.Unmarshal(turn.Calls[1].Args, &a); err != nil {
		t.Fatal(err)
	}
	if len(a.Edits) != 2 || a.Edits[0]["old_text"] != "func a() {\n\treturn \"x\"\n}" || a.Edits[0]["new_text"] != "func a() {\n\treturn \"y\"\n}" ||
		a.Edits[0]["old_text_block"] != "" || a.Edits[1]["old_text"] != "a" {
		t.Fatalf("edits = %q", a.Edits)
	}

	bad := []struct {
		name, in string
		want     protocol.Code
		msgPart  string
	}{
		{"bloque que no existe", `{"type":"tool_calls","calls":[{"tool":"write","args":{"path":"a","content_block":"b9"}}]}`, protocol.CodeInvalidArgs, `no block named "b9"`},
		{"bloque sin cerrar", `{"type":"tool_calls","calls":[{"tool":"write","args":{"path":"a","content_block":"b1"}}]}` + "\n~~~~\n@b1\nmedio archivo", protocol.CodeUnclosedBlock, "nothing was run"},
		{"dos bloques con el mismo nombre", `{"type":"tool_calls","calls":[{"tool":"write","args":{"path":"a","content_block":"b1"}}]}` + "\n~~~~\n@b1\nx\n~~~~\n~~~~\n@b1\ny\n~~~~", protocol.CodeDuplicateBlock, "2 blocks named @b1"},
		{"campo y bloque a la vez", `{"type":"tool_calls","calls":[{"tool":"write","args":{"path":"a","content":"x","content_block":"b1"}}]}` + "\n~~~~\n@b1\ny\n~~~~", protocol.CodeInvalidArgs, "not both"},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			turn, err := protocol.ParseText(tc.in, cat)
			assertResult(t, turn, err, tc.want, tc.msgPart, nil)
		})
	}

	// Un bloque sin uso, aunque esté sin cerrar después de las llamadas, no
	// estorba: nadie lo escribe.
	if _, err := protocol.ParseText(manyCalls(1)+"\n~~~~\n@b2\nsobra", cat); err != nil {
		t.Fatalf("bloque sin uso: %v", err)
	}
}

func toolsOf(turn protocol.ModelTurn) string {
	var out []string
	for _, c := range turn.Calls {
		var a struct {
			Path string `json:"path"`
		}
		_ = json.Unmarshal(c.Args, &a)
		if a.Path != "" {
			out = append(out, c.Tool+":"+a.Path)
		} else {
			out = append(out, c.Tool)
		}
	}
	return strings.Join(out, ",")
}

func argString(t *testing.T, turn protocol.ModelTurn, i int, key string) string {
	t.Helper()
	var a map[string]any
	if err := json.Unmarshal(turn.Calls[i].Args, &a); err != nil {
		t.Fatal(err)
	}
	s, _ := a[key].(string)
	return s
}
