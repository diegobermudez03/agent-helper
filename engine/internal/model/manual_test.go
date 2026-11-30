package model

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeExchange struct {
	prompts []string
	replies []string
	err     error
}

func (f *fakeExchange) Ask(_ context.Context, p string) (string, error) {
	f.prompts = append(f.prompts, p)
	if f.err != nil {
		return "", f.err
	}
	r := f.replies[0]
	f.replies = f.replies[1:]
	return r, nil
}

func TestManualFirstPromptTeachesContract(t *testing.T) {
	ex := &fakeExchange{replies: []string{`{"type":"final","text":"ok"}`}}
	m := &Manual{Exchange: ex}
	resp, err := m.Next(context.Background(), Request{
		System:   "SYSTEM: contract and tools",
		Messages: []Message{{Role: RoleUser, Content: "fix the bug"}},
	})
	if err != nil || resp.Text != `{"type":"final","text":"ok"}` {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	for _, want := range []string{"SYSTEM: contract and tools", "fix the bug"} {
		if !strings.Contains(ex.prompts[0], want) {
			t.Errorf("prompt lacks %q:\n%s", want, ex.prompts[0])
		}
	}
}

func TestManualLaterPromptsCarryOnlyNewMessages(t *testing.T) {
	req := Request{System: "SYSTEM", Messages: []Message{
		{Role: RoleUser, Content: "the goal"},
		{Role: RoleAssistant, Content: "not json at all"},
		{Role: RoleUser, Content: "Your last reply did not follow the protocol: reply contains no JSON object"},
	}}
	p := ManualPrompt(req)
	if !strings.Contains(p, "did not follow the protocol") {
		t.Errorf("correction missing:\n%s", p)
	}
	if strings.Contains(p, "SYSTEM") || strings.Contains(p, "the goal") || strings.Contains(p, "not json at all") {
		t.Errorf("prompt repeats old context:\n%s", p)
	}

	req.Messages = append(req.Messages[:2], Message{Role: RoleTool, Content: `[{"status":"ok"}]`})
	if p := ManualPrompt(req); !strings.Contains(p, `[{"status":"ok"}]`) {
		t.Errorf("tool results missing:\n%s", p)
	}
}

func TestManualPropagatesExchangeError(t *testing.T) {
	m := &Manual{Exchange: &fakeExchange{err: ErrNoReply}}
	_, err := m.Next(context.Background(), Request{Messages: []Message{{Role: RoleUser, Content: "x"}}})
	if !errors.Is(err, ErrNoReply) {
		t.Fatalf("err=%v", err)
	}
}

func TestManualPromptPrefersWebSystem(t *testing.T) {
	p := ManualPrompt(Request{System: "LONG", WebSystem: "SHORT", Messages: []Message{{Role: RoleUser, Content: "task"}}})
	if !strings.HasPrefix(p, "SHORT") || strings.Contains(p, "LONG") || !strings.Contains(p, "```json") {
		t.Fatalf("prompt:\n%s", p)
	}
}

func TestAssistedReturnsPendingPrompt(t *testing.T) {
	_, err := Assisted().Next(context.Background(), Request{WebSystem: "SHORT", Messages: []Message{{Role: RoleUser, Content: "task"}}})
	rp, ok := AsReplyPending(err)
	if !ok || !strings.Contains(rp.Prompt, "SHORT") || !strings.Contains(rp.Prompt, "task") {
		t.Fatalf("err = %v", err)
	}
}
