package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ParseText lee la respuesta de un modelo que escribe texto (chat web,
// modelos locales). Acepta el protocolo v3 y el v2 (TASK-049, ADR-0018):
//
//   - Llamadas: uno o varios objetos {"type":"tool_calls",…} (en bloques
//     ```json o con texto alrededor). Varios se unen en orden. Un campo
//     "<campo>_block":"<nombre>" de los argumentos toma el texto del bloque
//     @<nombre> de la misma respuesta.
//   - Respuesta final: el bloque @final, con un bloque @memory opcional; o el
//     objeto {"type":"final",…} del protocolo v2.
//   - Una respuesta con llamadas y además una respuesta final cuenta como
//     llamadas: la final llegará después, con los resultados a la vista.
//
// Lo que no gasta un mensaje en una corrección: texto alrededor, varios
// objetos de llamadas, los errores de JSON que repairJSON arregla y un bloque
// @final sin cerrar al final de la respuesta. Lo que sí: un objeto cortado
// (los fragmentos nunca se ejecutan) y un bloque con nombre sin cerrar (sería
// escribir un archivo a medias).
func ParseText(text string, cat Catalog) (ModelTurn, error) {
	turn, err := parseText(text, cat)
	if err != nil {
		return turn, err
	}
	turn.Title = titleOf(text)
	return turn, nil
}

func parseText(text string, cat Catalog) (ModelTurn, error) {
	if len(text) > MaxTurnBytes {
		return ModelTurn{}, contractErr(CodeTooLarge, "reply is larger than %d bytes", MaxTurnBytes)
	}
	blocks, rest := scanBlocks(text)
	set := collectBlocks(blocks)
	scan := scanJSON(rest)
	if scan.incomplete {
		return ModelTurn{}, errIncomplete()
	}

	var calls, finals, others [][]byte
	for _, obj := range scan.objects {
		var head struct {
			Type TurnType `json:"type"`
		}
		_ = json.Unmarshal(obj, &head)
		switch head.Type {
		case TurnToolCalls:
			calls = append(calls, obj)
		case TurnFinal:
			finals = append(finals, obj)
		default:
			others = append(others, obj)
		}
	}

	switch {
	case len(calls) > 0:
		turn := ModelTurn{Type: TurnToolCalls}
		for _, obj := range calls {
			t, err := decodeTurn(obj)
			if err != nil {
				return ModelTurn{}, err
			}
			turn.Calls = append(turn.Calls, t.Calls...)
			if turn.Text == "" {
				turn.Text = t.Text
			}
			if turn.Memory == nil {
				turn.Memory = t.Memory
			}
		}
		missing, err := resolveBlocks(turn.Calls, set.named)
		if err != nil {
			return ModelTurn{}, err
		}
		if err := Validate(turn, cat); err != nil {
			if ce, ok := AsContractError(err); ok && ce.Code == CodeInvalidArgs && len(missing) > 0 {
				ce.Message += fmt.Sprintf("; this reply has no block named %q (a block starts with the line @%s)", missing[0], missing[0])
			}
			return ModelTurn{}, err
		}
		return turn, nil

	case set.final != nil:
		turn := ModelTurn{Type: TurnFinal, Text: trimBlock(set.final.content)}
		if set.memory != nil {
			m := trimBlock(set.memory.content)
			turn.Memory = &m
		}
		if err := Validate(turn, cat); err != nil {
			return ModelTurn{}, err
		}
		return turn, nil

	case len(finals) > 1:
		return ModelTurn{}, contractErr(CodeMultipleJSON, "reply contains %d final answers; send exactly one", len(finals))

	case len(finals) == 1:
		turn, err := Parse(finals[0], cat)
		if err != nil {
			return ModelTurn{}, err
		}
		if turn.Memory == nil && set.memory != nil {
			m := trimBlock(set.memory.content)
			turn.Memory = &m
			if err := Validate(turn, cat); err != nil {
				return ModelTurn{}, err
			}
		}
		return turn, nil

	case bareFinal(rest) != nil:
		// La respuesta final sin cercas (TASK-058): ChatGPT muestra a veces
		// el bloque ~~~~ como texto normal y la extensión lee solo la línea
		// @final. No se corrige: costaría un mensaje y la IA repite lo mismo.
		final, memory := bareSections(rest)
		turn := ModelTurn{Type: TurnFinal, Text: *final, Memory: memory}
		if turn.Memory == nil && set.memory != nil {
			m := trimBlock(set.memory.content)
			turn.Memory = &m
		}
		if err := Validate(turn, cat); err != nil {
			return ModelTurn{}, err
		}
		return turn, nil

	case set.memory != nil:
		return ModelTurn{}, contractErr(CodeNoFinal, "the reply has a @memory block but no @final block; the memory goes with the final answer")

	case len(others) == 1:
		// Un objeto que no es un turno: Parse explica qué le falta.
		return Parse(others[0], cat)

	case len(others) > 1:
		return ModelTurn{}, contractErr(CodeMultipleJSON, "reply contains %d JSON objects and none is a turn", len(others))

	case scan.malformed:
		return ModelTurn{}, errMalformed()
	}
	return ModelTurn{}, contractErr(CodeNoJSON, "reply contains no tool calls (a JSON object in a ```json block) and no final answer (a block whose first line is @final)")
}

// decodeTurn decodifica un objeto de turno estricto, sin validarlo.
func decodeTurn(obj []byte) (ModelTurn, error) {
	dec := json.NewDecoder(bytes.NewReader(obj))
	dec.DisallowUnknownFields()
	var turn ModelTurn
	if err := dec.Decode(&turn); err != nil {
		return ModelTurn{}, decodeErr(err)
	}
	return turn, nil
}

// MemoryOnly devuelve la memoria de una respuesta que solo trae un bloque
// @memory: la que pide el recordatorio de memoria (ADR-0026), que conserva la
// respuesta final anterior.
func MemoryOnly(text string) (string, bool) {
	blocks, rest := scanBlocks(text)
	set := collectBlocks(blocks)
	if set.memory == nil && set.final == nil && bareFinal(rest) == nil {
		// @memory sin cercas, como la respuesta final (bareSections).
		if _, mem := bareSections(rest); mem != nil {
			return *mem, true
		}
	}
	if set.memory == nil || set.final != nil {
		return "", false
	}
	for _, obj := range scanJSON(rest).objects {
		var head struct {
			Type TurnType `json:"type"`
		}
		if json.Unmarshal(obj, &head) == nil && (head.Type == TurnToolCalls || head.Type == TurnFinal) {
			return "", false
		}
	}
	return trimBlock(set.memory.content), true
}

// blockSuffix marca un argumento que toma su texto de un bloque.
const blockSuffix = "_block"

// keepsNewline: campos cuyo texto conserva el salto de línea con el que
// termina el bloque. El contenido de un archivo nuevo termina en salto de
// línea, como todo archivo de texto; old_text y new_text no, para que un
// bloque y una cadena JSON en la misma edición se comporten igual.
var keepsNewline = map[string]bool{"content": true}

// resolveBlocks cambia en los argumentos de cada llamada cada campo
// "<campo>_block":"<nombre>" por "<campo>": el texto del bloque @<nombre>,
// tal cual. Recorre objetos y listas (edits[].old_text_block). Un campo cuyo
// nombre de bloque no existe en la respuesta se deja como está: puede ser un
// argumento real de una herramienta externa (MCP); si no lo es, la
// validación de los argumentos lo rechaza y missing nombra el bloque que
// falta para el mensaje a la IA.
func resolveBlocks(calls []ToolCall, named map[string][]block) (missing []string, err error) {
	if len(named) == 0 && !hasBlockRef(calls) {
		return nil, nil
	}
	for i := range calls {
		c := &calls[i]
		if !bytes.Contains(c.Args, []byte(blockSuffix+`"`)) {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(c.Args))
		dec.UseNumber()
		var args any
		if dec.Decode(&args) != nil {
			continue // Validate lo explica
		}
		changed, err := resolveValue(args, named, &missing, fmt.Sprintf("calls[%d] %s", i, c.Tool))
		if err != nil {
			return nil, err
		}
		if changed {
			b, err := json.Marshal(args)
			if err != nil {
				return nil, contractErr(CodeInvalidArgs, "calls[%d] %s: %v", i, c.Tool, err)
			}
			c.Args = b
		}
	}
	return missing, nil
}

func hasBlockRef(calls []ToolCall) bool {
	for _, c := range calls {
		if bytes.Contains(c.Args, []byte(blockSuffix+`"`)) {
			return true
		}
	}
	return false
}

func resolveValue(v any, named map[string][]block, missing *[]string, where string) (bool, error) {
	changed := false
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			field, ok := strings.CutSuffix(k, blockSuffix)
			name, isString := t[k].(string)
			if !ok || field == "" || !isString {
				c, err := resolveValue(t[k], named, missing, where)
				if err != nil {
					return false, err
				}
				changed = changed || c
				continue
			}
			bs := named[name]
			switch {
			case len(bs) == 0:
				*missing = append(*missing, name)
				continue
			case len(bs) > 1:
				return false, contractErr(CodeDuplicateBlock, "%s: there are %d blocks named @%s; give each block its own name", where, len(bs), name)
			case !bs[0].closed:
				return false, contractErr(CodeUnclosedBlock, "%s: block @%s is not closed (the reply was cut off?); nothing was run. Close each block with a line of four tildes", where, name)
			}
			if _, dup := t[field]; dup {
				return false, contractErr(CodeInvalidArgs, "%s: send either %q or %q, not both", where, field, k)
			}
			text := bs[0].content
			if !keepsNewline[field] {
				text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r")
			}
			t[field] = text
			delete(t, k)
			changed = true
		}
	case []any:
		for _, e := range t {
			c, err := resolveValue(e, named, missing, where)
			if err != nil {
				return false, err
			}
			changed = changed || c
		}
	}
	return changed, nil
}

// bareFinal devuelve el texto de una respuesta final escrita sin cercas: una
// línea "@final" fuera de los bloques de código y lo que la sigue (sin la
// parte @memory). nil si no hay esa línea o no trae texto.
func bareFinal(text string) *string {
	final, _ := bareSections(text)
	return final
}

// bareSections lee "@final" y "@memory" escritos como líneas sueltas, fuera
// de los bloques de código (TASK-058). Recibe el texto sin los bloques con
// etiqueta (rest de scanBlocks): un @memory en bloque lo pone quien llama. Lo que va antes de @final se
// descarta, como la prosa alrededor de un bloque. Los bloques de código de
// dentro (``` o ~~~, como los entrega la extensión) se conservan enteros y
// un @final dentro de uno no cuenta. final es nil si no hay
// una línea @final con texto detrás; memory, si no hay línea @memory.
func bareSections(text string) (final, memory *string) {
	var cur *[]string
	var fin, mem []string
	sawFinal, sawMemory := false, false
	fence := ""
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			}
			if cur != nil {
				*cur = append(*cur, line)
			}
			continue
		}
		switch strings.ToLower(t) {
		case "@final":
			if !sawFinal {
				sawFinal, cur = true, &fin
				continue
			}
		case "@memory":
			if !sawMemory {
				sawMemory, cur = true, &mem
				continue
			}
		case "@title":
			// El nombre del chat (TASK-069) corta la sección anterior; su
			// texto no es de la respuesta ni de la memoria.
			cur = nil
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
		}
		if cur != nil {
			*cur = append(*cur, line)
		}
	}
	if f := trimBlock(strings.Join(fin, "\n")); sawFinal && f != "" {
		final = &f
	}
	if sawMemory {
		m := trimBlock(strings.Join(mem, "\n"))
		memory = &m
	}
	return final, memory
}

// MaxTitleChars es el tope del nombre de un chat que propone la IA.
const MaxTitleChars = 60

// titleOf devuelve el nombre del chat que la IA propuso con @title (TASK-069,
// ADR-0043): un bloque con esa etiqueta, o la etiqueta suelta con el nombre en
// la línea siguiente (como @final, TASK-058). "" si no hay o queda vacío tras
// limpiarlo.
func titleOf(text string) string {
	blocks, rest := scanBlocks(text)
	if set := collectBlocks(blocks); set.title != nil {
		return CleanTitle(set.title.content)
	}
	lines := strings.Split(strings.ReplaceAll(rest, "\r\n", "\n"), "\n")
	fence := ""
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
			continue
		}
		if strings.ToLower(t) != "@title" {
			continue
		}
		for _, next := range lines[i+1:] {
			if strings.TrimSpace(next) == "" {
				continue
			}
			if strings.HasPrefix(strings.TrimSpace(next), "@") {
				return "" // otra etiqueta: @title vacío
			}
			return CleanTitle(next)
		}
		return ""
	}
	return ""
}

// CleanTitle deja un nombre de chat como una línea de texto plano de hasta
// MaxTitleChars caracteres: la primera línea no vacía, sin marcas de Markdown
// ni comillas alrededor ni etiquetas. "" si no queda nada.
func CleanTitle(s string) string {
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") || strings.HasPrefix(t, "@") {
			continue
		}
		t = strings.Trim(t, "#*_>`~\"'“”‘’ \t-")
		t = strings.Join(strings.Fields(t), " ")
		if t == "" {
			continue
		}
		if r := []rune(t); len(r) > MaxTitleChars {
			t = strings.TrimSpace(string(r[:MaxTitleChars]))
		}
		return t
	}
	return ""
}
