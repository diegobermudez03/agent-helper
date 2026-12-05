package protocol

import (
	"encoding/json"
	"errors"
	"strings"
)

// Notas de traspaso (ADR-0026). Cuando una conversación de un chat web llega
// a su tope a mitad de un ciclo, el motor le pide a la IA, en esa misma
// conversación, notas para la siguiente:
//
//	{"type":"notes","text":"..."}
//
// No es un turno del contrato (Validate lo rechaza): solo vale como respuesta
// a esa petición. Las notas van en el traspaso a la conversación nueva.

// TurnNotes es el tipo de la respuesta con notas de traspaso.
const TurnNotes TurnType = "notes"

// MaxNotesBytes es el tope de las notas que lleva un traspaso: viajan en un
// mensaje con tope de tamaño junto con las instrucciones y los resultados.
const MaxNotesBytes = 6 << 10

// ParseNotes lee la respuesta a la petición de notas. Acepta el bloque
// @notes del protocolo v3 (o un bloque @final, si la IA se confunde de
// etiqueta), el objeto {"type":"notes","text":…} de v2 (en un bloque ```json
// o con texto alrededor) y,
// si la respuesta no trae ningún objeto JSON, el texto entero: unas notas en
// prosa también sirven. Cualquier otro JSON (tool_calls, final, uno mal
// formado o varios) no son notas: ok = false y el traspaso sigue sin ellas.
func ParseNotes(text string) (notes string, ok bool) {
	blocks, _ := scanBlocks(text)
	set := collectBlocks(blocks)
	for _, b := range []*block{set.notes, set.final} {
		if b != nil {
			notes = trimBlock(b.content)
			return notes, notes != ""
		}
	}
	block, err := ExtractJSON(text)
	if err == nil {
		var n struct {
			Type TurnType `json:"type"`
			Text string   `json:"text"`
		}
		if json.Unmarshal(block, &n) != nil || n.Type != TurnNotes {
			return "", false
		}
		notes = strings.TrimSpace(n.Text)
		return notes, notes != ""
	}
	var ce *ContractError
	if !errors.As(err, &ce) || ce.Code != CodeNoJSON {
		return "", false
	}
	notes = strings.TrimSpace(text)
	return notes, notes != ""
}
