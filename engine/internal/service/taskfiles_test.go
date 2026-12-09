package service

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// TASK-064: runs.files lista lo que la tarea creó, cambió, movió y borró, y
// lo que generó un comando en su carpeta; no lo ignorado ni los secretos.
func TestRunFilesListsWhatTheTaskMade(t *testing.T) {
	h := newHarness(t, 0)
	for name, body := range map[string]string{"old.txt": "viejo\n", "a.txt": "mover\n", "antes.txt": "no se toca\n"} {
		if err := os.WriteFile(filepath.Join(h.project, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// antes.txt es de antes de la tarea: no sale aunque esté en la carpeta
	// del comando.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(h.project, "antes.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`[
		{"type":"tool_calls","calls":[
			{"tool":"apply_patch","args":{"path":"main.go","base_version":%q,"edits":[{"old_text":"package main","new_text":"package principal"}]}},
			{"tool":"apply_patch","args":{"path":"notes.txt","base_version":"new","content":"hola\n"}},
			{"tool":"delete_path","args":{"path":"old.txt"}},
			{"tool":"move_path","args":{"from":"a.txt","to":"b/a.txt"}},
			{"tool":"run_command","args":{"command":"mkdir -p salida node_modules && printf x > salida/informe.docx && printf y > node_modules/x.js && printf z > .env"}}
		]},
		{"type":"final","text":"Listo."}
	]`, workspace.Version([]byte("package main\n")))
	if err := os.WriteFile(filepath.Join(h.base, "scripts", "files.json"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	p, c := h.chat("script:files")
	mode := string(store.PermissionNoAsk)
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: p.ID, PermissionMode: &mode}, nil)
	r := h.startRun(c.ID, "haz cosas")
	h.waitState(r.ID, api.RunCompleted)

	var res api.RunFilesResult
	h.must(api.MethodRunsFiles, api.RunParams{RunID: r.ID}, &res)
	got := map[string]api.TaskFile{}
	for _, f := range res.Files {
		got[f.Path] = f
	}
	want := map[string]string{"main.go": "changed", "notes.txt": "created", "old.txt": "deleted", "a.txt": "deleted", "b/a.txt": "moved", "salida/informe.docx": "command"}
	if len(res.Files) != len(want) {
		t.Fatalf("files = %+v", res.Files)
	}
	root, err := filepath.EvalSymlinks(h.project)
	if err != nil {
		t.Fatal(err)
	}
	for path, op := range want {
		f, ok := got[path]
		if !ok || f.Op != op {
			t.Fatalf("%s: got %+v, want op %s (all: %+v)", path, f, op, res.Files)
		}
		if f.Root != root || f.Abs != filepath.Join(root, filepath.FromSlash(path)) {
			t.Fatalf("%s: abs %q root %q, want under %q", path, f.Abs, f.Root, root)
		}
		if f.Exists != (op != "deleted") {
			t.Fatalf("%s: exists = %v", path, f.Exists)
		}
	}

	// Una tarea sin cambios ni comandos no tiene archivos.
	_, c2 := h.chat("assisted:chatgpt")
	r2 := h.startRun(c2.ID, "nada")
	h.waitState(r2.ID, api.RunAwaitingReply)
	res = api.RunFilesResult{}
	h.must(api.MethodRunsFiles, api.RunParams{RunID: r2.ID}, &res)
	if len(res.Files) != 0 {
		t.Fatalf("files of an empty task = %+v", res.Files)
	}
}
