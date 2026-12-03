//go:build unix

package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fixture struct {
	root, home, outDir string
	r                  *Runner
}

// newFixture usa /bin/sh sin perfil para no depender de la shell del equipo.
func newFixture(t *testing.T, env []string) *fixture {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home, _ := filepath.EvalSymlinks(t.TempDir())
	outDir := filepath.Join(t.TempDir(), "outputs")
	if env == nil {
		env = os.Environ()
	}
	r, err := New(Config{Workdir: root, Home: home, OutputDir: outDir, Shell: "/bin/sh", Env: env})
	if err != nil {
		t.Fatal(err)
	}
	r.killWait = 300 * time.Millisecond
	return &fixture{root: root, home: home, outDir: outDir, r: r}
}

// run prepara en cur y ejecuta.
func (f *fixture) run(t *testing.T, ctx context.Context, a Args, cur string) (*Plan, string, error) {
	t.Helper()
	p, err := f.r.Prepare(a, cur)
	if err != nil {
		t.Fatalf("prepare %+v: %v", a, err)
	}
	out, err := f.r.Run(ctx, p)
	return p, out.Text, err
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

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func readPid(t *testing.T, path string) int {
	t.Helper()
	for range 150 {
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

func TestPipesRedirectionsAndExitCode(t *testing.T) {
	f := newFixture(t, nil)
	write(t, filepath.Join(f.root, "data.txt"), "b\na\nc\na\n")
	p, out, err := f.run(t, context.Background(), Args{Command: "sort data.txt | uniq -c | sort -rn | head -1 > top.txt && cat top.txt; echo to-stderr >&2; exit 3"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"(in .)", "result: exit code 3", "2 a", "to-stderr", "output_id: c"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if p.ExitCode == nil || *p.ExitCode != 3 || p.OutputID == "" {
		t.Errorf("plan = %+v", p)
	}
	if _, err := os.Stat(filepath.Join(f.root, "top.txt")); err != nil {
		t.Error("redirection did not write the file")
	}
}

func TestCdPersistsThroughEndDir(t *testing.T) {
	f := newFixture(t, nil)
	sub := filepath.Join(f.root, "app", "src")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	p, out, err := f.run(t, context.Background(), Args{Command: "cd app/src && pwd"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.EndDir != sub || p.ShownEndDir != "app/src" || !strings.Contains(out, "the working folder is now app/src") {
		t.Fatalf("end=%q shown=%q\n%s", p.EndDir, p.ShownEndDir, out)
	}
	// El siguiente comando empieza donde terminó el anterior.
	p2, out, err := f.run(t, context.Background(), Args{Command: "pwd; cd ..; exit 1"}, p.EndDir)
	if err != nil {
		t.Fatal(err)
	}
	if p2.Dir != sub || !strings.Contains(out, "(in app/src)") || !strings.Contains(out, sub) {
		t.Fatalf("%s", out)
	}
	// exit también deja la carpeta final.
	if p2.EndDir != filepath.Join(f.root, "app") {
		t.Fatalf("end after exit = %q", p2.EndDir)
	}
	// cwd explícita: relativa a la actual, ~ y absoluta.
	for _, c := range []struct{ cwd, cur, want, shown string }{
		{"..", sub, filepath.Join(f.root, "app"), "app"},
		{"~", "", f.home, "~"},
		{f.root, sub, f.root, "."},
		{"", "", f.root, "."},
	} {
		pl, err := f.r.Prepare(Args{Command: "true", Cwd: c.cwd}, c.cur)
		if err != nil || pl.Dir != c.want || pl.ShownDir != c.shown {
			t.Errorf("cwd %q: %+v %v", c.cwd, pl, err)
		}
	}
	if _, err := f.r.Prepare(Args{Command: "true", Cwd: "nope"}, ""); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing folder: %v", err)
	}
	write(t, filepath.Join(f.root, "file"), "x")
	if _, err := f.r.Prepare(Args{Command: "true", Cwd: "file"}, ""); err == nil {
		t.Error("a file was accepted as cwd")
	}
}

func TestArgumentValidation(t *testing.T) {
	f := newFixture(t, nil)
	for _, a := range []Args{
		{Command: "  "},
		{Command: "echo \x00"},
		{Command: strings.Repeat("x", MaxCommandBytes+1)},
		{Command: "true", TimeoutSeconds: -1},
		{Command: "true", TimeoutSeconds: 601},
	} {
		if _, err := f.r.Prepare(a, ""); err == nil {
			t.Errorf("%.40q: no error", a.Command)
		}
	}
}

func TestSecretsAreNotInTheEnvironment(t *testing.T) {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=/home/x", "LANG=C", "GITHUB_TOKEN=secret1", "OPENAI_API_KEY=secret2", "AWS_SECRET_ACCESS_KEY=secret3", "PAGER=less"}
	f := newFixture(t, env)
	_, out, err := f.run(t, context.Background(), Args{Command: "env"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"HOME=/home/x", "LANG=C", "PAGER=cat", "GIT_PAGER=cat"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, "secret") {
		t.Errorf("secret leaked:\n%s", out)
	}
}

func TestStdinIsEmpty(t *testing.T) {
	f := newFixture(t, nil)
	_, out, err := f.run(t, context.Background(), Args{Command: "read x; echo \"got=[$x] status=$?\"", TimeoutSeconds: 5}, "")
	if err != nil || !strings.Contains(out, "got=[] status=") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestShellChoice(t *testing.T) {
	if got := pickShell([]string{"SHELL=/bin/sh"}); got != "/bin/sh" {
		t.Errorf("SHELL=/bin/sh → %s", got)
	}
	// Una shell que no es POSIX (fish) o relativa no se usa.
	for _, s := range []string{"SHELL=/usr/local/bin/fish", "SHELL=zsh", ""} {
		if got := pickShell([]string{s}); got == "/usr/local/bin/fish" || got == "zsh" || !filepath.IsAbs(got) {
			t.Errorf("%q → %s", s, got)
		}
	}
}

// La shell real del usuario, con perfil (como la usa el motor).
func TestLoginZsh(t *testing.T) {
	if !isExec("/bin/zsh") {
		t.Skip("no zsh")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := t.TempDir() // perfil vacío: no lee el del equipo
	r, err := New(Config{Workdir: root, Home: home, OutputDir: filepath.Join(t.TempDir(), "o"), Shell: "/bin/zsh", Login: true,
		Env: []string{"PATH=/usr/bin:/bin", "HOME=" + home, "ZDOTDIR=" + home}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := r.Prepare(Args{Command: "cd d && echo $ZSH_NAME; [[ -o login ]] && echo login"}, "")
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Run(context.Background(), p)
	if err != nil || !strings.Contains(out.Text, "zsh") || !strings.Contains(out.Text, "login") || p.ShownEndDir != "d" {
		t.Fatalf("%v %+v\n%s", err, p, out.Text)
	}
}

// PathFirst gana aunque el perfil reescriba el PATH (como path_helper en
// macOS), y una ruta con espacios y comillas no rompe el guion (ADR-0031).
func TestPathFirstAfterProfile(t *testing.T) {
	if !isExec("/bin/zsh") {
		t.Skip("no zsh")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := t.TempDir()
	write(t, filepath.Join(home, ".zprofile"), "PATH=/usr/bin:/bin; export PATH\n")
	bin := filepath.Join(t.TempDir(), "Application Support", "it's", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "python3"), []byte("#!/bin/sh\necho bundled \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := New(Config{Workdir: root, Home: home, OutputDir: filepath.Join(t.TempDir(), "o"), Shell: "/bin/zsh", Login: true,
		Env: []string{"PATH=/opt/elsewhere:/usr/bin:/bin", "HOME=" + home, "ZDOTDIR=" + home}, PathFirst: []string{bin}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.Prepare(Args{Command: `python3 -c x; echo "PATH=$PATH"`}, "")
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Run(context.Background(), p)
	if err != nil || !strings.Contains(out.Text, "bundled -c x") || !strings.Contains(out.Text, "PATH="+bin+":/usr/bin:/bin") {
		t.Fatalf("%v\n%s", err, out.Text)
	}
}

// --- timeout, cancelación, árbol de procesos ----------------------------------

func TestTimeoutKillsProcessTree(t *testing.T) {
	f := newFixture(t, nil)
	pidFile := filepath.Join(t.TempDir(), "pid")
	// El hijo ignora SIGINT: hace falta el SIGKILL.
	start := time.Now()
	p, out, err := f.run(t, context.Background(), Args{Command: `trap '' INT; (trap '' INT; sleep 300) & echo $! > ` + pidFile + `; echo started; wait`, TimeoutSeconds: 1}, "")
	if err != nil {
		t.Fatal(err)
	}
	if el := time.Since(start); el > 5*time.Second {
		t.Fatalf("took %v", el)
	}
	if !strings.Contains(out, "TIMED OUT after 1s") || !strings.Contains(out, "started") || !p.TimedOut || p.ExitCode != nil {
		t.Fatalf("%+v\n%s", p, out)
	}
	waitGone(t, readPid(t, pidFile))
}

func TestCancelKillsProcessTree(t *testing.T) {
	f := newFixture(t, nil)
	pidFile := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		readPid(t, pidFile)
		cancel()
	}()
	start := time.Now()
	_, out, err := f.run(t, ctx, Args{Command: `echo partial; sleep 300 & echo $! > ` + pidFile + `; wait`}, "")
	if !errors.Is(err, ErrInterrupted) || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, "STOPPED") || !strings.Contains(out, "partial") {
		t.Fatalf("%s", out)
	}
	if el := time.Since(start); el > 3*time.Second {
		t.Fatalf("took %v", el)
	}
	waitGone(t, readPid(t, pidFile))
}

func TestBackgroundChildDoesNotHang(t *testing.T) {
	f := newFixture(t, nil)
	pidFile := filepath.Join(t.TempDir(), "pid")
	// Sale enseguida dejando un nieto con la tubería abierta.
	start := time.Now()
	_, out, err := f.run(t, context.Background(), Args{Command: `sleep 300 & echo $! > ` + pidFile + `; echo done`}, "")
	if err != nil {
		t.Fatal(err)
	}
	if el := time.Since(start); el > 3*time.Second {
		t.Fatalf("took %v", el)
	}
	if !strings.Contains(out, "exit code 0") || !strings.Contains(out, "done") {
		t.Fatalf("%s", out)
	}
	waitGone(t, readPid(t, pidFile))
}

// --- salida acotada y lectura por líneas -------------------------------------

func TestLargeOutputKeepsHeadAndTail(t *testing.T) {
	f := newFixture(t, nil)
	_, out, err := f.run(t, context.Background(), Args{Command: `i=1; while [ $i -le 3000 ]; do echo "line $i"; i=$((i+1)); done; echo boom >&2; exit 1`}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > HeadBytes+TailBytes+2048 {
		t.Fatalf("len=%d", len(out))
	}
	for _, want := range []string{"output: 3001 lines", "\nline 1\n", "\nline 40\n", "[lines 41-2851 omitted", `"start_line":41`, "\nline 3000\nboom\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in result", want)
		}
	}
	if strings.Contains(out, "\nline 41\n") || strings.Contains(out, "\nline 1500\n") {
		t.Error("the middle should not be in the result")
	}
	id := outputID(t, out)

	r, err := f.r.ReadOutput(context.Background(), ReadOutputArgs{OutputID: id})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Truncated || !strings.Contains(r.Text, "lines 1-400 of 3001") || !strings.Contains(r.Text, "1\tline 1\n") || !strings.Contains(r.Text, "start_line=401") {
		t.Fatalf("%.300s", r.Text)
	}
	r, err = f.r.ReadOutput(context.Background(), ReadOutputArgs{OutputID: id, StartLine: 1500, EndLine: 1502})
	if err != nil || r.Truncated || !strings.Contains(r.Text, "1500\tline 1500\n1501\tline 1501\n1502\tline 1502\n") {
		t.Fatalf("%v %s", err, r.Text)
	}
	for _, bad := range []ReadOutputArgs{
		{OutputID: "../../etc/passwd"},
		{OutputID: "c20260101-000000-deadbeef"},
		{OutputID: id, StartLine: 5000},
		{OutputID: id, StartLine: 10, EndLine: 5},
	} {
		if _, err := f.r.ReadOutput(context.Background(), bad); err == nil {
			t.Errorf("%+v: no error", bad)
		}
	}
}

func TestShortOutputIsComplete(t *testing.T) {
	f := newFixture(t, nil)
	_, out, err := f.run(t, context.Background(), Args{Command: "printf 'a\\nb\\n'"}, "")
	if err != nil || !strings.HasSuffix(out, "\na\nb\n") || strings.Contains(out, "omitted") {
		t.Fatalf("%v\n%s", err, out)
	}
	_, out, _ = f.run(t, context.Background(), Args{Command: "true"}, "")
	if !strings.Contains(out, "(no output)") {
		t.Fatalf("%s", out)
	}
}

func TestStoredOutputCap(t *testing.T) {
	f := newFixture(t, nil)
	f.r.maxStored = 1000
	_, out, err := f.run(t, context.Background(), Args{Command: `i=1; while [ $i -le 500 ]; do echo "line $i"; i=$((i+1)); done`}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "500 lines") || !strings.Contains(out, "only the first 1000 B were stored") || !strings.Contains(out, "line 500") {
		t.Fatalf("%s", out)
	}
	b, err := os.ReadFile(filepath.Join(f.outDir, outputID(t, out)+".log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > 1200 || !strings.Contains(string(b), "[output cut by the engine after 1000 bytes") {
		t.Fatalf("%d bytes:\n%s", len(b), b)
	}
}

func TestLongLinesAreCut(t *testing.T) {
	f := newFixture(t, nil)
	_, out, err := f.run(t, context.Background(), Args{Command: `printf 'é%.0s' $(seq 1 3000); echo; printf 'no newline at end'`}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "[line cut at 500 bytes]") || !strings.HasSuffix(out, "\nno newline at end\n") {
		t.Fatalf("%s", out)
	}
	if !json.Valid([]byte(fmt.Sprintf("%q", out))) || strings.ContainsRune(out, '�') {
		t.Error("cut line splits a rune")
	}
	r, err := f.r.ReadOutput(context.Background(), ReadOutputArgs{OutputID: outputID(t, out), EndLine: 1})
	if err != nil || !strings.Contains(r.Text, "[line cut at 2000 bytes]") || strings.ContainsRune(r.Text, '�') {
		t.Fatalf("%v %s", err, r.Text)
	}
}

func TestLongCommandIsShortenedInResult(t *testing.T) {
	f := newFixture(t, nil)
	cmd := "true #" + strings.Repeat("x", 5000)
	_, out, err := f.run(t, context.Background(), Args{Command: cmd}, "")
	if err != nil || len(out) > 3000 || !strings.Contains(out, "[command cut here") {
		t.Fatalf("%v len=%d", err, len(out))
	}
}

func TestOldOutputsArePruned(t *testing.T) {
	f := newFixture(t, nil)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.r.cfg.Now = func() time.Time { now = now.Add(time.Second); return now }
	var ids []string
	for range KeepOutputs + 3 {
		_, out, err := f.run(t, context.Background(), Args{Command: "echo x"}, "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, outputID(t, out))
	}
	entries, _ := os.ReadDir(f.outDir)
	if len(entries) != KeepOutputs {
		t.Fatalf("%d outputs kept", len(entries))
	}
	if _, err := f.r.ReadOutput(context.Background(), ReadOutputArgs{OutputID: ids[0]}); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("oldest not pruned: %v", err)
	}
	if _, err := f.r.ReadOutput(context.Background(), ReadOutputArgs{OutputID: ids[len(ids)-1]}); err != nil {
		t.Error(err)
	}
}

func TestFolderRemovedBeforeRun(t *testing.T) {
	f := newFixture(t, nil)
	d := filepath.Join(f.root, "gone")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := f.r.Prepare(Args{Command: "true", Cwd: "gone"}, "")
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(d)
	if _, err := f.r.Run(context.Background(), p); err == nil || !strings.Contains(err.Error(), "does not exist anymore") {
		t.Fatalf("err = %v", err)
	}
}
