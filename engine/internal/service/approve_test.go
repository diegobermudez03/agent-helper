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
// demás; runs.decide_all aprueba el resto; el comando con regla de proyecto
// no vuelve a preguntar en la tarea siguiente; la regla se lista y se quita;
// deshacer revierte cada archivo del parche.
func TestApproveStepOverSocket(t *testing.T) {
	h := newHarness(t, 0)
	script := fmt.Sprintf(`[
		{"type":"tool_calls","calls":[
			{"tool":"apply_patch","args":{"files":[
				{"path":"main.go","base_version":%q,"edits":[{"old_text":"package main","new_text":"package principal"}]},
				{"path":"notes.txt","base_version":"new","content":"hola\n"}
			]}},
			{"tool":"run_command","args":{"command":"cat notes.txt > copia.txt"}},
			{"tool":"run_command","args":{"command":"ls -1"}}
		]},
		{"type":"final","text":"Listo."}
	]`, workspace.Version([]byte("package main\n")))
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(h.base, "scripts", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("step.json", script)
	write("again.json", `[{"type":"tool_calls","calls":[{"tool":"run_command","args":{"command":"ls   -1 -a"}}]},{"type":"final","text":"ok"}]`)
	p, c := h.chat("script:step")
	r := h.startRun(c.ID, "ordena")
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
	if cat.Command == nil || cat.Command.TrustExact != "cat notes.txt > copia.txt" || cat.Command.TrustPrefix != "" ||
		ls.Command.TrustExact != "ls -1" || ls.Command.TrustPrefix != "" {
		t.Fatalf("trust options = %+v / %+v", cat.Command, ls.Command)
	}

	// Aprobar el primer comando con una regla (prefijo imposible: "ls -1"
	// no tiene subcomando) falla y no aprueba nada.
	err := h.call(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: ls.ID, Approve: true, Trust: &api.TrustParams{Match: "prefix", Scope: "project"}}, nil)
	if code(err) != api.CodeInvalid {
		t.Fatalf("prefix rule without a prefix: %v", err)
	}
	// Con la regla exacta, se aprueba; el resto sigue esperando y nada corre.
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: ls.ID, Approve: true, Trust: &api.TrustParams{Match: "exact", Scope: "project"}}, nil)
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

	// Tres aprobaciones, una sola pausa (métrica del banco, tarea 5).
	var m api.Metrics
	h.must(api.MethodMetricsGet, api.MetricsParams{ProjectID: p.ID}, &m)
	if len(m.Tasks) != 1 || m.Tasks[0].ApprovalsAsked != 3 || m.Tasks[0].ApprovalStops != 1 {
		t.Fatalf("metrics = %+v", m.Tasks)
	}

	var rules api.RulesResult
	h.must(api.MethodPermissionsRules, api.RulesParams{ProjectID: p.ID}, &rules)
	if len(rules.Rules) != 1 || rules.Rules[0].Command != "ls -1" || rules.Rules[0].Match != "exact" || rules.Rules[0].ShownDir != "." || rules.Rules[0].RunID != "" {
		t.Fatalf("rules = %+v", rules)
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

	// La regla exacta no cubre otro comando: "ls -1 -a" no es "ls -1".
	var c2 api.Chat
	h.must(api.MethodChatsCreate, api.CreateChatParams{ProjectID: p.ID, Title: "again", Provider: "script:again"}, &c2)
	r2 := h.startRun(c2.ID, "otra")
	d = h.waitState(r2.ID, api.RunAwaitingApproval)
	if d.Actions[0].AutoApproved {
		t.Fatal("a different command was approved by the rule")
	}
	h.must(api.MethodPermissionsRemoveRule, api.RemoveRuleParams{ProjectID: p.ID, RuleID: rules.Rules[0].ID}, nil)
	rules = api.RulesResult{}
	h.must(api.MethodPermissionsRules, api.RulesParams{ProjectID: p.ID}, &rules)
	if len(rules.Rules) != 0 {
		t.Fatalf("rule not removed: %+v", rules)
	}
	if err := h.call(api.MethodPermissionsRemoveRule, api.RemoveRuleParams{ProjectID: p.ID, RuleID: "rule_x"}, nil); code(err) != api.CodeNotFound {
		t.Fatalf("remove unknown: %v", err)
	}
}
