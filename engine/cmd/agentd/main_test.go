package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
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

// Demostración de desarrollo de F0: correr las pruebas, ver el fallo,
// corregir con un parche aprobado y validar con las pruebas.
func TestRunTestsFlow(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not in PATH")
	}
	project, tmp := t.TempDir(), t.TempDir()
	src := "package calc\n\nfunc Add(a, b int) int { return a - b }\n"
	os.WriteFile(filepath.Join(project, "go.mod"), []byte("module example.com/calc\n\ngo 1.21\n"), 0o644)
	os.WriteFile(filepath.Join(project, "calc.go"), []byte(src), 0o644)
	os.WriteFile(filepath.Join(project, "calc_test.go"), []byte("package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"Add(2, 3) != 5\")\n\t}\n}\n"), 0o644)
	runTests := map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "run_tests", "args": map[string]any{"packages": []any{"./..."}}}}}
	script := writeScript(t, tmp,
		runTests,
		map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "apply_patch", "args": map[string]any{
			"path": "calc.go", "base_version": workspace.Version([]byte(src)),
			"edits": []any{map[string]any{"old_text": "a - b", "new_text": "a + b"}}}}}},
		runTests,
		map[string]any{"type": "final", "text": "Fixed Add; tests pass."},
	)
	db := filepath.Join(tmp, "agentd.db")
	r := cli(t, "", "run", "--db", db, "--project", project, "--script", script, "--approve", "yes", "fix Add")
	if r.code != exitOK {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"ok run_tests: $ go test -timeout=120s ./... (in .) result: FAILED (exit code 1)", "ok run_tests: $ go test -timeout=120s ./... (in .) result: PASSED", "Fixed Add; tests pass."} {
		if !strings.Contains(strings.Join(strings.Fields(r.out), " "), want) {
			t.Errorf("missing %q in:\n%s", want, r.out)
		}
	}
	// La salida completa queda en la carpeta del motor, no en el proyecto.
	logs, _ := filepath.Glob(filepath.Join(tmp, "outputs", "*", "*.log"))
	if len(logs) != 2 {
		t.Errorf("stored outputs: %v", logs)
	}
	entries, _ := os.ReadDir(project)
	if len(entries) != 3 {
		t.Errorf("project folder changed: %v", entries)
	}
}

func TestManualModelCorrectsPastedReply(t *testing.T) {
	project, tmp := t.TempDir(), t.TempDir()
	db := filepath.Join(tmp, "agentd.db")
	src := "package main\n\nfunc add(a, b int) int { return a - b }\n"
	os.WriteFile(filepath.Join(project, "main.go"), []byte(src), 0o644)
	patch, _ := json.Marshal(map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "apply_patch", "args": map[string]any{
		"path": "main.go", "base_version": workspace.Version([]byte(src)),
		"edits": []any{map[string]any{"old_text": "a - b", "new_text": "a + b"}}}}}})
	stdin := "Sure, I will fix it.\n\nEND\n" + // inválida: sin JSON
		"Reading first:\n```json\n{\"type\":\"tool_calls\",\"calls\":[{\"tool\":\"read_file\",\"args\":{\"path\":\"main.go\"}}]}\n```\nEND\n" +
		string(patch) + "\nEND\n" +
		`{"type":"final","text":"Fixed add."}` + "\nEND\n"

	r := cli(t, stdin, "run", "--db", db, "--project", project, "--model", "manual", "--approve", "yes", "fix add")
	if r.code != 0 {
		t.Fatalf("run: %+v", r)
	}
	// El primer prompt enseña el contrato; tras la respuesta inválida, el
	// siguiente trae la corrección para copiar de vuelta.
	for _, want := range []string{
		"COPY THIS INTO YOUR WEB CHAT", `{"type":"tool_calls"`, "read_file", "fix add",
		"Your last reply did not follow the protocol: reply contains no JSON object",
		"Results of your tool calls", "Fixed add.",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("output lacks %q:\n%s", want, r.out)
		}
	}
	got, _ := os.ReadFile(filepath.Join(project, "main.go"))
	if !strings.Contains(string(got), "a + b") {
		t.Errorf("patch not applied: %s", got)
	}
}

func TestManualModelWithoutReplyPauses(t *testing.T) {
	project, tmp := t.TempDir(), t.TempDir()
	db := filepath.Join(tmp, "agentd.db")
	r := cli(t, "", "run", "--db", db, "--project", project, "--model", "manual", "do it")
	if r.code != exitNeedsUser || !strings.Contains(r.out, "no reply was pasted") || !strings.Contains(r.out, "--model manual") {
		t.Fatalf("%+v", r)
	}
}
