package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
)

// Criterio 2 de TASK-050: cada sitio y plan recibe sus topes de lectura y de
// conversación (según su contexto estimado), y el cupo de mensajes que da la
// extensión llega a la ejecución.
func TestSiteBudgetsByPlan(t *testing.T) {
	h := newHarness(t, 0)
	limitsOf := func(id string) run.Limits {
		t.Helper()
		r, err := h.svc.cfg.Store.GetRun(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		var l run.Limits
		if err := json.Unmarshal([]byte(r.Limits), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	type want struct{ conversation, readLines, search, output int }
	got := map[string]want{}
	for _, c := range []struct {
		provider string
		paid     bool
		want     want
	}{
		{"assisted:chatgpt", false, want{64000, 250, 30, 20 << 10}},
		{"assisted:chatgpt", true, want{128000, 0, 0, 96 << 10}},
		{"assisted:gemini", false, want{64000, 200, 25, 14 << 10}},
		{"assisted:gemini", true, want{320000, 0, 0, 96 << 10}},
		{"assisted:deepseek", true, want{160000, 0, 0, 96 << 10}},
		{"script:patch", false, want{0, 0, 0, 96 << 10}},
	} {
		_, chat := h.chat(c.provider)
		var r api.Run
		h.must(api.MethodRunsStart, api.StartRunParams{ChatID: chat.ID, Goal: "lista la carpeta", PaidPlan: c.paid}, &r)
		l := limitsOf(r.ID)
		g := want{r.ConversationBudget, l.MaxReadLines, l.MaxSearchResults, l.MaxToolOutputBytes}
		if g != c.want {
			t.Errorf("%s (pago %v): %+v, se esperaba %+v", c.provider, c.paid, g, c.want)
		}
		got[c.provider+map[bool]string{false: "", true: "+pago"}[c.paid]] = g
		h.must(api.MethodRunsCancel, api.RunParams{RunID: r.ID}, nil)
	}
	if got["assisted:chatgpt"] == got["assisted:gemini"] || got["assisted:gemini"] == got["assisted:gemini+pago"] {
		t.Fatalf("topes iguales en sitios o planes distintos: %+v", got)
	}
}

// El tope de lectura de ChatGPT gratis llega a read_file por el socket. El
// motor nunca dice a la IA cuántos mensajes le quedan, aunque una extensión
// anterior a la 0.32.0 mande messages_left (ADR-0042).
func TestReadBudgetAndMessagesOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("assisted:chatgpt")
	if err := os.WriteFile(filepath.Join(h.project, "big.txt"), []byte(strings.Repeat("línea\n", 600)), 0o600); err != nil {
		t.Fatal(err)
	}
	left := 1
	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "lee big.txt", MessagesLeft: &left}, &r)
	d := h.waitState(r.ID, api.RunAwaitingReply)
	if strings.Contains(d.Run.PendingPrompt, "messages are left") || strings.Contains(d.Run.PendingPrompt, "message limit") {
		t.Fatalf("primer mensaje con cupo:\n%s", d.Run.PendingPrompt)
	}
	d = h.reply(d, "```json\n"+`{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"big.txt"}}]}`+"\n```", api.RunAwaitingReply)
	p := d.Run.PendingPrompt
	if !strings.Contains(p, "; more from start_line 251)") || !strings.Contains(p, `"more":{"path":"big.txt","start_line":251}`) || strings.Contains(p, "message is left") ||
		strings.Contains(p, "messages are left") || strings.Contains(p, "message limit") || !strings.Contains(p, "---\nagent-helper protocol:") {
		t.Fatalf("segundo mensaje:\n%s", p)
	}
}
