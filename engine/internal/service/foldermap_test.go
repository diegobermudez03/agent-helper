package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

const mapMark = "Map of the project folder"

// El primer mensaje de cada ejecución trae el mapa de la carpeta y cabe en
// el tope del sitio; los mensajes siguientes no lo repiten (TASK-052). El
// mapa se rehace cuando la carpeta cambia.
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
	r := h.startRun("assisted:chatgpt", "ordena la carpeta")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	p := d.Run.PendingPrompt
	if strings.Count(p, mapMark) != 1 || !strings.Contains(p, "src/ (2 files, 1 folder)\n  app/ (1 file)\n") ||
		!strings.Contains(p, "Instructions files here: AGENTS.md. Read them before changing anything.") || strings.Contains(p, "node_modules/") {
		t.Fatalf("first message without the map:\n%s", p)
	}
	if d.Run.MaxMessageBytes == 0 || len(p) > d.Run.MaxMessageBytes {
		t.Fatalf("first message of %d bytes; the chat takes %d", len(p), d.Run.MaxMessageBytes)
	}
	// El mapa va con la carpeta, antes de las herramientas y del pedido
	// (TASK-091).
	if i, j, k := strings.Index(p, mapMark), strings.Index(p, "\nTools (args"), strings.Index(p, "ordena la carpeta"); !(i < j && j < k) {
		t.Fatalf("the map should come before the tools and the request:\n%s", p)
	}

	// Los mensajes siguientes no lo repiten.
	d = h.reply(d, `{"type":"tool_calls","calls":[{"tool":"list_dir","args":{}}]}`, api.RunAwaitingReply)
	if strings.Contains(d.Run.PendingPrompt, mapMark) {
		t.Fatalf("a later message repeats the map:\n%s", d.Run.PendingPrompt)
	}
	h.reply(d, `{"type":"final","text":"listo"}`, api.RunCompleted)

	// Otra ejecución: el mapa vuelve, al día con la carpeta.
	if err := os.WriteFile(filepath.Join(h.project, "nuevo.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	r2 := h.startRun("assisted:chatgpt", "y otra")
	d = h.waitState(r2.ID, api.RunAwaitingReply)
	if !strings.Contains(d.Run.PendingPrompt, mapMark) || !strings.Contains(d.Run.PendingPrompt, "nuevo.txt") {
		t.Fatalf("second run without an up-to-date map:\n%s", d.Run.PendingPrompt)
	}
}

// Una carpeta vacía no añade nada al primer mensaje.
func TestFolderMapEmptyFolder(t *testing.T) {
	h := newHarness(t, 0)
	empty := filepath.Join(h.home, "vacia")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{Provider: "assisted:chatgpt", Folder: empty, Goal: "hola"}, &r)
	d := h.waitState(r.ID, api.RunAwaitingReply)
	if strings.Contains(d.Run.PendingPrompt, mapMark) {
		t.Fatalf("empty folder with a map:\n%s", d.Run.PendingPrompt)
	}
}
