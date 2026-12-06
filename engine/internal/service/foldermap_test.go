package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

const mapMark = "Map of the project folder"

// El primer mensaje de cada conversación trae el mapa de la carpeta y cabe en
// el tope del chat; un ciclo en la misma conversación no lo repite; el
// traspaso a una conversación nueva lo vuelve a traer (TASK-052).
func TestFolderMapInFirstMessage(t *testing.T) {
	h := newHarness(t, 0)
	for _, f := range []string{"AGENTS.md", "src/app/a.txt", "src/b.txt", "node_modules/x/y.js"} {
		p := filepath.Join(h.project, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, c := h.chat("assisted:chatgpt")
	r := h.startRun(c.ID, "ordena la carpeta")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	p := d.Run.PendingPrompt
	if strings.Count(p, mapMark) != 1 || !strings.Contains(p, "src/ (2 files, 1 folder)\n  app/ (1 file)\n") ||
		!strings.Contains(p, "Instructions files here: AGENTS.md. Read them before changing anything.") || strings.Contains(p, "node_modules/") {
		t.Fatalf("first message without the map:\n%s", p)
	}
	if d.Run.MaxMessageBytes == 0 || len(p) > d.Run.MaxMessageBytes {
		t.Fatalf("first message of %d bytes; the chat takes %d", len(p), d.Run.MaxMessageBytes)
	}
	if d.Run.WithSummary {
		t.Fatal("the map alone is not a summary of earlier work")
	}
	// El mapa va después del pedido.
	if strings.Index(p, mapMark) < strings.Index(p, "ordena la carpeta") {
		t.Fatalf("the map goes after the user's message:\n%s", p)
	}

	// Traspaso a otra conversación a mitad de la tarea: el mapa va con él.
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"list_dir","args":{}}]}`, api.RunAwaitingReply)
	if strings.Contains(d.Run.PendingPrompt, mapMark) {
		t.Fatalf("a later message repeats the map:\n%s", d.Run.PendingPrompt)
	}
	h.must(api.MethodRunsNewConversation, api.NewConversationParams{RunID: r.ID, Step: d.Run.StepCount, Reason: "user"}, nil)
	d = h.waitState(r.ID, api.RunAwaitingReply)
	if !strings.Contains(d.Run.PendingPrompt, "This conversation continues a task") || strings.Count(d.Run.PendingPrompt, mapMark) != 1 {
		t.Fatalf("handoff without the map (or with it twice):\n%s", d.Run.PendingPrompt)
	}
	h.reply(d, `{"type":"final","text":"listo"}`, api.RunCompleted)

	// Otro ciclo en la misma conversación: la IA ya vio el mapa.
	r2 := h.startRun(c.ID, "otra cosa")
	d = h.waitState(r2.ID, api.RunAwaitingReply)
	if strings.Contains(d.Run.PendingPrompt, mapMark) {
		t.Fatalf("a cycle in the same conversation repeats the map:\n%s", d.Run.PendingPrompt)
	}
	h.reply(d, `{"type":"final","text":"listo"}`, api.RunCompleted)

	// Conversación nueva pedida al empezar: lo trae, al día con la carpeta.
	if err := os.WriteFile(filepath.Join(h.project, "nuevo.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var r3 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "y otra", FreshConversation: true}, &r3)
	d = h.waitState(r3.ID, api.RunAwaitingReply)
	if !strings.Contains(d.Run.PendingPrompt, mapMark) || !strings.Contains(d.Run.PendingPrompt, "nuevo.txt") {
		t.Fatalf("fresh conversation without an up-to-date map:\n%s", d.Run.PendingPrompt)
	}
}

// Una carpeta vacía no añade nada al primer mensaje.
func TestFolderMapEmptyFolder(t *testing.T) {
	h := newHarness(t, 0)
	empty := filepath.Join(h.home, "vacia")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	var p api.Project
	h.must(api.MethodProjectsAdd, api.AddProjectParams{Root: empty}, &p)
	var c api.Chat
	h.must(api.MethodChatsCreate, api.CreateChatParams{ProjectID: p.ID, Title: "vacía", Provider: "assisted:chatgpt"}, &c)
	r := h.startRun(c.ID, "hola")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	if strings.Contains(d.Run.PendingPrompt, mapMark) {
		t.Fatalf("empty folder with a map:\n%s", d.Run.PendingPrompt)
	}
}
