// Package mcptest es el servidor MCP de prueba del motor y de la extensión
// (TASK-023, TASK-035): las herramientas de prueba, el transporte HTTP
// (streamable y el HTTP+SSE antiguo) y un servidor de autorización OAuth
// mínimo. Solo desarrollo y pruebas: no va en el kit.
//
// Herramientas:
//   - echo {text}: devuelve el texto (solo lectura).
//   - write_note {path, text}: escribe text en path (absoluta); es el efecto
//     que las pruebas comprueban en disco.
//   - slow {seconds}: tarda; responde a notifications/cancelled.
//   - fail {}: devuelve un error de herramienta (isError).
//   - picture {}: devuelve una imagen pequeña y un texto.
package mcptest

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"sync"
	"time"
)

// Msg es un mensaje JSON-RPC.
type Msg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   any             `json:"error,omitempty"`
}

// Tools responde a los métodos de MCP con las herramientas de prueba.
type Tools struct {
	Name string
	// EnvVar: echo añade el valor de esa variable (pruebas de secretos).
	EnvVar  string
	cancels sync.Map // id → chan struct{}
}

// Respond responde a un mensaje. Devuelve nil para las notificaciones.
// extra se añade al texto de echo.
func (t *Tools) Respond(ctx context.Context, m Msg, extra string) *Msg {
	reply := func(result any) *Msg { return &Msg{JSONRPC: "2.0", ID: m.ID, Result: result} }
	switch m.Method {
	case "initialize":
		return reply(map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": t.Name, "version": "0.1"},
			"instructions":    "Test server for agent-helper.",
		})
	case "notifications/cancelled":
		var p struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		json.Unmarshal(m.Params, &p)
		if ch, ok := t.cancels.LoadAndDelete(string(p.RequestID)); ok {
			close(ch.(chan struct{}))
		}
		return nil
	case "ping":
		return reply(map[string]any{})
	case "tools/list":
		return reply(map[string]any{"tools": ToolList()})
	case "tools/call":
		return t.call(ctx, m, extra)
	}
	if len(m.ID) == 0 {
		return nil
	}
	return &Msg{JSONRPC: "2.0", ID: m.ID, Error: map[string]any{"code": -32601, "message": "method not found"}}
}

// ToolList son las herramientas de prueba.
func ToolList() []any {
	t, f := true, false
	return []any{
		map[string]any{"name": "echo", "description": "Echo the text back.", "annotations": map[string]any{"readOnlyHint": t},
			"inputSchema": map[string]any{"type": "object", "required": []string{"text"}, "properties": map[string]any{
				"text": map[string]any{"type": "string", "maxLength": 1000}}, "additionalProperties": false}},
		map[string]any{"name": "write_note", "description": "Write a note to a file (absolute path).", "annotations": map[string]any{"readOnlyHint": f, "destructiveHint": f},
			"inputSchema": map[string]any{"type": "object", "required": []string{"path", "text"}, "properties": map[string]any{
				"path": map[string]any{"type": "string"}, "text": map[string]any{"type": "string"}}}},
		map[string]any{"name": "slow", "description": "Wait some seconds.",
			"inputSchema": map[string]any{"type": "object", "required": []string{"seconds"}, "properties": map[string]any{
				"seconds": map[string]any{"type": "integer", "minimum": 0, "maximum": 600}}}},
		map[string]any{"name": "fail", "description": "Always fails.", "inputSchema": map[string]any{"type": "object"}},
		map[string]any{"name": "picture", "description": "Return a tiny image.", "annotations": map[string]any{"readOnlyHint": t},
			"inputSchema": map[string]any{"type": "object"}},
	}
}

func text(s string, isErr bool) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": s}}, "isError": isErr}
}

func (t *Tools) call(ctx context.Context, m Msg, extra string) *Msg {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	json.Unmarshal(m.Params, &p)
	reply := func(result any) *Msg { return &Msg{JSONRPC: "2.0", ID: m.ID, Result: result} }
	switch p.Name {
	case "echo":
		s, _ := p.Arguments["text"].(string)
		if t.EnvVar != "" {
			s += " " + t.EnvVar + "=" + os.Getenv(t.EnvVar)
		}
		return reply(text(s+extra, false))
	case "write_note":
		path, _ := p.Arguments["path"].(string)
		body, _ := p.Arguments["text"].(string)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return reply(text(err.Error(), true))
		}
		return reply(text("wrote "+strconv.Itoa(len(body))+" bytes to "+path, false))
	case "slow":
		secs, _ := p.Arguments["seconds"].(float64)
		ch := make(chan struct{})
		t.cancels.Store(string(m.ID), ch)
		defer t.cancels.Delete(string(m.ID))
		select {
		case <-time.After(time.Duration(secs * float64(time.Second))):
			return reply(text("waited", false))
		case <-ch:
		case <-ctx.Done():
		}
		return nil
	case "fail":
		return reply(text("something broke", true))
	case "picture":
		return reply(map[string]any{"content": []any{
			map[string]any{"type": "text", "text": "here is a picture"},
			map[string]any{"type": "image", "mimeType": "image/png", "data": "iVBORw0KGgo="},
		}})
	}
	return &Msg{JSONRPC: "2.0", ID: m.ID, Error: map[string]any{"code": -32602, "message": "unknown tool " + p.Name}}
}
