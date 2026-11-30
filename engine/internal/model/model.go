// Package model define la interfaz común de los adaptadores de modelo. El
// bucle de ejecución solo conoce esta interfaz; Ollama, una API oficial o el
// adaptador manual de texto la implementan.
package model

import (
	"context"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Role es el autor de un mensaje del historial.
type Role string

const (
	RoleUser      Role = "user"      // objetivo del usuario o corrección del motor
	RoleAssistant Role = "assistant" // respuesta del modelo, tal como llegó
	RoleTool      Role = "tool"      // resultados de herramientas (JSON)
)

// Message es una entrada del historial que el motor envía al modelo.
type Message struct {
	Role    Role
	Content string
	// Results acompaña a los mensajes RoleTool, para adaptadores con function
	// calling nativo. Content lleva lo mismo en JSON.
	Results []protocol.ToolResult
}

// Request es lo que el motor envía en cada turno.
type Request struct {
	System string
	// NativeSystem es el prompt para adaptadores con function calling nativo:
	// no enseña el JSON del contrato ni lista las herramientas (van por Tools).
	// Si está vacío, usar System.
	NativeSystem string
	// WebSystem es el prompt corto para el chat web de un proveedor
	// (adaptador manual y sesión asistida). Si está vacío, usar System.
	WebSystem string
	Messages  []Message
	Tools     []tools.Definition
}

// Response es la respuesta del modelo. Un adaptador de texto llena Text; uno
// con function calling nativo puede llenar Turn ya traducido al contrato. El
// motor valida ambos antes de ejecutar nada.
type Response struct {
	Text string
	Turn *protocol.ModelTurn
}

// Model es un adaptador de modelo. Next no debe devolver fragmentos parciales
// de streaming: solo la respuesta completa.
type Model interface {
	Next(ctx context.Context, req Request) (Response, error)
}
