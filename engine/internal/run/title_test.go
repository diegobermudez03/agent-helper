package run

import (
	"context"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// TASK-069 (ADR-0043): la IA nombra el chat con @title en su primera
// respuesta; el primer mensaje lo pide; el nombre no se pisa si ya lo puso la
// IA o la persona, ni en un chat de origen site (ADR-0044).
func TestAITitle(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name   string
		setup  func(h *harness)
		asks   bool
		want   string
		source store.TitleSource
	}{
		{"first message name", func(h *harness) {}, true, "Gastos de marzo", store.TitleAI},
		{"user renamed", func(h *harness) { h.rename("Mi nombre", store.TitleUser) }, false, "Mi nombre", store.TitleUser},
		{"already named by the AI", func(h *harness) { h.rename("Nombre IA", store.TitleAI) }, false, "Nombre IA", store.TitleAI},
		{"site chat", func(h *harness) {
			if err := h.st.SetChatOrigin(ctx, h.chat.ID, store.OriginSite); err != nil {
				t.Fatal(err)
			}
		}, false, "Primeras palabras", store.TitleFirstMessage},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.rename("Primeras palabras", store.TitleFirstMessage)
			c.setup(h)
			sim := newChatSim(h)
			run := sim.start(StartRequest{MaxMessageBytes: 24000})
			run = sim.driveRaw(run.ID, func(n int, prompt string) string {
				if n == 1 {
					if got := strings.Contains(prompt, "@title as the first line"); got != c.asks {
						t.Fatalf("the first message asks for a title = %v, want %v", got, c.asks)
					}
				}
				return "~~~~\n@title\nGastos de marzo\n~~~~\n~~~~\n@final\nListo.\n~~~~"
			})
			h.want(run, store.RunCompleted, "")
			chat, err := h.st.GetChat(ctx, h.chat.ID)
			if err != nil || chat.Title != c.want || chat.TitleSource != c.source {
				t.Fatalf("chat = %q (%s), %v; want %q (%s)", chat.Title, chat.TitleSource, err, c.want, c.source)
			}
		})
	}
}

// El nombre llega también en una respuesta con llamadas, y uno posterior se
// ignora.
func TestAITitleWithCallsOnlyOnce(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.rename("Primeras palabras", store.TitleFirstMessage)
	h.write("a.txt", "hola\n")
	sim := newChatSim(h)
	run := sim.start(StartRequest{MaxMessageBytes: 24000})
	run = sim.driveRaw(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return "@title\nPrimero\n\n```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"list_dir\",\"args\":{}}]}\n```"
		}
		return "~~~~\n@title\nSegundo\n~~~~\n~~~~\n@final\nListo.\n~~~~"
	})
	h.want(run, store.RunCompleted, "")
	if chat, _ := h.st.GetChat(ctx, h.chat.ID); chat.Title != "Primero" || chat.TitleSource != store.TitleAI {
		t.Fatalf("chat = %q (%s)", chat.Title, chat.TitleSource)
	}
}

func (h *harness) rename(title string, source store.TitleSource) {
	h.t.Helper()
	if err := h.st.RenameChat(context.Background(), h.chat.ID, title, source); err != nil {
		h.t.Fatal(err)
	}
}
