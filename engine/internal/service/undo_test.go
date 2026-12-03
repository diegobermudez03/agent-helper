package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// TASK-038: una tarea cambia, crea, borra y mueve archivos sin preguntar;
// deshacerla por la API los deja como estaban. Un archivo que cambió después
// no se pisa sin confirmar, y una tarea se deshace una sola vez.
func TestUndoTaskOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	for name, body := range map[string]string{"old.txt": "viejo\n", "a.txt": "mover\n"} {
		if err := os.WriteFile(filepath.Join(h.project, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script := fmt.Sprintf(`[
		{"type":"tool_calls","calls":[
			{"tool":"apply_patch","args":{"path":"main.go","base_version":%q,"edits":[{"old_text":"package main","new_text":"package principal"}]}},
			{"tool":"apply_patch","args":{"path":"notes.txt","base_version":"new","content":"hola\n"}},
			{"tool":"delete_path","args":{"path":"old.txt"}},
			{"tool":"move_path","args":{"from":"a.txt","to":"b/a.txt"}}
		]},
		{"type":"final","text":"Listo."}
	]`, workspace.Version([]byte("package main\n")))
	if err := os.WriteFile(filepath.Join(h.base, "scripts", "undo.json"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	p, c := h.chat("script:undo")
	mode := string(store.PermissionNoAsk)
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, PermissionMode: &mode}, nil)
	r := h.startRun(c.ID, "ordena")
	h.waitState(r.ID, api.RunCompleted)
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(h.project, name))
		if err != nil {
			return "<missing>"
		}
		return string(data)
	}
	if read("main.go") != "package principal\n" || read("notes.txt") != "hola\n" || read("old.txt") != "<missing>" || read("b/a.txt") != "mover\n" {
		t.Fatal("the task did not change the files")
	}

	var pre api.UndoPreview
	h.must(api.MethodRunsUndoPreview, api.RunParams{RunID: r.ID}, &pre)
	if !pre.CanUndo || pre.Ready != 4 || pre.Conflicts != 0 || len(pre.Items) != 4 || pre.Items[0].Op != "move" || pre.Items[3].Op != "patch" {
		t.Fatalf("preview = %+v", pre)
	}

	// El usuario cambia notes.txt después de la tarea.
	if err := os.WriteFile(filepath.Join(h.project, "notes.txt"), []byte("mío\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pre = api.UndoPreview{}
	h.must(api.MethodRunsUndoPreview, api.RunParams{RunID: r.ID}, &pre)
	if pre.Conflicts != 1 || pre.Items[2].State != "conflict" || pre.Items[2].Reason != "changed" || pre.Items[2].Path != "notes.txt" {
		t.Fatalf("preview with a conflict = %+v", pre)
	}
	if err := h.call(api.MethodRunsUndo, api.UndoParams{RunID: r.ID}, nil); code(err) != api.CodeConflict {
		t.Fatalf("undo without force: %v", err)
	}
	if read("notes.txt") != "mío\n" || read("main.go") != "package principal\n" {
		t.Fatal("undo without force changed files")
	}

	var res api.UndoResult
	h.must(api.MethodRunsUndo, api.UndoParams{RunID: r.ID, Force: true}, &res)
	if !res.Complete || res.Run.UndoneAt == 0 || res.Run.Undo == nil || res.Run.Undo.Undone != 4 {
		t.Fatalf("undo = %+v", res)
	}
	if read("main.go") != "package main\n" || read("notes.txt") != "<missing>" || read("old.txt") != "viejo\n" || read("a.txt") != "mover\n" || read("b") != "<missing>" {
		t.Fatal("files not restored")
	}
	if err := h.call(api.MethodRunsUndo, api.UndoParams{RunID: r.ID, Force: true}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("second undo: %v", err)
	}
	pre = api.UndoPreview{}
	h.must(api.MethodRunsUndoPreview, api.RunParams{RunID: r.ID}, &pre)
	if pre.CanUndo || pre.Blocked != "undone" {
		t.Fatalf("preview after undo = %+v", pre)
	}
	var d api.RunDetail
	h.must(api.MethodRunsGet, api.RunParams{RunID: r.ID}, &d)
	if d.Run.UndoneAt == 0 {
		t.Fatal("runs.get lacks undone_at")
	}
	// La IA se entera en el resumen del proyecto.
	var sum api.SummaryResult
	h.must(api.MethodProjectsSummary, api.ProjectParams{ProjectID: p.ID}, &sum)
	if !strings.Contains(sum.Text, run.UndoneNote) {
		t.Fatalf("summary:\n%s", sum.Text)
	}
}

// Una tarea en curso no se deshace.
func TestUndoNeedsAFinishedTask(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("assisted:chatgpt")
	r := h.startRun(c.ID, "algo")
	h.waitState(r.ID, api.RunAwaitingReply)
	var pre api.UndoPreview
	h.must(api.MethodRunsUndoPreview, api.RunParams{RunID: r.ID}, &pre)
	if pre.CanUndo || pre.Blocked != "running" {
		t.Fatalf("preview = %+v", pre)
	}
	if err := h.call(api.MethodRunsUndo, api.UndoParams{RunID: r.ID}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("undo: %v", err)
	}
}
