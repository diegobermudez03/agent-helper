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

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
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
	code := a.main(context.Background(), withTestHome(args))
	return result{code, out.String(), errOut.String()}
}

// withTestHome añade "--home -" a los comandos que trabajan con una carpeta:
// la carpeta temporal de Windows cuelga de AppData, que el motor rechaza con
// razón como carpeta de trabajo (TASK-043).
func withTestHome(args []string) []string {
	if len(args) == 0 {
		return args
	}
	switch args[0] {
	case "run", "resume":
		return append([]string{args[0], "--home", "-"}, args[1:]...)
	}
	return args
}

func TestVersionFlag(t *testing.T) {
	r := cli(t, "", "--version")
	if r.code != 0 || !strings.HasPrefix(r.out, "agentd ") || !strings.Contains(r.out, "(protocol 4)") {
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
		{"run", "--script", "x.json", "task"}, // falta --folder
		{"run", "--folder", ".", "task"},      // falta --script
		{"run", "--folder", ".", "--script", "x", "--approve", "maybe", "t"},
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

var runIDRe = regexp.MustCompile(`run (run_[0-9a-f]{16}) \(chat (chat_[0-9a-f]{16})`)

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
	r := cli(t, "", "run", "--db", db, "--folder", project, "--script", script, "fix add")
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
	r = cli(t, "", "run", "--db", db, "--chat", chatID, "--script", script, "other")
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

// Bucle con modelo simulado (TASK-026): la IA corre un programa con
// run_command, ve el error, lo corrige con un parche y lo vuelve a correr; la
// carpeta de un cd sigue en el comando siguiente. Cada comando pasa por
// aprobación.
func TestRunCommandFlow(t *testing.T) {
	project, tmp := t.TempDir(), t.TempDir()
	src := "hola nombre\n"
	os.WriteFile(filepath.Join(project, "hello.txt"), []byte(src), 0o644)
	os.Mkdir(filepath.Join(project, "sub"), 0o755)
	cmd := func(c string) map[string]any {
		return map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "run_command", "args": map[string]any{"command": c}}}}
	}
	script := writeScript(t, tmp,
		cmd(cmdFails),
		map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "apply_patch", "args": map[string]any{
			"path": "hello.txt", "base_version": workspace.Version([]byte(src)),
			"edits": []any{map[string]any{"old_text": "nombre", "new_text": "mundo"}}}}}},
		cmd(cmdUpperFromSub),
		cmd(cmdPwd), // la terminal no guarda la carpeta (TASK-051)
		map[string]any{"type": "final", "text": "hello.txt works."},
	)
	db := filepath.Join(tmp, "agentd.db")
	r := cli(t, "", "run", "--db", db, "--project", project, "--script", script, "--approve", "yes", "run hello.py")
	if r.code != exitOK {
		t.Fatalf("%+v", r)
	}
	out := strings.Join(strings.Fields(r.out), " ")
	for _, want := range []string{"proposed command in ", "$ " + cmdFails, "approved (--approve yes)", "hello.txt works."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, r.out)
		}
	}
	// Los resultados completos que recibió la IA.
	results := commandResults(t, db, r.out)
	if len(results) != 3 {
		t.Fatalf("results: %q", results)
	}
	// status "ok" dice que el comando corrió; exit_code, cómo terminó.
	for i, want := range [][]string{
		{`"status":"ok","exit_code":1,`, `"cwd":"."`, "NameError"},
		{`"status":"ok","exit_code":0,`, `"cwd":"."`, `"output":"HOLA MUNDO\n"`},
		{`"status":"ok","exit_code":0,`, `"cwd":"."`, filepath.Base(project) + `\n"`},
	} {
		for _, w := range want {
			if !strings.Contains(results[i], w) {
				t.Errorf("result %d: missing %q in:\n%s", i, w, results[i])
			}
		}
	}
	// La salida completa queda en la carpeta del motor, no en el proyecto.
	logs, _ := filepath.Glob(filepath.Join(tmp, "outputs", "*", "*.log"))
	if len(logs) != 3 {
		t.Errorf("stored outputs: %v", logs)
	}
	entries, _ := os.ReadDir(project)
	if len(entries) != 2 {
		t.Errorf("project folder changed: %v", entries)
	}
}

// commandResults lee de la base los resultados de run_command de la
// ejecución que imprimió el CLI.
func commandResults(t *testing.T, db, out string) []string {
	t.Helper()
	id := regexp.MustCompile(`run (run_[0-9a-f]+)`).FindStringSubmatch(out)
	if id == nil {
		t.Fatalf("no run id in:\n%s", out)
	}
	st, err := store.Open(context.Background(), db, store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	acts, err := st.Actions(context.Background(), id[1])
	if err != nil {
		t.Fatal(err)
	}
	var res []string
	for _, a := range acts {
		if a.Tool != "run_command" {
			continue
		}
		var r protocol.ToolResult
		if err := json.Unmarshal([]byte(a.Result), &r); err != nil {
			t.Fatal(err)
		}
		res = append(res, a.Result)
	}
	return res
}

// Un comando rechazado no corre y la IA recibe el rechazo.
func TestRejectedCommandDoesNotRun(t *testing.T) {
	project, tmp := t.TempDir(), t.TempDir()
	script := writeScript(t, tmp,
		map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "run_command", "args": map[string]any{"command": "touch made.txt"}}}},
		map[string]any{"type": "final", "text": "ok"},
	)
	r := cli(t, "", "run", "--db", filepath.Join(tmp, "x.db"), "--project", project, "--script", script, "--approve", "no", "t")
	if r.code != exitOK || !strings.Contains(r.out, "$ touch made.txt") || !strings.Contains(r.out, "rejected (--approve no)") {
		t.Fatalf("%+v", r)
	}
	if res := commandResults(t, filepath.Join(tmp, "x.db"), r.out); len(res) != 1 || !strings.Contains(res[0], `"status":"denied","error":"The user rejected this command`) {
		t.Fatalf("results: %q", res)
	}
	if _, err := os.Stat(filepath.Join(project, "made.txt")); err == nil {
		t.Fatal("a rejected command ran")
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
		`{"type":"final","text":"Fixed add."}` + "\nEND\n" + // sin memoria tras cambiar main.go: recordatorio
		`{"type":"final","text":"Fixed add.","memory":"Goal: add suma\nState: arreglado"}` + "\nEND\n"

	r := cli(t, stdin, "run", "--db", db, "--project", project, "--model", "manual", "--approve", "yes", "fix add")
	if r.code != 0 {
		t.Fatalf("run: %+v", r)
	}
	// El primer prompt enseña el contrato; tras la respuesta en prosa, el
	// siguiente trae la corrección con las instrucciones completas
	// (TASK-050) para copiar de vuelta.
	for _, want := range []string{
		"COPY THIS INTO YOUR WEB CHAT", `{"type":"tool_calls"`, "read_file", "fix add",
		"Your last reply did not follow the agent-helper protocol (reply contains no tool calls",
		"Results of your tool calls", "Fixed add.",
		"it changed files (main.go) and your final answer has no memory",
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

// TASK-048: agentd stats resume las tareas de la base en tablas o JSON, sin
// el pedido ni las respuestas.
func TestStats(t *testing.T) {
	project, tmp := t.TempDir(), t.TempDir()
	db := filepath.Join(tmp, "agentd.db")
	if r := cli(t, "", "stats", "--db", db); r.code != exitFailed {
		t.Fatalf("missing db: %+v", r)
	}
	script := writeScript(t, tmp,
		"no es JSON",
		map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "list_dir", "args": map[string]any{"path": "."}}}},
		map[string]any{"type": "final", "text": "respuesta privada"},
	)
	if r := cli(t, "", "run", "--db", db, "--project", project, "--script", script, "tarea secreta"); r.code != exitOK {
		t.Fatalf("run: %+v", r)
	}
	r := cli(t, "", "stats", "--db", db)
	if r.code != exitOK || !strings.Contains(r.out, "| cli | - | 1 | 1 | 3 | 3.0 |") || !strings.Contains(r.out, "1 (no_json 1)") {
		t.Fatalf("stats: %+v", r)
	}
	for _, leak := range []string{"secreta", "privada", project} {
		if strings.Contains(r.out, leak) {
			t.Fatalf("stats leaks %q:\n%s", leak, r.out)
		}
	}
	r = cli(t, "", "stats", "--db", db, "--json")
	var m struct {
		Tasks []struct {
			Site         string         `json:"site"`
			Messages     int            `json:"messages"`
			FormatErrors map[string]int `json:"format_errors"`
			Actions      int            `json:"actions"`
		} `json:"tasks"`
		Totals []struct {
			Tasks int `json:"tasks"`
		} `json:"totals"`
	}
	if err := json.Unmarshal([]byte(r.out), &m); err != nil || r.code != exitOK {
		t.Fatalf("json: %v, %+v", err, r)
	}
	if len(m.Tasks) != 1 || m.Tasks[0].Site != "cli" || m.Tasks[0].Messages != 3 || m.Tasks[0].FormatErrors["no_json"] != 1 || m.Tasks[0].Actions != 1 || m.Totals[0].Tasks != 1 {
		t.Fatalf("json = %+v", m)
	}
	if r := cli(t, "", "stats", "--db", db, "--chat", "chat_x"); r.code != exitFailed {
		t.Fatalf("unknown chat: %+v", r)
	}
	if r := cli(t, "", "stats", "--db", db, "extra"); r.code != exitUsage {
		t.Fatalf("extra arg: %+v", r)
	}
}
