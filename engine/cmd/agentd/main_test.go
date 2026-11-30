package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

type result struct {
	code        int
	out, errOut string
}

func cli(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	a := &app{stdin: strings.NewReader(stdin), stdout: &out, stderr: &errOut}
	code := a.main(context.Background(), args)
	return result{code, out.String(), errOut.String()}
}

func TestVersionFlag(t *testing.T) {
	r := cli(t, "", "--version")
	if r.code != 0 || !strings.HasPrefix(r.out, "agentd ") || !strings.Contains(r.out, "(protocol 1)") {
		t.Fatalf("%+v", r)
	}
}

func TestNoArgsShowsUsage(t *testing.T) {
	r := cli(t, "")
	if r.code != exitUsage || !strings.Contains(r.errOut, "agentd run") {
		t.Fatalf("%+v", r)
	}
	for _, args := range [][]string{
		{"bogus"},
		{"run", "--script", "x.json", "task"}, // falta --project
		{"run", "--project", ".", "task"},     // falta --script
		{"run", "--project", ".", "--script", "x", "--approve", "maybe", "t"},
		{"resume", "--script", "x.json"}, // falta el id
		{"resolve", "--action", "a", "--outcome", "maybe", "run_x"},
		{"status"},
	} {
		if r := cli(t, "", args...); r.code != exitUsage {
			t.Errorf("%v: code %d, %+v", args, r.code, r)
		}
	}
}

func writeScript(t *testing.T, dir string, items ...any) string {
	t.Helper()
	b, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "script.json")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

var runIDRe = regexp.MustCompile(`run (run_[0-9a-f]{16}) \(project \S+, chat (chat_[0-9a-f]{16})`)

func TestRunApproveResumeStatus(t *testing.T) {
	project, tmp := t.TempDir(), t.TempDir()
	db := filepath.Join(tmp, "agentd.db")
	src := "package main\n\nfunc add(a, b int) int { return a - b }\n"
	os.WriteFile(filepath.Join(project, "main.go"), []byte(src), 0o644)
	script := writeScript(t, tmp,
		map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "read_file", "args": map[string]any{"path": "main.go"}}}},
		"Let me patch it.", // no cumple el contrato: corrección
		map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "apply_patch", "args": map[string]any{
			"path": "main.go", "base_version": workspace.Version([]byte(src)),
			"edits": []any{map[string]any{"old_text": "a - b", "new_text": "a + b"}}}}}},
		map[string]any{"type": "final", "text": "Fixed add."},
	)

	// Sin respuesta en stdin: queda esperando aprobación.
	r := cli(t, "", "run", "--db", db, "--project", project, "--script", script, "fix add")
	if r.code != exitNeedsUser || !strings.Contains(r.out, "+func add(a, b int) int { return a + b }") ||
		!strings.Contains(r.out, "invalid model reply") || !strings.Contains(r.out, "still waiting") {
		t.Fatalf("run: %+v", r)
	}
	m := runIDRe.FindStringSubmatch(r.out)
	if m == nil {
		t.Fatalf("no run id in %q", r.out)
	}
	runID, chatID := m[1], m[2]

	// El chat ya tiene una ejecución activa.
	r = cli(t, "", "run", "--db", db, "--project", project, "--chat", chatID, "--script", script, "other")
	if r.code != exitFailed || !strings.Contains(r.errOut, "active run") {
		t.Fatalf("busy chat: %+v", r)
	}

	// Aprobar con "y": se aplica el parche y el guion termina (final).
	r = cli(t, "y\n", "resume", "--db", db, "--script", script, runID)
	if r.code != exitOK || !strings.Contains(r.out, "Fixed add.") {
		t.Fatalf("resume: %+v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(project, "main.go")); !strings.Contains(string(b), "a + b") {
		t.Fatalf("file: %s", b)
	}

	r = cli(t, "", "status", "--db", db, runID)
	for _, want := range []string{"state:   completed", "apply_patch", "awaiting_approval", "final:   Fixed add.", "steps:   4"} {
		if !strings.Contains(r.out, want) {
			t.Fatalf("status missing %q: %s", want, r.out)
		}
	}
	// Una ejecución terminada no se cancela.
	if r := cli(t, "", "cancel", "--db", db, runID); r.code != exitFailed || !strings.Contains(r.errOut, "finished") {
		t.Fatalf("cancel finished: %+v", r)
	}
}

func TestRejectCancelAndPause(t *testing.T) {
	project, tmp := t.TempDir(), t.TempDir()
	db := filepath.Join(tmp, "agentd.db")
	os.WriteFile(filepath.Join(project, "a.txt"), []byte("one\n"), 0o644)
	patch := map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "apply_patch", "args": map[string]any{
		"path": "a.txt", "base_version": workspace.Version([]byte("one\n")),
		"edits": []any{map[string]any{"old_text": "one", "new_text": "two"}}}}}}

	// --approve no: se rechaza y el guion se acaba → pausa por error del modelo.
	script := writeScript(t, tmp, patch)
	r := cli(t, "", "run", "--db", db, "--project", project, "--script", script, "--approve", "no", "t")
	if r.code != exitNeedsUser || !strings.Contains(r.out, "run paused: model_error") || !strings.Contains(r.out, "denied apply_patch") {
		t.Fatalf("reject: %+v", r)
	}
	runID := runIDRe.FindStringSubmatch(r.out)[1]
	if b, _ := os.ReadFile(filepath.Join(project, "a.txt")); string(b) != "one\n" {
		t.Fatal("rejected patch written")
	}
	if r := cli(t, "", "cancel", "--db", db, runID); r.code != exitOK {
		t.Fatalf("cancel: %+v", r)
	}
	if r := cli(t, "", "resume", "--db", db, "--script", script, runID); r.code != exitCancelled {
		t.Fatalf("resume cancelled: %+v", r)
	}
	if r := cli(t, "", "status", "--db", db, runID); !strings.Contains(r.out, "cancelled_by_user") {
		t.Fatalf("status: %+v", r)
	}
	if r := cli(t, "", "resolve", "--db", db, "--action", "act_x", "--outcome", "applied", runID); r.code != exitFailed {
		t.Fatalf("resolve on cancelled run: %+v", r)
	}
}

func TestStepLimitFails(t *testing.T) {
	project, tmp := t.TempDir(), t.TempDir()
	call := map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "list_dir"}}}
	script := writeScript(t, tmp, call, call, call)
	r := cli(t, "", "run", "--db", filepath.Join(tmp, "x.db"), "--project", project, "--script", script, "--max-steps", "2", "t")
	if r.code != exitFailed || !strings.Contains(r.out, "run failed: limit_steps") {
		t.Fatalf("%+v", r)
	}
}
