package model

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// ErrScriptExhausted: el guion no tiene más respuestas.
var ErrScriptExhausted = errors.New("scripted model: no more replies in the script")

// Scripted es un modelo simulado para pruebas y para el CLI de desarrollo.
// Devuelve la respuesta número n del guion, donde n es la cantidad de
// mensajes del asistente que ya hay en el historial. Así, al reanudar una
// ejecución tras un reinicio, sigue exactamente donde iba.
type Scripted struct {
	Replies []string
	// Delay simula la latencia de un modelo real (respeta la cancelación).
	Delay time.Duration
}

// Next implementa Model.
func (s *Scripted) Next(ctx context.Context, req Request) (Response, error) {
	n := 0
	for _, m := range req.Messages {
		if m.Role == RoleAssistant {
			n++
		}
	}
	if s.Delay > 0 {
		t := time.NewTimer(s.Delay)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return Response{}, ctx.Err()
		case <-t.C:
		}
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	if n >= len(s.Replies) {
		return Response{}, fmt.Errorf("%w (reply %d requested, script has %d)", ErrScriptExhausted, n+1, len(s.Replies))
	}
	return Response{Text: s.Replies[n]}, nil
}

// LoadScript lee un guion: un arreglo JSON cuyos elementos son la respuesta
// cruda del modelo, ya sea como string (texto libre, puede no cumplir el
// contrato) o como objeto (se usa su JSON tal cual).
func LoadScript(r io.Reader) ([]string, error) {
	var items []json.RawMessage
	dec := json.NewDecoder(io.LimitReader(r, 16<<20))
	if err := dec.Decode(&items); err != nil {
		return nil, fmt.Errorf("script: expected a JSON array: %w", err)
	}
	out := make([]string, 0, len(items))
	for i, it := range items {
		it = bytes.TrimSpace(it)
		if len(it) > 0 && it[0] == '"' {
			var s string
			if err := json.Unmarshal(it, &s); err != nil {
				return nil, fmt.Errorf("script: item %d: %w", i, err)
			}
			out = append(out, s)
			continue
		}
		var buf bytes.Buffer
		if err := json.Compact(&buf, it); err != nil {
			return nil, fmt.Errorf("script: item %d: %w", i, err)
		}
		out = append(out, buf.String())
	}
	return out, nil
}
