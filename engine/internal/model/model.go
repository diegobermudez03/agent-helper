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
	// (adaptador manual y sesión asistida). Si está vacío, usar System. Con
	// WebShort (un ciclo que sigue en un chat que ya recibió el protocolo)
	// es solo una línea y el mensaje termina con WebCard.
	WebSystem string
	WebShort  bool
	// WebCard es la tarjeta del protocolo (TASK-050): cierra cada mensaje
	// a un chat web después del primero de la conversación, para que la IA
	// no pierda el formato si olvida el principio. Vacía: la línea de
	// siempre.
	WebCard string
	// QuotaKnown: el sitio tiene un cupo de mensajes conocido y
	// MessagesLeft son los que le quedan después de este mensaje (puede ser
	// 0 o menos: el cupo estimado se acabó).
	QuotaKnown   bool
	MessagesLeft int
	Messages     []Message
	Tools        []tools.Definition

	// RunID y Step (el número del paso que se pide, desde 1) forman la marca
	// del protocolo v2 en los mensajes a un chat web. Sin RunID no hay marca.
	RunID string
	Step  int
	// MaxMessageBytes es el tope de cada mensaje a un chat web (0 = sin
	// tope). Los resultados que no caben se recortan con un aviso para
	// leer el resto con read_more (campo more).
	MaxMessageBytes int
	// Handoff no vacío: el mensaje abre una conversación nueva del chat web a
	// mitad del ciclo (ADR-0023). Es el traspaso que arma el motor (mensaje
	// del usuario, contexto del proyecto y lo hecho en el ciclo); el mensaje
	// lleva además las instrucciones completas (WebSystem) y lo nuevo desde
	// la última respuesta del modelo.
	Handoff string
	// NotesRequest no vacío: el mensaje pide a la IA notas para la
	// conversación siguiente, en la que se cierra (ADR-0026). Es el texto
	// completo de la petición; lo nuevo desde la última respuesta del
	// modelo (resultados o corrección) no va aquí sino en el traspaso.
	NotesRequest string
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
