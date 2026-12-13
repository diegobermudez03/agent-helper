// Package ipc es el canal local entre el motor (agentd) y sus clientes: la app
// de escritorio y, más adelante, el host de Chrome y el panel de VS Code.
//
// Transporte: un socket Unix en un directorio del usuario (0700), con el
// socket en 0600, un candado que impide dos motores sobre el mismo directorio
// y verificación del UID del proceso al otro lado.
//
// Mensajes: un objeto JSON por línea (máximo MaxMessageBytes).
//
//	cliente → {"id":1,"method":"hello","params":{"protocol":1,"client":"desktop/0.1.0"}}
//	motor   → {"id":1,"result":{"protocol":1,"engine":"0.1.0-dev","pid":123}}
//	motor   → {"id":2,"error":{"code":"unknown_method","message":"..."}}
//
// El primer mensaje de cada conexión debe ser "hello" con la misma versión de
// protocolo que el motor (ProtocolVersion); si no coincide, el motor responde
// con el código protocol_mismatch y cierra la conexión.
package ipc

import (
	"encoding/json"
	"fmt"
)

// ProtocolVersion es la versión del protocolo motor ↔ clientes. Sube cuando
// cambia de forma incompatible cualquier mensaje del contrato de turnos o del
// IPC. Motor y clientes la comparan en "hello".
// No es la versión del protocolo del chat (motor ↔ IA), que vive en
// protocol.ChatVersion y hoy es 4.
const ProtocolVersion = 5 // 2: protocolo v2 para chats web (ADR-0018); 3: protocolo v3, marcas :3 y bloques (TASK-049); 4: solo chats, sin proyectos (ADR-0043); 5: sin chats, la ejecución es la unidad (ADR-0053)

// MaxMessageBytes es el tamaño máximo de una línea en el socket.
const MaxMessageBytes = 1 << 20

// Métodos del protocolo.
const (
	MethodHello = "hello"
	MethodPing  = "ping"
)

// Request es un mensaje del cliente.
type Request struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response es la respuesta del motor a un Request con el mismo ID.
type Response struct {
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Códigos de error del protocolo.
const (
	CodeBadRequest       = "bad_request"
	CodeHelloRequired    = "hello_required"
	CodeProtocolMismatch = "protocol_mismatch"
	CodeUnknownMethod    = "unknown_method"
	CodeInternal         = "internal"
)

// Error es un error del protocolo o de un método. Message va en inglés (para
// registros y clientes sin catálogo); Reason y Params, si están, dicen a la
// interfaz qué texto mostrar en el idioma de la persona (ADR-0048).
type Error struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Reason  string         `json:"reason,omitempty"`
	Params  map[string]any `json:"params,omitempty"`
}

func (e *Error) Error() string { return fmt.Sprintf("ipc %s: %s", e.Code, e.Message) }

// HelloParams abre la sesión.
type HelloParams struct {
	Protocol int    `json:"protocol"`
	Client   string `json:"client"`
}

// HelloResult describe el motor al que se conectó el cliente.
type HelloResult struct {
	Protocol int    `json:"protocol"`
	Engine   string `json:"engine"`
	PID      int    `json:"pid"`
}
