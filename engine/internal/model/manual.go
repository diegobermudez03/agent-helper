package model

import (
	"context"
	"errors"
	"strings"
)

// ErrNoReply: el usuario no pegó respuesta (entrada cerrada). La ejecución
// queda en pausa y se reanuda pegando la respuesta después.
var ErrNoReply = errors.New("manual model: no reply was pasted")

// Exchange lleva el prompt al usuario y devuelve lo que pegó. La implementación
// del CLI usa la terminal; una UI mostraría el prompt con un botón de copiar.
type Exchange interface {
	Ask(ctx context.Context, prompt string) (string, error)
}

// Manual es el adaptador manual de texto: el usuario copia cada prompt al chat
// web que elija y pega la respuesta. No automatiza ningún sitio. El motor
// valida lo pegado con el mismo contrato que cualquier otro modelo; si es
// inválido, el bucle arma el mensaje de corrección y el siguiente prompt lo
// trae para copiarlo de vuelta al mismo chat.
//
// No guarda estado: el turno se deduce del historial, así que reanudar tras un
// reinicio sigue donde iba.
type Manual struct {
	Exchange Exchange
}

// Next implementa Model.
func (m *Manual) Next(ctx context.Context, req Request) (Response, error) {
	reply, err := m.Exchange.Ask(ctx, ManualPrompt(req))
	if err != nil {
		return Response{}, err
	}
	return Response{Text: reply}, nil
}

// replyAsk es lo que cierra cada prompt: el chat web muestra Markdown, así
// que el JSON debe ir en un bloque de código para leerse intacto.
const replyAsk = "Reply with exactly one JSON object inside a ```json code block, nothing else.\n"

// ManualPrompt arma el texto que va al chat web (lo copia el usuario o lo
// inserta la extensión). El primer turno lleva el prompt corto para chats web
// (contrato y herramientas) y el objetivo. Los siguientes solo lo nuevo
// (resultados de herramientas o corrección), porque el chat web ya guarda la
// conversación: hay que seguir en el mismo chat.
func ManualPrompt(req Request) string {
	last := -1
	for i, m := range req.Messages {
		if m.Role == RoleAssistant {
			last = i
		}
	}
	var b strings.Builder
	if last < 0 {
		system := req.WebSystem
		if system == "" {
			system = req.System
		}
		b.WriteString(system)
		b.WriteString("\nThe user's task:\n")
		for _, m := range req.Messages {
			b.WriteString(m.Content)
			b.WriteString("\n")
		}
		b.WriteString("\nStart now. ")
		b.WriteString(replyAsk)
		return b.String()
	}
	b.WriteString("Engine message (same conversation). ")
	for _, m := range req.Messages[last+1:] {
		switch m.Role {
		case RoleTool:
			b.WriteString("Results of your tool calls, as JSON:\n")
		default:
			b.WriteString("\n")
		}
		b.WriteString(m.Content)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(replyAsk)
	return b.String()
}
