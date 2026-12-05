package protocol_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// v3Catalog añade a testCatalog una herramienta con la forma de apply_patch
// (content y edits[].old_text/new_text) para probar los bloques con nombre.
func v3Catalog(t *testing.T) *tools.Registry {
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

func TestV3Final(t *testing.T) {
	cat := testCatalog(t)
	tests := []struct {
		name, in, text string
		memory         *string
	}{
		{name: "bloque @final con todo sin escapar", in: "~~~~\n@final\n" + richFinal + "\n~~~~\n", text: richFinal},
		{name: "texto alrededor se ignora", in: "Aquí está mi respuesta:\n\n~~~~\n@final\n" + richFinal + "\n~~~~\n\nEspero que sirva.", text: richFinal},
		{name: "etiqueta en la cerca", in: "~~~~final\n" + richFinal + "\n~~~~", text: richFinal},
		{name: "etiqueta en la cerca y en la primera línea", in: "~~~~final\n@final\nhola\n~~~~", text: "hola"},
		{name: "cerca de cuatro acentos graves", in: "````\n@final\n" + richFinal + "\n````", text: richFinal},
		{name: "líneas vacías antes de la etiqueta", in: "~~~~\n\n@final\n\nhola\n\n~~~~", text: "hola"},
		{name: "etiqueta en mayúsculas", in: "~~~~\n@Final\nhola\n~~~~", text: "hola"},
		{
			name: "cercas ``` por fuera y por dentro (anidadas por lenguaje)",
			in:   "```\n@final\nEjemplo:\n```python\nprint(1)\n```\nY otro:\n```js\nx()\n```\nFin.\n```\n",
			text: "Ejemplo:\n```python\nprint(1)\n```\nY otro:\n```js\nx()\n```\nFin.",
		},
		{name: "con memoria", in: "~~~~\n@final\nhola\n~~~~\n~~~~\n@memory\nGoal: X\nState: Y\n~~~~", text: "hola", memory: ptr("Goal: X\nState: Y")},
		{name: "memoria vacía es sin cambios", in: "~~~~\n@final\nhola\n~~~~\n~~~~\n@memory\n~~~~", text: "hola", memory: ptr("")},
		{name: "memoria antes que el final", in: "~~~~\n@memory\nM\n~~~~\n~~~~\n@final\nhola\n~~~~", text: "hola", memory: ptr("M")},
		{name: "final sin cerrar al final de la respuesta", in: "~~~~\n@final\nhola\nadiós", text: "hola\nadiós"},
		{name: "final v2 con bloque de memoria", in: "```json\n{\"type\":\"final\",\"text\":\"hola\"}\n```\n~~~~\n@memory\nM\n~~~~", text: "hola", memory: ptr("M")},
		{name: "un bloque de css con @media no es una etiqueta reservada", in: "```css\n@media print { a { b: c } }\n```\n~~~~\n@final\nhola\n~~~~", text: "hola"},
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
			switch {
			case tc.memory == nil && turn.Memory != nil:
				t.Fatalf("memoria inesperada: %q", *turn.Memory)
			case tc.memory != nil && (turn.Memory == nil || *turn.Memory != *tc.memory):
				t.Fatalf("memoria = %v, want %q", turn.Memory, *tc.memory)
			}
		})
	}
}

func TestV3ToolCalls(t *testing.T) {
	cat := v3Catalog(t)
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
		{name: "un objeto cortado con un final en bloque se rechaza", in: "~~~~\n@final\nhola\n~~~~\n{\"type\":\"tool_calls\",\"calls\":[", want: protocol.CodeIncompleteJSON},
		{
			name: "llamadas y bloque @final cuentan como llamadas",
			in:   manyCalls(1) + "\n~~~~\n@final\nYa casi.\n~~~~\n~~~~\n@memory\nM\n~~~~",
			check: func(t *testing.T, turn protocol.ModelTurn) {
				if turn.Type != protocol.TurnToolCalls || turn.Text != "" || turn.Memory != nil {
					t.Fatalf("turno = %+v", turn)
				}
			},
		},
		{
			name: "un JSON de ejemplo dentro del final no es una llamada",
			in:   "~~~~\n@final\nEl formato es:\n```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"rm\"}]}\n```\n~~~~",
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
		{name: "comillas sin escapar no se reparan", in: `{"type":"final","text":"dijo "hola" y se fue"}`, want: protocol.CodeInvalidJSON},
		{name: "solo un bloque de memoria", in: "~~~~\n@memory\nM\n~~~~", want: protocol.CodeNoFinal},
		{name: "nada", in: "Ya terminé.", want: protocol.CodeNoJSON, msgPart: "@final"},
		{name: "un objeto que no es un turno sigue explicando qué falta", in: "```json\n{\"tool\":\"list_dir\"}\n```", want: protocol.CodeUnknownField, msgPart: `"tool"`},
		{name: "varios objetos que no son turnos", in: `{"tool":"list_dir"} {"tool":"read_file"}`, want: protocol.CodeMultipleJSON},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			turn, err := protocol.ParseText(tc.in, cat)
			assertResult(t, turn, err, tc.want, tc.msgPart, tc.check)
		})
	}
}

func TestV3NamedBlocks(t *testing.T) {
	cat := v3Catalog(t)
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

func TestMemoryOnly(t *testing.T) {
	if m, ok := protocol.MemoryOnly("Aquí va:\n~~~~\n@memory\nGoal: X\n~~~~"); !ok || m != "Goal: X" {
		t.Fatalf("MemoryOnly = %q %v", m, ok)
	}
	if m, ok := protocol.MemoryOnly("~~~~\n@memory\n~~~~"); !ok || m != "" {
		t.Fatalf("memoria vacía = %q %v", m, ok)
	}
	for _, in := range []string{"~~~~\n@final\nx\n~~~~\n~~~~\n@memory\nM\n~~~~", manyCalls(1) + "\n~~~~\n@memory\nM\n~~~~", "sin bloques"} {
		if _, ok := protocol.MemoryOnly(in); ok {
			t.Errorf("MemoryOnly(%q) aceptó", in)
		}
	}
}

func TestV3Notes(t *testing.T) {
	for in, want := range map[string]string{
		"~~~~\n@notes\nObjetivo: X\n```go\nx()\n```\n~~~~":                       "Objetivo: X\n```go\nx()\n```",
		"~~~~\n@final\nnotas en el bloque equivocado\n~~~~":                      "notas en el bloque equivocado",
		"```json\n{\"type\":\"notes\",\"text\":\"v2\"}\n```":                     "v2",
		"Notas en prosa, sin bloques.":                                           "Notas en prosa, sin bloques.",
		"```json\n{\"type\":\"notes\",\"text\":\"con salto\nsin escapar\"}\n```": "con salto\nsin escapar",
	} {
		got, ok := protocol.ParseNotes(in)
		if !ok || got != want {
			t.Errorf("ParseNotes(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}

func ptr(s string) *string { return &s }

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
