package model

import (
	"context"
	"errors"
)

// ReplyPending indica que la respuesta llegará fuera de Next: el texto Prompt
// debe enviarse al chat del proveedor y la respuesta se entrega después
// (runs.reply). El bucle deja la ejecución en awaiting_reply con el texto
// guardado en la base, así que no se pierde con un reinicio.
type ReplyPending struct {
	Prompt string
}

func (e *ReplyPending) Error() string { return "waiting for the chat's reply" }

// AsReplyPending extrae un *ReplyPending.
func AsReplyPending(err error) (*ReplyPending, bool) {
	var rp *ReplyPending
	return rp, errors.As(err, &rp)
}

// deferredExchange no espera: devuelve el prompt dentro de *ReplyPending.
type deferredExchange struct{}

func (deferredExchange) Ask(_ context.Context, prompt string) (string, error) {
	return "", &ReplyPending{Prompt: prompt}
}

// Assisted es el modelo de la sesión asistida (ADR-0011): la conversación
// vive en el chat web del proveedor, la extensión inserta cada texto y el
// usuario pulsa enviar. Es el adaptador manual con un intercambio diferido:
// los prompts son los mismos (primero el contrato y el objetivo, luego solo
// lo nuevo) y la respuesta se valida con el mismo contrato.
func Assisted() Model {
	return &Manual{Exchange: deferredExchange{}}
}
