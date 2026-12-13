package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ParseText lee la respuesta de un modelo que escribe texto (el chat del
// usuario, modelos locales). El protocolo v4 (ADR-0053, TASK-091) tiene dos
// formas y no una etiqueta para cada una:
//
//   - Llamadas: uno o varios objetos {"type":"tool_calls",…} (en bloques
//     ```json o con texto alrededor). Varios se unen en orden. Un campo
//     "<campo>_block":"<nombre>" de los argumentos toma el texto del bloque
//     @<nombre> de la misma respuesta.
//   - Cualquier otra cosa es la respuesta final y cierra el ciclo: el texto
//     entero, tal cual.
//
// Lo único que gasta un mensaje en una corrección es lo que no se puede leer
// como ninguna de las dos: un objeto de llamadas cortado a medias (los
// fragmentos nunca se ejecutan), una herramienta que no existe o unos
// argumentos inválidos. Una respuesta vacía tampoco cierra el ciclo.
func ParseText(text string, cat Catalog) (ModelTurn, error) {
	if len(text) > MaxTurnBytes {
		return ModelTurn{}, contractErr(CodeTooLarge, "reply is larger than %d bytes", MaxTurnBytes)
	}
	blocks, rest := scanBlocks(text)
	named := collectNamed(blocks)
	scan := scanJSON(rest)

	var calls [][]byte
	attempt := false // un objeto que quiso ser una llamada y no lo es
	for _, obj := range scan.objects {
		var head struct {
			Type  TurnType        `json:"type"`
			Calls json.RawMessage `json:"calls"`
			Tool  json.RawMessage `json:"tool"`
		}
		if json.Unmarshal(obj, &head) != nil {
			continue
		}
		switch {
		case head.Type == TurnToolCalls:
			calls = append(calls, obj)
		case head.Calls != nil || head.Tool != nil:
			attempt = true
		}
	}
	// Una respuesta cortada en mitad de un objeto de llamadas no es prosa:
	// ejecutarla a medias o darla por respuesta final sería peor que pedir
	// que la repita.
	if scan.incomplete && strings.Contains(rest, `"tool_calls"`) {
		return ModelTurn{}, errIncomplete()
	}
	if len(calls) == 0 {
		// Tolerancia: una respuesta que es exactamente un objeto
		// {"type":"final","text":…} y nada más. No está en las
		// instrucciones, pero los modelos locales y los guiones la escriben,
		// y mostrarle al usuario el JSON crudo sería peor. Dentro de prosa,
		// ese mismo objeto es parte de la respuesta final.
		if obj := soleObject(rest, scan.objects); obj != nil {
			var head struct {
				Type TurnType `json:"type"`
			}
			if json.Unmarshal(obj, &head) == nil && head.Type == TurnFinal {
				return Parse(obj, cat)
			}
		}
		// Un objeto con "calls" o "tool" y sin "type":"tool_calls" quiso ser
		// una llamada: darlo por respuesta final cerraría el ciclo sin hacer
		// nada. Cuesta un mensaje, pero el silencio costaría la tarea. Un
		// ejemplo del protocolo dentro de la respuesta final no cae aquí si
		// va en una cerca con lenguaje (scanBlocks la quita).
		if attempt {
			return ModelTurn{}, contractErr(CodeUnknownType, `a reply with tool calls needs "type":"tool_calls" and a "calls" list: {"type":"tool_calls","calls":[{"tool":"<name>","args":{…}}]}`)
		}
		turn := ModelTurn{Type: TurnFinal, Text: strings.TrimSpace(text)}
		if err := Validate(turn, cat); err != nil {
			return ModelTurn{}, err
		}
		return turn, nil
	}

	turn := ModelTurn{Type: TurnToolCalls}
	for _, obj := range calls {
		t, err := decodeTurn(obj)
		if err != nil {
			return ModelTurn{}, err
		}
		turn.Calls = append(turn.Calls, t.Calls...)
	}
	missing, err := resolveBlocks(turn.Calls, named)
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
}

// soleObject devuelve el único objeto JSON del texto si la respuesta no trae
// nada más: solo espacios y, como mucho, las cercas de un bloque de código.
// nil si hay otra cosa.
func soleObject(rest string, objects [][]byte) []byte {
	if len(objects) != 1 {
		return nil
	}
	obj := string(objects[0])
	i := strings.Index(rest, obj)
	if i < 0 {
		return nil
	}
	for _, line := range strings.Split(rest[:i]+"\n"+rest[i+len(obj):], "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			continue
		}
		return nil
	}
	return objects[0]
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
