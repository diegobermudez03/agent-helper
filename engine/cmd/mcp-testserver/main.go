// Command mcp-testserver es un servidor MCP stdio mínimo para las pruebas del
// motor y de la extensión (TASK-023). Solo desarrollo: no va en el kit.
//
// Herramientas:
//   - echo {text}: devuelve el texto (solo lectura).
//   - write_note {path, text}: escribe text en path (absoluta); es el efecto
//     que las pruebas comprueban en disco.
//   - slow {seconds}: tarda; responde a notifications/cancelled.
//   - fail {}: devuelve un error de herramienta (isError).
//   - picture {}: devuelve una imagen pequeña y un texto.
//
// Opciones: --name <nombre del servidor>, --exit-after-init (termina tras el
// saludo, para probar caídas), --noise (escribe basura en stdout antes del
// saludo, como un servidor mal hecho), --env <VAR> (echo añade el valor de
// esa variable, para probar los secretos).
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"
)

type msg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   any             `json:"error,omitempty"`
}

var (
	out     = bufio.NewWriter(os.Stdout)
	outMu   sync.Mutex
	cancels sync.Map // id → chan struct{}
)

func send(m msg) {
	m.JSONRPC = "2.0"
	b, _ := json.Marshal(m)
	outMu.Lock()
	defer outMu.Unlock()
	out.Write(append(b, '\n'))
	out.Flush()
}

func main() {
	name := flag.String("name", "testserver", "server name")
	exitAfterInit := flag.Bool("exit-after-init", false, "exit after initialize")
	noise := flag.Bool("noise", false, "print junk on stdout first")
	envVar := flag.String("env", "", "variable to echo")
	flag.Parse()
	fmt.Fprintf(os.Stderr, "mcp-testserver %s starting\n", *name)
	if *noise {
		fmt.Println("not json at all")
	}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 16<<20)
	for in.Scan() {
		var m msg
		if json.Unmarshal(in.Bytes(), &m) != nil {
			continue
		}
		switch m.Method {
		case "initialize":
			send(msg{ID: m.ID, Result: map[string]any{
				"protocolVersion": "2025-06-18",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": *name, "version": "0.1"},
				"instructions":    "Test server for agent-helper.",
			}})
			if *exitAfterInit {
				os.Exit(0)
			}
		case "notifications/initialized":
		case "notifications/cancelled":
			var p struct {
				RequestID json.RawMessage `json:"requestId"`
			}
			json.Unmarshal(m.Params, &p)
			if ch, ok := cancels.Load(string(p.RequestID)); ok {
				close(ch.(chan struct{}))
			}
		case "ping":
			send(msg{ID: m.ID, Result: map[string]any{}})
		case "tools/list":
			send(msg{ID: m.ID, Result: map[string]any{"tools": toolList()}})
		case "tools/call":
			go call(m, *envVar)
		default:
			if len(m.ID) > 0 {
				send(msg{ID: m.ID, Error: map[string]any{"code": -32601, "message": "method not found"}})
			}
		}
	}
}

func toolList() []any {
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

func call(m msg, envVar string) {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	json.Unmarshal(m.Params, &p)
	switch p.Name {
	case "echo":
		s, _ := p.Arguments["text"].(string)
		if envVar != "" {
			s += " " + envVar + "=" + os.Getenv(envVar)
		}
		send(msg{ID: m.ID, Result: text(s, false)})
	case "write_note":
		path, _ := p.Arguments["path"].(string)
		body, _ := p.Arguments["text"].(string)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			send(msg{ID: m.ID, Result: text(err.Error(), true)})
			return
		}
		send(msg{ID: m.ID, Result: text("wrote "+strconv.Itoa(len(body))+" bytes to "+path, false)})
	case "slow":
		secs, _ := p.Arguments["seconds"].(float64)
		ch := make(chan struct{})
		cancels.Store(string(m.ID), ch)
		select {
		case <-time.After(time.Duration(secs * float64(time.Second))):
			send(msg{ID: m.ID, Result: text("waited", false)})
		case <-ch:
		}
	case "fail":
		send(msg{ID: m.ID, Result: text("something broke", true)})
	case "picture":
		send(msg{ID: m.ID, Result: map[string]any{"content": []any{
			map[string]any{"type": "text", "text": "here is a picture"},
			map[string]any{"type": "image", "mimeType": "image/png", "data": "iVBORw0KGgo="},
		}}})
	default:
		send(msg{ID: m.ID, Error: map[string]any{"code": -32602, "message": "unknown tool " + p.Name}})
	}
}
