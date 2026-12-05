package protocol

import (
	"fmt"
	"regexp"
	"strconv"
)

// Marcas del protocolo (ADR-0018). Cada mensaje que el motor envía a un
// chat web empieza con una línea
//
//	[agent-helper:3 run=<id de la ejecución> step=<n>]
//
// (3 desde el protocolo v3, TASK-049; ParseMarker acepta también las de v2,
// que siguen en conversaciones ya empezadas).
//
// step=1 abre un ciclo (el mensaje del usuario); los siguientes llevan
// resultados de herramientas o correcciones. Con ella la extensión reconoce
// una conversación compatible al volver a ella y separa los mensajes
// intermedios del mensaje del usuario. La respuesta que cierra el ciclo es el
// bloque @final (o, en v2, el objeto JSON con "type":"final").
const markerPrefix = "[agent-helper:3 "

var markerRE = regexp.MustCompile(`(?m)^\[agent-helper:[23] run=([A-Za-z0-9_]{1,64}) step=([1-9][0-9]{0,5})\]`)

// Marker es la marca de un mensaje del motor.
func Marker(runID string, step int) string {
	return fmt.Sprintf("%srun=%s step=%d]", markerPrefix, runID, step)
}

// ParseMarker busca la marca al principio de una línea del texto.
func ParseMarker(text string) (runID string, step int, ok bool) {
	m := markerRE.FindStringSubmatch(text)
	if m == nil {
		return "", 0, false
	}
	step, err := strconv.Atoi(m[2])
	if err != nil {
		return "", 0, false
	}
	return m[1], step, true
}
