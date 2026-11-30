package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// ExtractJSON busca el único objeto JSON de un texto del modelo. Tolera texto
// alrededor y cercas de Markdown (```json ... ```), que son texto para el
// escáner. Reglas:
//
//   - Un objeto sin cerrar (streaming cortado) es incomplete_json, aunque haya
//     otro objeto completo antes: los fragmentos nunca se ejecutan.
//   - Más de un objeto JSON válido es multiple_json.
//   - Un bloque balanceado que empieza como JSON ({") pero no es válido es
//     invalid_json. Otras llaves sueltas en la prosa se ignoran.
//   - Sin objetos: no_json.
func ExtractJSON(text string) ([]byte, error) {
	src := []byte(text)
	var (
		found     [][]byte
		malformed bool
		depth     int
		start     int
		inString  bool
		escaped   bool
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
					found = append(found, block)
				case looksLikeJSON(block):
					malformed = true
				}
			}
		}
	}
	switch {
	case depth > 0 && looksLikeJSON(src[start:]):
		return nil, contractErr(CodeIncompleteJSON, "JSON is incomplete (the reply was cut off)")
	case len(found) > 1:
		return nil, contractErr(CodeMultipleJSON, "reply contains %d JSON objects; send exactly one", len(found))
	case len(found) == 1:
		return found[0], nil
	case malformed:
		return nil, contractErr(CodeInvalidJSON, "reply contains a JSON object that is not valid JSON")
	default:
		return nil, contractErr(CodeNoJSON, "reply contains no JSON object")
	}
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
			return contractErr(CodeIncompleteJSON, "JSON is incomplete (the reply was cut off)")
		}
		return contractErr(CodeInvalidJSON, "reply is not valid JSON")
	}
	if err := dec.Decode(&second); err == nil {
		return contractErr(CodeMultipleJSON, "reply contains more than one JSON value; send exactly one")
	}
	return contractErr(CodeInvalidJSON, "unexpected data after the JSON object")
}
