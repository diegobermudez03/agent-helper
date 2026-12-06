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
//   - picture {}: devuelve una imagen PNG de 1×1 (Picture) y un texto.
//   - progress {steps, delay_ms}: manda steps notificaciones de progreso
//     (si la petición trae progressToken) y luego responde (TASK-056).
//   - structured {}: un texto y structuredContent {"sum":5}.
//   - linked {}: un enlace al recurso test://docs/readme.
//
// Recursos (resources/list y resources/read): test://docs/readme (texto) y
// test://images/dot.png (la misma imagen, como blob).
package mcptest

import (
	"context"
	"encoding/base64"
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

// PictureBase64 es la imagen de picture y de test://images/dot.png: un PNG
// de 1×1.
const PictureBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

// Picture son los bytes de la imagen de prueba.
func Picture() []byte {
	b, _ := base64.StdEncoding.DecodeString(PictureBase64)
	return b
}

// ReadmeText es el texto del recurso test://docs/readme.
const ReadmeText = "# Readme\nThe secret word is pelican.\n"

// Respond responde a un mensaje. Devuelve nil para las notificaciones.
// extra se añade al texto de echo.
func (t *Tools) Respond(ctx context.Context, m Msg, extra string) *Msg {
	return t.RespondNotify(ctx, m, extra, nil)
}

// RespondNotify es Respond con un canal para las notificaciones que el
// servidor manda mientras atiende la petición (progreso). notify nil las
// descarta.
func (t *Tools) RespondNotify(ctx context.Context, m Msg, extra string, notify func(Msg)) *Msg {
	if notify == nil {
		notify = func(Msg) {}
	}
	reply := func(result any) *Msg { return &Msg{JSONRPC: "2.0", ID: m.ID, Result: result} }
	switch m.Method {
	case "initialize":
		return reply(map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{"tools": map[string]any{}, "resources": map[string]any{}},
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
		return t.call(ctx, m, extra, notify)
	case "resources/list":
		return reply(map[string]any{"resources": []any{
			map[string]any{"uri": "test://docs/readme", "name": "readme.md", "title": "Readme", "mimeType": "text/markdown", "description": "Notes about the test server."},
			map[string]any{"uri": "test://images/dot.png", "name": "dot.png", "mimeType": "image/png", "size": len(Picture())},
		}})
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		json.Unmarshal(m.Params, &p)
		switch p.URI {
		case "test://docs/readme":
			return reply(map[string]any{"contents": []any{map[string]any{"uri": p.URI, "mimeType": "text/markdown", "text": ReadmeText}}})
		case "test://images/dot.png":
			return reply(map[string]any{"contents": []any{map[string]any{"uri": p.URI, "mimeType": "image/png", "blob": PictureBase64}}})
		}
		return &Msg{JSONRPC: "2.0", ID: m.ID, Error: map[string]any{"code": -32002, "message": "Resource not found: " + p.URI}}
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
		map[string]any{"name": "progress", "description": "Work in steps, reporting progress.", "annotations": map[string]any{"readOnlyHint": t},
			"inputSchema": map[string]any{"type": "object", "required": []string{"steps"}, "properties": map[string]any{
				"steps":    map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
				"delay_ms": map[string]any{"type": "integer", "minimum": 0, "maximum": 10000}}}},
		map[string]any{"name": "structured", "description": "Return text and structured content.", "annotations": map[string]any{"readOnlyHint": t},
			"inputSchema": map[string]any{"type": "object"}, "outputSchema": map[string]any{"type": "object", "properties": map[string]any{"sum": map[string]any{"type": "integer"}}}},
		map[string]any{"name": "linked", "description": "Return a link to a resource.", "annotations": map[string]any{"readOnlyHint": t},
			"inputSchema": map[string]any{"type": "object"}},
	}
}

func text(s string, isErr bool) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": s}}, "isError": isErr}
}

func (t *Tools) call(ctx context.Context, m Msg, extra string, notify func(Msg)) *Msg {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
		Meta      struct {
			ProgressToken json.RawMessage `json:"progressToken"`
		} `json:"_meta"`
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
			map[string]any{"type": "image", "mimeType": "image/png", "data": PictureBase64},
		}})
	case "progress":
		steps, _ := p.Arguments["steps"].(float64)
		delay := 300.0
		if d, ok := p.Arguments["delay_ms"].(float64); ok {
			delay = d
		}
		for i := 1; i <= int(steps); i++ {
			select {
			case <-time.After(time.Duration(delay) * time.Millisecond):
			case <-ctx.Done():
				return nil
			}
			if len(p.Meta.ProgressToken) > 0 {
				params, _ := json.Marshal(map[string]any{"progressToken": p.Meta.ProgressToken, "progress": i, "total": steps, "message": "step " + strconv.Itoa(i)})
				notify(Msg{JSONRPC: "2.0", Method: "notifications/progress", Params: params})
			}
		}
		return reply(text("done after "+strconv.Itoa(int(steps))+" steps", false))
	case "structured":
		return reply(map[string]any{"content": []any{map[string]any{"type": "text", "text": "the sum is 5"}}, "structuredContent": map[string]any{"sum": 5}})
	case "linked":
		return reply(map[string]any{"content": []any{
			map[string]any{"type": "text", "text": "see the readme"},
			map[string]any{"type": "resource_link", "uri": "test://docs/readme", "name": "readme.md", "mimeType": "text/markdown"},
		}})
	}
	return &Msg{JSONRPC: "2.0", ID: m.ID, Error: map[string]any{"code": -32602, "message": "unknown tool " + p.Name}}
}
