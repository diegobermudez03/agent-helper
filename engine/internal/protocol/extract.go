package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// jsonScan es lo que hay de JSON en un texto del modelo.
type jsonScan struct {
	objects    [][]byte // objetos válidos (reparados si hizo falta), en orden
	incomplete bool     // un objeto sin cerrar (respuesta cortada)
	malformed  bool     // un bloque que empieza como JSON pero no lo es
}

// scanJSON busca los objetos JSON de primer nivel de un texto. Tolera texto
// alrededor y cercas de Markdown (```json ... ```), que son texto para el
// escáner. Un bloque balanceado que empieza como JSON ({") y no es válido
// pasa por repairJSON; si sigue sin ser válido, cuenta como mal formado.
// Otras llaves sueltas en la prosa se ignoran.
func scanJSON(text string) jsonScan {
	src := []byte(text)
	var (
		s        jsonScan
		depth    int
		start    int
		inString bool
		escaped  bool
	)
	for i, b := range src {
		if depth == 0 {
			if b == '{' {
				depth, start, inString, escaped = 1, i, false, false
			}
			continue
		}
		if inString {
			switch {
			case escaped:
				escaped = false
			case b == '\\':
				escaped = true
			case b == '"':
				inString = false
			}
			continue
		}
		switch b {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				block := src[start : i+1]
				switch {
				case json.Valid(block):
					s.objects = append(s.objects, block)
				case looksLikeJSON(block):
					if fixed, ok := repairJSON(block); ok {
						s.objects = append(s.objects, fixed)
					} else {
						s.malformed = true
					}
				}
			}
		}
	}
	s.incomplete = depth > 0 && looksLikeJSON(src[start:])
	return s
}

// ExtractJSON busca el único objeto JSON de un texto del modelo (ver
// scanJSON). Reglas:
//
//   - Un objeto sin cerrar (streaming cortado) es incomplete_json, aunque haya
//     otro objeto completo antes: los fragmentos nunca se ejecutan.
//   - Más de un objeto JSON válido es multiple_json.
//   - Un bloque que empieza como JSON y no es válido ni reparable es
//     invalid_json.
//   - Sin objetos: no_json.
func ExtractJSON(text string) ([]byte, error) {
	s := scanJSON(text)
	switch {
	case s.incomplete:
		return nil, errIncomplete()
	case len(s.objects) > 1:
		return nil, contractErr(CodeMultipleJSON, "reply contains %d JSON objects; send exactly one", len(s.objects))
	case len(s.objects) == 1:
		return s.objects[0], nil
	case s.malformed:
		return nil, errMalformed()
	default:
		return nil, contractErr(CodeNoJSON, "reply contains no JSON object")
	}
}

func errIncomplete() *ContractError {
	return contractErr(CodeIncompleteJSON, "JSON is incomplete (the reply was cut off)")
}

func errMalformed() *ContractError {
	return contractErr(CodeInvalidJSON, "reply contains a JSON object that is not valid JSON")
}

// repairJSON arregla los errores de JSON que los modelos cometen al escribir
// a mano y cuya intención no es ambigua:
//
//   - saltos de línea, tabuladores y otros caracteres de control sin escapar
//     dentro de una cadena;
//   - una barra invertida que no forma un escape válido (C:\Users, \d en una
//     expresión regular): era una barra literal;
//   - una coma justo antes de } o ].
//
// No toca comillas sin escapar ni claves sin comillas: ahí no se sabe qué
// quiso decir el modelo. ok = false si no hubo nada que arreglar o el
// resultado sigue sin ser JSON válido.
func repairJSON(b []byte) ([]byte, bool) {
	var out bytes.Buffer
	out.Grow(len(b) + 16)
	inString, changed := false, false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if inString {
			switch {
			case c == '\\':
				if i+1 < len(b) && validEscape(b[i+1:]) {
					out.WriteByte(c)
					out.WriteByte(b[i+1])
					i++
				} else {
					out.WriteString(`\\`)
					changed = true
				}
			case c == '"':
				inString = false
				out.WriteByte(c)
			case c == '\n':
				out.WriteString(`\n`)
				changed = true
			case c == '\r':
				out.WriteString(`\r`)
				changed = true
			case c == '\t':
				out.WriteString(`\t`)
				changed = true
			case c < 0x20:
				fmt.Fprintf(&out, `\u%04x`, c)
				changed = true
			default:
				out.WriteByte(c)
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case ',':
			j := i + 1
			for j < len(b) && (b[j] == ' ' || b[j] == '\t' || b[j] == '\n' || b[j] == '\r') {
				j++
			}
			if j < len(b) && (b[j] == '}' || b[j] == ']') {
				changed = true
				continue
			}
		}
		out.WriteByte(c)
	}
	if !changed || !json.Valid(out.Bytes()) {
		return nil, false
	}
	return out.Bytes(), true
}

// validEscape: lo que sigue a una barra invertida forma un escape de JSON.
func validEscape(rest []byte) bool {
	switch rest[0] {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		return true
	case 'u':
		if len(rest) < 5 {
			return false
		}
		for _, h := range rest[1:5] {
			if !(h >= '0' && h <= '9' || h >= 'a' && h <= 'f' || h >= 'A' && h <= 'F') {
				return false
			}
		}
		return true
	}
	return false
}

// looksLikeJSON: tras '{' viene una clave entre comillas o el objeto vacío.
func looksLikeJSON(block []byte) bool {
	rest := bytes.TrimLeft(block[1:], " \t\r\n")
	return len(rest) == 0 || rest[0] == '"' || rest[0] == '}'
}

// classifyInvalid explica por qué un texto no es JSON válido: cortado (el
// decodificador llega al final esperando más), varios valores seguidos, o mal
// formado.
func classifyInvalid(b []byte) *ContractError {
	dec := json.NewDecoder(bytes.NewReader(b))
	var first, second any
	if err := dec.Decode(&first); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return errIncomplete()
		}
		return contractErr(CodeInvalidJSON, "reply is not valid JSON")
	}
	if err := dec.Decode(&second); err == nil {
		return contractErr(CodeMultipleJSON, "reply contains more than one JSON value; send exactly one")
	}
	return contractErr(CodeInvalidJSON, "unexpected data after the JSON object")
}
