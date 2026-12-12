package service

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// TASK-053 por la API: un paso con un parche de varios archivos y dos
// comandos se ve junto; aprobar uno solo no ejecuta nada hasta decidir los
// demás; runs.decide_all aprueba el resto; deshacer revierte cada archivo
// del parche.
func TestApproveStepOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	script := fmt.Sprintf(`[
		{"type":"tool_calls","calls":[
			{"tool":"apply_patch","args":{"files":[
				{"path":"main.go","base_version":%q,"edits":[{"old_text":"package main","new_text":"package principal"}]},
				{"path":"notes.txt","base_version":"new","content":"hola\n"}
			]}},
			{"tool":"run_command","args":{"command":%q}},
			{"tool":"run_command","args":{"command":%q}}
		]},
		{"type":"final","text":"Listo."}
	]`, workspace.Version([]byte("package main\n")), cmdCopyNotes, cmdList)
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(h.base, "scripts", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("step.json", script)
	r := h.startRun("script:step", "ordena")
	d := h.waitState(r.ID, api.RunAwaitingApproval)
	if len(d.Actions) != 3 {
		t.Fatalf("actions = %+v", d.Actions)
	}
	for _, a := range d.Actions {
		if a.State != "awaiting_approval" {
			t.Fatalf("not waiting together: %+v", a)
		}
	}
	patch, cat, ls := d.Actions[0], d.Actions[1], d.Actions[2]
	if patch.Proposal == nil || len(patch.Proposal.Files) != 2 || patch.Proposal.Files[0].Path != "main.go" || !patch.Proposal.Files[1].Create ||
		patch.Proposal.Added != 2 || patch.Proposal.Path != "2 files (main.go, notes.txt)" {
		t.Fatalf("multi-file proposal = %+v", patch.Proposal)
	}
	if cat.Command == nil || cat.Command.Command != cmdCopyNotes || ls.Command == nil || ls.Command.Command != cmdList {
		t.Fatalf("commands = %+v / %+v", cat.Command, ls.Command)
	}

	// Aprobar un comando solo: el resto sigue esperando y nada corre.
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: ls.ID, Approve: true}, nil)
	d = api.RunDetail{}
	h.must(api.MethodRunsGet, api.RunParams{RunID: r.ID}, &d)
	if d.Run.State != api.RunAwaitingApproval || d.Actions[2].State != "approved" {
		t.Fatalf("after one decision: %s %+v", d.Run.State, d.Actions[2])
	}
	if _, err := os.Stat(filepath.Join(h.project, "notes.txt")); err == nil {
		t.Fatal("something ran before the step was decided")
	}
	h.must(api.MethodRunsDecideAll, api.DecideAllParams{RunID: r.ID, ActionIDs: []string{patch.ID, cat.ID}}, nil)
	h.waitState(r.ID, api.RunCompleted)
	if b, _ := os.ReadFile(filepath.Join(h.project, "copia.txt")); string(b) != "hola\n" {
		t.Fatalf("copia.txt = %q", b)
	}

	// Deshacer revierte los dos archivos del parche.
	var pre api.UndoPreview
	h.must(api.MethodRunsUndoPreview, api.RunParams{RunID: r.ID}, &pre)
	if !pre.CanUndo || pre.Ready != 2 || pre.Commands != 2 {
		t.Fatalf("undo preview = %+v", pre)
	}
	var res api.UndoResult
	h.must(api.MethodRunsUndo, api.UndoParams{RunID: r.ID}, &res)
	if !res.Complete {
		t.Fatalf("undo = %+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(h.project, "main.go")); string(b) != "package main\n" {
		t.Fatalf("main.go = %q", b)
	}
	if _, err := os.Stat(filepath.Join(h.project, "notes.txt")); err == nil {
		t.Fatal("notes.txt still there")
	}
}
