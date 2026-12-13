package protocol

import (
	"fmt"
	"regexp"
	"strconv"
)

// ChatVersion es la versión del protocolo del chat (motor ↔ IA), distinta de
// Version, que es la del canal motor ↔ clientes (ipc.ProtocolVersion). Va en
// la marca de cada mensaje del motor.
//
//	2: ADR-0018; 3: bloques con etiqueta (TASK-049);
//	4: respuesta final en prosa, sin @final (ADR-0053, TASK-091).
const ChatVersion = 4

// Marcas del protocolo (ADR-0018). Cada mensaje que el motor envía al chat
// del usuario lleva, tras la línea de aviso para la persona, una línea
//
//	[agent-helper:4 run=<id de la ejecución> step=<n>]
//
// step=1 abre un ciclo (el mensaje del usuario); los siguientes llevan
// resultados de herramientas o correcciones. Con ella la extensión reconoce
// una conversación compatible al volver a ella y la IA sabe a qué mensajes
// aplica el protocolo. El ciclo lo cierra cualquier respuesta sin bloque de
// llamadas.
var markerPrefix = fmt.Sprintf("[agent-helper:%d ", ChatVersion)

var markerRE = regexp.MustCompile(fmt.Sprintf(`(?m)^\[agent-helper:%d run=([A-Za-z0-9_]{1,64}) step=([1-9][0-9]{0,5})\]`, ChatVersion))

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

// Notice es la línea de aviso en español que abre cada mensaje del motor,
// antes de la marca: la persona ve pasar estos mensajes en su chat y conviene
// que sepa de un vistazo que no son suyos ni hace falta leerlos.
const Notice = "_Mensaje automático de Agent Helper; no hace falta leerlo._"
