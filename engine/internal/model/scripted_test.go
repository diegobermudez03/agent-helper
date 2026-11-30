package model

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestLoadScript(t *testing.T) {
	got, err := LoadScript(strings.NewReader(`["texto libre", {"type": "final",  "text": "hi"}]`))
	if err != nil || len(got) != 2 || got[0] != "texto libre" || got[1] != `{"type":"final","text":"hi"}` {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{`{}`, `[1,`, ``} {
		if _, err := LoadScript(strings.NewReader(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestScriptedFollowsHistory(t *testing.T) {
	s := &Scripted{Replies: []string{"a", "b"}}
	req := Request{Messages: []Message{{Role: RoleUser, Content: "goal"}}}
	if r, _ := s.Next(context.Background(), req); r.Text != "a" {
		t.Fatalf("first %q", r.Text)
	}
	// La posición sale del historial, no de un contador: tras un reinicio sigue igual.
	req.Messages = append(req.Messages, Message{Role: RoleAssistant}, Message{Role: RoleTool})
	if r, _ := (&Scripted{Replies: s.Replies}).Next(context.Background(), req); r.Text != "b" {
		t.Fatalf("second %q", r.Text)
	}
	req.Messages = append(req.Messages, Message{Role: RoleAssistant})
	if _, err := s.Next(context.Background(), req); !errors.Is(err, ErrScriptExhausted) {
		t.Fatalf("exhausted: %v", err)
	}
}

func TestScriptedDelayRespectsCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	begin := time.Now()
	_, err := (&Scripted{Replies: []string{"a"}, Delay: 5 * time.Second}).Next(ctx, Request{})
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(begin) > time.Second {
		t.Fatalf("%v after %v", err, time.Since(begin))
	}
}
