package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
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
// que el JSON debe ir en un bloque de código para leerse intacto, y la
// respuesta final en su bloque @final (protocolo v3, TASK-049).
const replyAsk = "Reply with tool calls in a ```json block, or with the final answer in a ~~~~ block whose first line is @final.\n"

// ManualPrompt arma el texto que va al chat web (lo copia el usuario o lo
// inserta la extensión). Con RunID, cada mensaje empieza con la marca del
// protocolo (ADR-0018). El primer mensaje del ciclo lleva WebSystem (las
// instrucciones, o un recordatorio si el chat ya las tiene) y el mensaje del
// usuario. Los siguientes solo lo nuevo (resultados de herramientas o
// corrección), porque el chat web ya guarda la conversación: hay que seguir
// en el mismo chat. Si hay MaxMessageBytes, los resultados se recortan para
// caber (ver fitResults). Con Handoff, el mensaje va a una conversación
// nueva: lleva las instrucciones y el traspaso antes de lo nuevo. Con
// NotesRequest, el mensaje es solo esa petición (ADR-0026).
func ManualPrompt(req Request) string {
	last := -1
	for i, m := range req.Messages {
		if m.Role == RoleAssistant {
			last = i
		}
	}
	var b strings.Builder
	if req.RunID != "" {
		b.WriteString(protocol.Marker(req.RunID, max(req.Step, 1)))
		b.WriteString("\n")
	}
	if req.NotesRequest != "" && last >= 0 {
		b.WriteString(req.NotesRequest)
		return b.String()
	}
	if last < 0 {
		system := req.WebSystem
		if system == "" {
			system = req.System
		}
		b.WriteString(system)
		b.WriteString("\nThe user's message:\n")
		for _, m := range req.Messages {
			b.WriteString(m.Content)
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(quotaLine(req))
		b.WriteString("Start now. ")
		if req.WebShort && req.WebCard != "" {
			b.WriteString("\n")
			b.WriteString(req.WebCard)
		} else {
			b.WriteString(replyAsk)
		}
		return b.String()
	}
	if req.Handoff != "" {
		b.WriteString(req.WebSystem)
		b.WriteString("\n")
		b.WriteString(req.Handoff)
		b.WriteString("\n")
	} else {
		b.WriteString("Engine message (same conversation). ")
	}
	// Lo que no son resultados se escribe tal cual; los resultados se
	// ajustan al espacio que queda.
	closing := closingOf(req)
	fixed := len(closing)
	for _, m := range req.Messages[last+1:] {
		if m.Role != RoleTool {
			fixed += len(m.Content) + 1
		}
	}
	for _, m := range req.Messages[last+1:] {
		switch m.Role {
		case RoleTool:
			b.WriteString("Results of your tool calls, as JSON:\n")
			content := m.Content
			if req.MaxMessageBytes > 0 && m.Results != nil {
				budget := req.MaxMessageBytes - b.Len() - fixed - len(handoffAsk) - 2
				content = fitResults(m.Results, budget)
			}
			b.WriteString(content)
		default:
			b.WriteString("\n")
			b.WriteString(m.Content)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	if req.Handoff != "" {
		b.WriteString(handoffAsk)
	}
	b.WriteString(closing)
	return b.String()
}

// closingOf es lo que cierra un mensaje que no es el primero del ciclo: la
// tarjeta del protocolo (o, sin ella, la línea de siempre) y los mensajes que
// le quedan al chat. Un traspaso lleva las instrucciones completas: basta la
// línea.
func closingOf(req Request) string {
	if req.WebCard == "" || req.Handoff != "" {
		return replyAsk + quotaLine(req)
	}
	return req.WebCard + quotaLine(req)
}

// quotaLine dice a la IA cuántos mensajes le quedan al chat en su ventana de
// uso, si el sitio tiene un cupo conocido (TASK-050).
func quotaLine(req Request) string {
	switch {
	case !req.QuotaKnown:
		return ""
	case req.MessagesLeft <= 0:
		return "This chat is at its estimated message limit: finish now with your final answer, saying what is left to do.\n"
	case req.MessagesLeft == 1:
		return "About 1 more message is left in this chat's usage window: finish with your final answer in your next reply.\n"
	}
	return fmt.Sprintf("About %d more messages are left in this chat's usage window: group calls and finish before they run out.\n", req.MessagesLeft)
}

// handoffAsk cierra un traspaso: seguir el ciclo, no empezarlo de nuevo.
const handoffAsk = "Continue the task from where it stands; do not redo finished work. "

// fitResults serializa los resultados en budget bytes como máximo. Si no
// caben, recorta las salidas más largas por igual (las cortas quedan
// enteras) y añade a cada una un aviso con el action_id y el offset para leer
// el resto con read_output. Un presupuesto imposible deja las salidas
// vacías con su aviso.
func fitResults(results []protocol.ToolResult, budget int) string {
	full := mustJSON(results)
	if len(full) <= budget {
		return full
	}
	sizes := make([]int, len(results))
	for i, r := range results {
		sizes[i] = len(r.Output)
	}
	// Espacio para las salidas: lo que ocupa el JSON sin ellas, más un aviso
	// por resultado, sale del presupuesto.
	empty := make([]protocol.ToolResult, len(results))
	for i, r := range results {
		empty[i] = r
		empty[i].Output = ""
		if sizes[i] > 0 {
			empty[i].Output = cutNotice(r.ActionID, 9999999, 9999999)
			empty[i].Truncated = true
		}
	}
	target := budget - len(mustJSON(empty))
	var out string
	for range 6 {
		c := waterLevel(sizes, max(target, 0))
		cut := make([]protocol.ToolResult, len(results))
		for i, r := range results {
			cut[i] = r
			if sizes[i] > c {
				n := runeCut(r.Output, c)
				cut[i].Output = r.Output[:n] + cutNotice(r.ActionID, n, sizes[i])
				cut[i].Truncated = true
			}
		}
		out = mustJSON(cut)
		over := len(out) - budget
		if over <= 0 || target <= 0 {
			return out
		}
		target -= over // el escape de JSON ocupa más que el texto: ajustar
	}
	return out
}

// waterLevel es el tope c por salida tal que la suma de min(size, c) no pase
// de total.
func waterLevel(sizes []int, total int) int {
	sorted := slices.Clone(sizes)
	slices.Sort(sorted)
	rest := total
	for i, s := range sorted {
		share := rest / (len(sorted) - i)
		if s > share {
			return share
		}
		rest -= s
	}
	return total // todo cabe
}

// runeCut devuelve n <= limit tal que s[:n] no parte un carácter.
func runeCut(s string, limit int) int {
	if limit >= len(s) {
		return len(s)
	}
	n := max(limit, 0)
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return n
}

func cutNotice(actionID string, offset, total int) string {
	return fmt.Sprintf("\n[cut to fit the chat: showing bytes 0-%d of %d; read the rest with read_output {\"action_id\":\"%s\",\"offset\":%d}]", offset, total, actionID, offset)
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // solo tipos propios
	}
	return string(b)
}
