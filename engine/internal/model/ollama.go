package model

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
)

// Valores por defecto del adaptador de Ollama.
const (
	DefaultOllamaURL = "http://127.0.0.1:11434"
	// El contexto por defecto de Ollama (4096) recorta el historial en
	// silencio; el agente necesita bastante más.
	DefaultOllamaContext = 32768
	maxOllamaResponse    = 4 << 20
)

// Ollama es el adaptador de Ollama local con function calling nativo. Solo
// traduce: la validación, la corrección acotada y la pausa son del bucle.
type Ollama struct {
	Model   string
	BaseURL string       // por defecto DefaultOllamaURL
	NumCtx  int          // por defecto DefaultOllamaContext
	Client  *http.Client // por defecto uno sin timeout total (manda ctx)
}

type ollamaMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	ToolName  string           `json:"tool_name,omitempty"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
}

type ollamaToolCall struct {
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type ollamaTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Parameters  any    `json:"parameters"`
	} `json:"function"`
}

type ollamaChatRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Tools    []ollamaTool    `json:"tools,omitempty"`
	Stream   bool            `json:"stream"`
	Options  map[string]any  `json:"options"`
}

type ollamaChatResponse struct {
	Message ollamaMessage `json:"message"`
	Error   string        `json:"error"`
}

// Next implementa Model.
func (o *Ollama) Next(ctx context.Context, req Request) (Response, error) {
	body, err := json.Marshal(o.buildRequest(req))
	if err != nil {
		return Response{}, err
	}
	base := strings.TrimRight(o.BaseURL, "/")
	if base == "" {
		base = DefaultOllamaURL
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	client := o.Client
	if client == nil {
		client = &http.Client{Timeout: 0}
	}
	resp, err := client.Do(hreq)
	if err != nil {
		return Response{}, fmt.Errorf("ollama: cannot reach %s (is the server running? try: brew services start ollama): %w", base, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxOllamaResponse))
	if err != nil {
		return Response{}, fmt.Errorf("ollama: reading reply: %w", err)
	}
	var out ollamaChatResponse
	jerr := json.Unmarshal(raw, &out)
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(out.Error)
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		if resp.StatusCode == http.StatusNotFound {
			msg += fmt.Sprintf(" (download the model with: ollama pull %s)", o.Model)
		}
		return Response{}, fmt.Errorf("ollama: HTTP %d: %s", resp.StatusCode, clipText(msg, 300))
	}
	if jerr != nil {
		return Response{}, fmt.Errorf("ollama: unreadable reply: %w", jerr)
	}
	if out.Error != "" {
		return Response{}, fmt.Errorf("ollama: %s", out.Error)
	}
	return translate(out.Message), nil
}

func (o *Ollama) buildRequest(req Request) ollamaChatRequest {
	numCtx := o.NumCtx
	if numCtx <= 0 {
		numCtx = DefaultOllamaContext
	}
	sys := req.NativeSystem
	if sys == "" {
		sys = req.System
	}
	r := ollamaChatRequest{
		Model:   o.Model,
		Stream:  false,
		Options: map[string]any{"num_ctx": numCtx, "temperature": 0.2},
	}
	if sys != "" {
		r.Messages = append(r.Messages, ollamaMessage{Role: "system", Content: sys})
	}
	for _, d := range req.Tools {
		var t ollamaTool
		t.Type = "function"
		t.Function.Name = d.Name
		t.Function.Description = d.Description
		t.Function.Parameters = d.Params
		r.Tools = append(r.Tools, t)
	}
	for _, m := range req.Messages {
		switch m.Role {
		case RoleAssistant:
			r.Messages = append(r.Messages, assistantMessage(m.Content))
		case RoleTool:
			for _, res := range m.Results {
				r.Messages = append(r.Messages, ollamaMessage{Role: "tool", ToolName: res.Tool, Content: toolResultText(res)})
			}
		default:
			r.Messages = append(r.Messages, ollamaMessage{Role: "user", Content: m.Content})
		}
	}
	return r
}

// assistantMessage devuelve al modelo su turno anterior en su forma nativa.
// El motor guarda los turnos traducidos como JSON del contrato.
func assistantMessage(raw string) ollamaMessage {
	var turn protocol.ModelTurn
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&turn); err == nil {
		switch {
		case turn.Type == protocol.TurnFinal:
			return ollamaMessage{Role: "assistant", Content: turn.Text}
		case turn.Type == protocol.TurnToolCalls && len(turn.Calls) > 0:
			m := ollamaMessage{Role: "assistant"}
			for _, c := range turn.Calls {
				var tc ollamaToolCall
				tc.Function.Name = c.Tool
				tc.Function.Arguments = c.Args
				if len(tc.Function.Arguments) == 0 {
					tc.Function.Arguments = json.RawMessage(`{}`)
				}
				m.ToolCalls = append(m.ToolCalls, tc)
			}
			return m
		}
	}
	return ollamaMessage{Role: "assistant", Content: raw} // respuesta inválida: tal cual
}

func toolResultText(r protocol.ToolResult) string {
	switch r.Status {
	case protocol.ResultOK:
		return r.Output
	case protocol.ResultDenied:
		return "DENIED: " + r.Error
	}
	return "ERROR: " + r.Error
}

// translate convierte la respuesta de Ollama al contrato común.
func translate(m ollamaMessage) Response {
	if len(m.ToolCalls) > 0 {
		turn := protocol.ModelTurn{Type: protocol.TurnToolCalls}
		for _, c := range m.ToolCalls {
			turn.Calls = append(turn.Calls, protocol.ToolCall{Tool: c.Function.Name, Args: c.Function.Arguments})
		}
		return Response{Turn: &turn}
	}
	text := strings.TrimSpace(m.Content)
	// Un modelo que imita el JSON del contrato en texto lo resuelve el motor.
	if text == "" || strings.HasPrefix(text, "{") || strings.HasPrefix(text, "```") {
		return Response{Text: m.Content}
	}
	return Response{Turn: &protocol.ModelTurn{Type: protocol.TurnFinal, Text: text}}
}

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
