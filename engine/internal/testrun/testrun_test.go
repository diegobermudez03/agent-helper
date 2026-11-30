//go:build unix

package testrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

type fixture struct {
	root, outDir string
	ws           *workspace.Workspace
	tr           *Tester
}

func newFixture(t *testing.T, goBin string, env []string) *fixture {
	t.Helper()
	root := t.TempDir()
	ws, err := workspace.New([]workspace.RootSpec{{Name: "project", Path: root}}, workspace.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	outDir := filepath.Join(t.TempDir(), "outputs")
	if env == nil {
		env = os.Environ()
	}
	tr, err := New(Config{Workspace: ws, OutputDir: outDir, GoBin: goBin, Env: env})
	if err != nil {
		t.Fatal(err)
	}
	tr.killWait = 300 * time.Millisecond
	return &fixture{root: root, outDir: outDir, ws: ws, tr: tr}
}

// fakeGo escribe un ejecutable sh que hace de "go".
func fakeGo(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh scripts")
	}
	p := filepath.Join(t.TempDir(), "go")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func outputID(t *testing.T, text string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, "output_id: ")
	if !ok {
		t.Fatalf("no output_id in:\n%s", text)
	}
	id, _, _ := strings.Cut(rest, "\n")
	return id
}

func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

func readPid(t *testing.T, path string) int {
	t.Helper()
	for range 100 {
		b, err := os.ReadFile(path)
		if err == nil && len(strings.TrimSpace(string(b))) > 0 {
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("pid file not written")
	return 0
}

// waitGone espera a que el proceso desaparezca (puede quedar zombi unos ms
// hasta que launchd/init lo recoja).
func waitGone(t *testing.T, pid int) {
	t.Helper()
	for range 100 {
		if !alive(pid) {
			return
		}
		out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
		if strings.HasPrefix(strings.TrimSpace(string(out)), "Z") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("process %d is still alive", pid)
}

// --- go test real ------------------------------------------------------------

func TestRealGoTest(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not in PATH")
	}
	f := newFixture(t, "", nil)
	write(t, filepath.Join(f.root, "go.mod"), "module example.com/calc\n\ngo 1.21\n")
	write(t, filepath.Join(f.root, "calc.go"), "package calc\n\nfunc Add(a, b int) int { return a - b }\n")
	write(t, filepath.Join(f.root, "calc_test.go"), `package calc

import "testing"

func TestAdd(t *testing.T) {
	if got := Add(2, 3); got != 5 {
		t.Fatalf("Add(2, 3) = %d, want 5", got)
	}
}

func TestOther(t *testing.T) {}
`)
	write(t, filepath.Join(f.root, "util", "util.go"), "package util\n")

	out, err := f.tr.RunTests(context.Background(), Args{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"$ go test -timeout=120s ./...", "result: FAILED (exit code 1)", "--- FAIL: TestAdd", "Add(2, 3) = -1, want 5", "packages: 0 ok, 1 without tests"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("missing %q in:\n%s", want, out.Text)
		}
	}
	id := outputID(t, out.Text)
	full, err := os.ReadFile(filepath.Join(f.outDir, id+".log"))
	if err != nil || !strings.Contains(string(full), "--- FAIL: TestAdd") {
		t.Fatalf("stored output: %v\n%s", err, full)
	}
	if fi, _ := os.Stat(filepath.Join(f.outDir, id+".log")); fi.Mode().Perm() != 0o600 {
		t.Errorf("output mode %v", fi.Mode().Perm())
	}

	// Arreglar y correr solo TestAdd, verboso.
	write(t, filepath.Join(f.root, "calc.go"), "package calc\n\nfunc Add(a, b int) int { return a + b }\n")
	out, err = f.tr.RunTests(context.Background(), Args{Packages: []string{"."}, Run: "^TestAdd$", Verbose: true, TimeoutSeconds: 60})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"$ go test -timeout=60s -v -run=^TestAdd$ .", "result: PASSED (exit code 0)", "--- PASS: TestAdd"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("missing %q in:\n%s", want, out.Text)
		}
	}
	if strings.Contains(out.Text, "TestOther") {
		t.Errorf("-run not applied:\n%s", out.Text)
	}

	// Error de compilación: el resumen muestra el paquete.
	write(t, filepath.Join(f.root, "calc.go"), "package calc\n\nfunc Add(a, b int) int { return a + c }\n")
	out, err = f.tr.RunTests(context.Background(), Args{Packages: []string{"."}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "FAILED") || !strings.Contains(out.Text, "undefined: c") || !strings.Contains(out.Text, "[build failed]") {
		t.Errorf("build error:\n%s", out.Text)
	}
}

// --- validación ----------------------------------------------------------------

func TestArgumentValidation(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	f := newFixture(t, fakeGo(t, "touch "+marker), nil)
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(f.root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.root, "out")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(f.root, ".ssh"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(f.root, "file.go"), "package x\n")

	cases := []struct {
		name   string
		args   Args
		denied bool
		want   string
	}{
		{"runner not allowed", Args{Runner: "sh"}, false, "not allowed"},
		{"flag as package", Args{Packages: []string{"-exec=/bin/sh"}}, false, "must start with ./"},
		{"import path", Args{Packages: []string{"example.com/x"}}, false, "must start with ./"},
		{"dotdot package", Args{Packages: []string{"./../x"}}, false, "invalid path component"},
		{"dotdot in middle", Args{Packages: []string{"./sub/../../x/..."}}, false, "invalid path component"},
		{"absolute dir", Args{Dir: "/etc"}, true, "absolute"},
		{"escaping dir", Args{Dir: "../"}, true, "escapes"},
		{"symlink out as dir", Args{Dir: "out"}, true, "outside"},
		{"symlink out as package", Args{Packages: []string{"./out/..."}}, true, "outside"},
		{"secret dir", Args{Packages: []string{"./.ssh"}}, false, "invalid path component"},
		{"secret as dir", Args{Dir: ".ssh"}, true, "secrets"},
		{"missing package", Args{Packages: []string{"./nope/..."}}, false, "no such file"},
		{"file as dir", Args{Dir: "file.go"}, false, "not a directory"},
		{"too many packages", Args{Packages: make([]string, MaxPackages+1)}, false, "at most"},
		{"timeout too big", Args{TimeoutSeconds: 601}, false, "timeout_seconds"},
		{"run with newline", Args{Run: "a\nb"}, false, "one line"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := f.tr.RunTests(context.Background(), c.args)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if workspace.IsDenied(err) != c.denied {
				t.Errorf("denied = %v, want %v (%v)", workspace.IsDenied(err), c.denied, err)
			}
			if strings.Contains(err.Error(), f.root) || strings.Contains(err.Error(), outside) {
				t.Errorf("error leaks an absolute path: %v", err)
			}
		})
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the command ran despite invalid arguments")
	}
}

func TestSchemaRejectsOtherCommands(t *testing.T) {
	f := newFixture(t, fakeGo(t, "echo hi"), nil)
	reg := tools.NewRegistry()
	if err := f.tr.Register(reg); err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{
		`{"runner":"bash"}`,
		`{"command":"rm -rf /"}`,
		`{"packages":"./..."}`,
		`{"timeout_seconds":0}`,
	} {
		_, err := reg.Execute(context.Background(), "run_tests", json.RawMessage(args))
		var ae *tools.ArgsError
		if !errors.As(err, &ae) {
			t.Errorf("%s: err = %v, want ArgsError", args, err)
		}
	}
	out, err := reg.Execute(context.Background(), "run_tests", json.RawMessage(`{"runner":"go","timeout_seconds":30.0}`))
	if err != nil || !strings.Contains(out.Text, "PASSED") {
		t.Fatalf("%v\n%s", err, out.Text)
	}
}

func TestArgvAndWorkingDir(t *testing.T) {
	f := newFixture(t, fakeGo(t, `pwd; for a in "$@"; do echo "arg[$a]"; done`), nil)
	if err := os.MkdirAll(filepath.Join(f.root, "mod", "pkg", "a b"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := f.tr.RunTests(context.Background(), Args{Dir: "mod", Packages: []string{"./pkg/...", "."}, Run: "Test X|$(touch y)", Verbose: true, TimeoutSeconds: 5})
	if err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(filepath.Join(f.root, "mod"))
	for _, want := range []string{"arg[test]", "arg[-timeout=5s]", "arg[-v]", "arg[-run=Test X|$(touch y)]", "arg[./pkg/...]", "arg[.]", "(in mod)"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("missing %q in:\n%s", want, out.Text)
		}
	}
	if !strings.Contains(out.Text, real) && !strings.Contains(out.Text, filepath.Join(f.root, "mod")) {
		t.Errorf("wrong working dir:\n%s", out.Text)
	}
	if _, err := os.Stat(filepath.Join(f.root, "mod", "y")); err == nil {
		t.Error("an argument was interpreted by a shell")
	}
}

func TestEnvIsFiltered(t *testing.T) {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=/home/x", "GOFLAGS=-mod=mod", "LC_ALL=C",
		"GITHUB_TOKEN=ghp_secret", "AWS_SECRET_ACCESS_KEY=aws_secret", "GOOGLE_API_KEY=g_secret", "OPENAI_API_KEY=sk_secret", "BROKEN"}
	f := newFixture(t, fakeGo(t, "env"), env)
	out, err := f.tr.RunTests(context.Background(), Args{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"HOME=/home/x", "GOFLAGS=-mod=mod", "LC_ALL=C"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out.Text, "secret") {
		t.Errorf("secret leaked:\n%s", out.Text)
	}
}

// --- timeout, cancelación, árbol de procesos ----------------------------------

func TestTimeoutKillsProcessTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	// El hijo ignora SIGINT: hace falta el SIGKILL.
	f := newFixture(t, fakeGo(t, `trap '' INT; (trap '' INT; sleep 300) & echo $! > `+pidFile+`; echo started; wait`), nil)
	start := time.Now()
	out, err := f.tr.RunTests(context.Background(), Args{TimeoutSeconds: 1})
	if err != nil {
		t.Fatal(err)
	}
	if el := time.Since(start); el > 5*time.Second {
		t.Fatalf("took %v", el)
	}
	if !strings.Contains(out.Text, "TIMED OUT after 1s") || !strings.Contains(out.Text, "started") {
		t.Fatalf("%s", out.Text)
	}
	waitGone(t, readPid(t, pidFile))
}

func TestCancelKillsProcessTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	f := newFixture(t, fakeGo(t, `sleep 300 & echo $! > `+pidFile+`; wait`), nil)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		readPid(t, pidFile)
		cancel()
	}()
	start := time.Now()
	_, err := f.tr.RunTests(ctx, Args{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if el := time.Since(start); el > 3*time.Second {
		t.Fatalf("took %v", el)
	}
	waitGone(t, readPid(t, pidFile))
}

func TestBackgroundChildDoesNotHang(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	// Sale enseguida dejando un nieto con la tubería abierta.
	f := newFixture(t, fakeGo(t, `sleep 300 & echo $! > `+pidFile+`; echo done; exit 3`), nil)
	start := time.Now()
	out, err := f.tr.RunTests(context.Background(), Args{})
	if err != nil {
		t.Fatal(err)
	}
	if el := time.Since(start); el > 3*time.Second {
		t.Fatalf("took %v", el)
	}
	if !strings.Contains(out.Text, "FAILED (exit code 3)") || !strings.Contains(out.Text, "done") {
		t.Fatalf("%s", out.Text)
	}
	waitGone(t, readPid(t, pidFile))
}

// --- salida acotada y lectura por ventanas ------------------------------------

func TestLargeOutputIsBoundedAndReadable(t *testing.T) {
	f := newFixture(t, fakeGo(t, `i=1; while [ $i -le 3000 ]; do echo "line $i"; i=$((i+1)); done; echo "--- FAIL: TestBig (0.00s)"; echo FAIL; exit 1`), nil)
	out, err := f.tr.RunTests(context.Background(), Args{})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || len(out.Text) > TailBytes+SummaryBytes+1024 {
		t.Fatalf("truncated=%v len=%d", out.Truncated, len(out.Text))
	}
	for _, want := range []string{"output: 3002 lines", "3001\t--- FAIL: TestBig", "3002\tFAIL", "2900\tline 2900", "[earlier lines 1-"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("missing %q in result", want)
		}
	}
	if strings.Contains(out.Text, "\tline 1\n") {
		t.Error("head should not be in the result")
	}
	id := outputID(t, out.Text)

	r, err := f.tr.ReadOutput(context.Background(), ReadOutputArgs{OutputID: id})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Truncated || !strings.Contains(r.Text, "lines 1-400 of 3002") || !strings.Contains(r.Text, "1\tline 1\n") || !strings.Contains(r.Text, "start_line=401") {
		t.Fatalf("%.300s", r.Text)
	}
	r, err = f.tr.ReadOutput(context.Background(), ReadOutputArgs{OutputID: id, StartLine: 1500, EndLine: 1502})
	if err != nil || r.Truncated || !strings.Contains(r.Text, "1500\tline 1500\n1501\tline 1501\n1502\tline 1502\n") {
		t.Fatalf("%v %s", err, r.Text)
	}
	for _, bad := range []ReadOutputArgs{
		{OutputID: "../../etc/passwd"},
		{OutputID: "t20260101-000000-deadbeef"},
		{OutputID: id, StartLine: 5000},
		{OutputID: id, StartLine: 10, EndLine: 5},
	} {
		if _, err := f.tr.ReadOutput(context.Background(), bad); err == nil {
			t.Errorf("%+v: no error", bad)
		}
	}
}

func TestStoredOutputCap(t *testing.T) {
	f := newFixture(t, fakeGo(t, `i=1; while [ $i -le 500 ]; do echo "line $i"; i=$((i+1)); done`), nil)
	f.tr.maxStored = 1000
	out, err := f.tr.RunTests(context.Background(), Args{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "500 lines") || !strings.Contains(out.Text, "only the first 1000 B were stored") || !strings.Contains(out.Text, "500\tline 500") {
		t.Fatalf("%s", out.Text)
	}
	b, err := os.ReadFile(filepath.Join(f.outDir, outputID(t, out.Text)+".log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > 1200 || !strings.Contains(string(b), "[output cut by the engine after 1000 bytes") {
		t.Fatalf("%d bytes:\n%s", len(b), b)
	}
}

func TestLongLinesAreCut(t *testing.T) {
	f := newFixture(t, fakeGo(t, `printf 'é%.0s' $(seq 1 3000); echo; printf 'no newline at end'`), nil)
	out, err := f.tr.RunTests(context.Background(), Args{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "[line cut at 500 bytes]") || !strings.Contains(out.Text, "2\tno newline at end") {
		t.Fatalf("%s", out.Text)
	}
	if !json.Valid([]byte(fmt.Sprintf("%q", out.Text))) || strings.ContainsRune(out.Text, '�') {
		t.Error("cut line splits a rune")
	}
	r, err := f.tr.ReadOutput(context.Background(), ReadOutputArgs{OutputID: outputID(t, out.Text), EndLine: 1})
	if err != nil || !strings.Contains(r.Text, "[line cut at 2000 bytes]") || strings.ContainsRune(r.Text, '�') {
		t.Fatalf("%v %s", err, r.Text)
	}
}

func TestOldOutputsArePruned(t *testing.T) {
	f := newFixture(t, fakeGo(t, "echo x"), nil)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.tr.cfg.Now = func() time.Time { now = now.Add(time.Second); return now }
	var ids []string
	for range KeepOutputs + 3 {
		out, err := f.tr.RunTests(context.Background(), Args{})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, outputID(t, out.Text))
	}
	entries, _ := os.ReadDir(f.outDir)
	if len(entries) != KeepOutputs {
		t.Fatalf("%d outputs kept", len(entries))
	}
	if _, err := f.tr.ReadOutput(context.Background(), ReadOutputArgs{OutputID: ids[0]}); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("oldest not pruned: %v", err)
	}
	if _, err := f.tr.ReadOutput(context.Background(), ReadOutputArgs{OutputID: ids[len(ids)-1]}); err != nil {
		t.Error(err)
	}
}

func TestMissingGo(t *testing.T) {
	f := newFixture(t, "", []string{"PATH=" + t.TempDir()})
	if _, err := f.tr.RunTests(context.Background(), Args{}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v", err)
	}
}
