package model

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

func fake(t *testing.T, status int, reply string, got *map[string]any) *Ollama {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path %s", r.URL.Path)
		}
		if got != nil {
			json.NewDecoder(r.Body).Decode(got)
		}
		w.WriteHeader(status)
		w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return &Ollama{Model: "m", BaseURL: srv.URL}
}

func TestOllamaToolCalls(t *testing.T) {
	o := fake(t, 200, `{"message":{"role":"assistant","content":"","tool_calls":[{"function":{"name":"read_file","arguments":{"path":"a.txt"}}}]}}`, nil)
	resp, err := o.Next(context.Background(), Request{})
	if err != nil || resp.Turn == nil || resp.Turn.Type != protocol.TurnToolCalls {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	if c := resp.Turn.Calls[0]; c.Tool != "read_file" || string(c.Args) != `{"path":"a.txt"}` {
		t.Fatalf("call=%+v", c)
	}
}

func TestOllamaTextBecomesFinalOrText(t *testing.T) {
	o := fake(t, 200, `{"message":{"role":"assistant","content":"Done."}}`, nil)
	resp, _ := o.Next(context.Background(), Request{})
	if resp.Turn == nil || resp.Turn.Type != protocol.TurnFinal || resp.Turn.Text != "Done." {
		t.Fatalf("resp=%+v", resp)
	}
	o = fake(t, 200, `{"message":{"role":"assistant","content":"{\"type\":\"final\",\"text\":\"x\"}"}}`, nil)
	resp, _ = o.Next(context.Background(), Request{})
	if resp.Turn != nil || !strings.HasPrefix(resp.Text, "{") {
		t.Fatalf("JSON-looking text must go to the engine parser: %+v", resp)
	}
	o = fake(t, 200, `{"message":{"role":"assistant","content":""}}`, nil)
	resp, _ = o.Next(context.Background(), Request{})
	if resp.Turn != nil || resp.Text != "" {
		t.Fatalf("empty reply must reach the engine as text: %+v", resp)
	}
}

func TestOllamaErrors(t *testing.T) {
	o := fake(t, 404, `{"error":"model 'm' not found"}`, nil)
	if _, err := o.Next(context.Background(), Request{}); err == nil || !strings.Contains(err.Error(), "ollama pull m") {
		t.Fatalf("err=%v", err)
	}
	o = fake(t, 200, `not json`, nil)
	if _, err := o.Next(context.Background(), Request{}); err == nil {
		t.Fatal("expected error for unreadable reply")
	}
	o = &Ollama{Model: "m", BaseURL: "http://127.0.0.1:1"}
	if _, err := o.Next(context.Background(), Request{}); err == nil || !strings.Contains(err.Error(), "brew services start ollama") {
		t.Fatalf("err=%v", err)
	}
}

func TestOllamaRequestShape(t *testing.T) {
	var got map[string]any
	o := fake(t, 200, `{"message":{"content":"ok"}}`, &got)
	turn := protocol.ModelTurn{Type: protocol.TurnToolCalls, Calls: []protocol.ToolCall{{Tool: "read_file", Args: json.RawMessage(`{"path":"a"}`)}}}
	raw, _ := json.Marshal(turn)
	_, err := o.Next(context.Background(), Request{
		System: "contract", NativeSystem: "native",
		Tools: []tools.Definition{{Name: "read_file", Description: "d", Params: &tools.Schema{Type: "object"}}},
		Messages: []Message{
			{Role: RoleUser, Content: "goal"},
			{Role: RoleAssistant, Content: string(raw)},
			{Role: RoleTool, Results: []protocol.ToolResult{{Tool: "read_file", Status: protocol.ResultOK, Output: "hello"}}},
			{Role: RoleAssistant, Content: "garbage"},
			{Role: RoleUser, Content: "fix it"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got["stream"] != false || got["options"].(map[string]any)["num_ctx"].(float64) != DefaultOllamaContext {
		t.Fatalf("stream/options: %v", got)
	}
	msgs := got["messages"].([]any)
	roles := []string{}
	for _, m := range msgs {
		roles = append(roles, m.(map[string]any)["role"].(string))
	}
	if strings.Join(roles, ",") != "system,user,assistant,tool,assistant,user" {
		t.Fatalf("roles=%v", roles)
	}
	if msgs[0].(map[string]any)["content"] != "native" {
		t.Fatal("must use NativeSystem")
	}
	if tc := msgs[2].(map[string]any)["tool_calls"].([]any); len(tc) != 1 {
		t.Fatalf("assistant turn must be sent as native tool_calls: %v", msgs[2])
	}
	if m := msgs[3].(map[string]any); m["tool_name"] != "read_file" || m["content"] != "hello" {
		t.Fatalf("tool msg=%v", m)
	}
	if msgs[4].(map[string]any)["content"] != "garbage" {
		t.Fatal("invalid reply must be echoed as text")
	}
	if len(got["tools"].([]any)) != 1 {
		t.Fatal("tools missing")
	}
}
