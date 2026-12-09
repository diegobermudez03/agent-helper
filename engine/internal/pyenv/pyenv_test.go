package pyenv

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeUV imita uv y el Python del entorno sin red: crea lo que crearían y
// registra cada llamada.
type fakeUV struct {
	t     *testing.T
	mu    sync.Mutex
	calls []string
	// fail hace fallar la fase dada con esa salida.
	fail   Phase
	output string
	// block, si no es nil, detiene la descarga de Python hasta cerrarlo (o
	// hasta que se cancele el contexto).
	block chan struct{}
}

func (f *fakeUV) run(ctx context.Context, name string, args, env []string) ([]byte, error) {
	f.mu.Lock()
	// Sin la extensión del ejecutable: en Windows serían uv.exe y
	// python.exe (TASK-043).
	base := filepath.Base(name)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	f.calls = append(f.calls, base+" "+strings.Join(args, " "))
	f.mu.Unlock()
	for _, want := range []string{"UV_CACHE_DIR=", "UV_PYTHON_INSTALL_DIR=", "UV_NO_CONFIG=1", "UV_PYTHON_PREFERENCE=only-managed"} {
		if !slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, want) }) {
			f.t.Errorf("%s %v: env without %s", name, args, want)
		}
	}
	phase := PhaseCheck
	switch {
	case len(args) >= 2 && args[0] == "python" && args[1] == "install":
		phase = PhasePython
	case len(args) >= 1 && args[0] == "venv":
		phase = PhaseVenv
	case len(args) >= 2 && args[0] == "pip" && args[1] == "install":
		phase = PhasePackages
	}
	if phase == PhasePython && f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return []byte("interrupted"), ctx.Err()
		}
	}
	if phase == f.fail {
		return []byte(f.output), errors.New("exit status 2")
	}
	switch phase {
	case PhaseVenv:
		dir := args[len(args)-1]
		if err := os.MkdirAll(filepath.Dir(venvPython(dir)), 0o755); err != nil {
			return nil, err
		}
		if err := writeFakePython(venvPython(dir)); err != nil {
			return nil, err
		}
	case PhasePackages:
		req := args[len(args)-1]
		b, err := os.ReadFile(req)
		if err != nil || string(b) != string(requirements) {
			f.t.Errorf("pip install -r %s: %v (same content: %v)", req, err, string(b) == string(requirements))
		}
		for _, flag := range []string{"--require-hashes", "--only-binary"} {
			if !slices.Contains(args, flag) {
				f.t.Errorf("pip install without %s: %v", flag, args)
			}
		}
	case PhaseCheck:
		if !strings.Contains(args[len(args)-1], "import platform, openpyxl") {
			f.t.Errorf("check script: %q", args[len(args)-1])
		}
		return []byte("3.13.9\n"), nil
	}
	return []byte("ok"), nil
}

func (f *fakeUV) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func newEnv(t *testing.T, dir string, f *fakeUV) *Env {
	t.Helper()
	return New(Config{UV: filepath.Join("/opt/kit", uvName), Dir: dir, Env: []string{"PATH=/usr/bin:/bin"}, Run: f.run, Logf: t.Logf})
}

func readShim(t *testing.T, e *Env, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(e.BinDir(), shimFile(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUnavailableWithoutUV(t *testing.T) {
	e := New(Config{Dir: t.TempDir()})
	e.Start(context.Background())
	e.Wait()
	if st := e.Status(); st.State != StateUnavailable || st.Usable {
		t.Fatalf("status = %+v", st)
	}
	if e.BinDir() != "" || e.Vars() != nil {
		t.Fatalf("bin %q vars %v", e.BinDir(), e.Vars())
	}
	if err := e.Repair(context.Background()); err == nil {
		t.Fatal("repair without uv: want error")
	}
}

func TestPrepareAndReuse(t *testing.T) {
	dir := t.TempDir()
	f := &fakeUV{t: t}
	e := newEnv(t, dir, f)
	if st := e.Status(); st.State != StateMissing || st.Usable {
		t.Fatalf("before start: %+v", st)
	}
	// Antes de prepararse, python3 avisa en vez de caer en el del sistema.
	if s := readShim(t, e, "python3"); !strings.Contains(s, "still being installed") {
		t.Fatalf("python3 before start:\n%s", s)
	}
	e.Start(context.Background())
	e.Wait()
	st := e.Status()
	if st.State != StateReady || !st.Usable || st.Version != "3.13.9" || st.Error != "" {
		t.Fatalf("after prepare: %+v", st)
	}
	want := []string{"uv python install " + Python, "uv venv --seed --python " + Python}
	if len(f.calls) != 4 || f.calls[0] != want[0] || !strings.HasPrefix(f.calls[1], want[1]) || !strings.HasPrefix(f.calls[2], "uv pip install --python") || !strings.HasPrefix(f.calls[3], "python -c") {
		t.Fatalf("calls:\n%s", strings.Join(f.calls, "\n"))
	}
	envDir := filepath.Join(dir, "envs", Key())
	if s := readShim(t, e, "python3"); !strings.Contains(s, venvPython(envDir)) {
		t.Fatalf("python3 shim:\n%s", s)
	}
	if s := readShim(t, e, "pip"); !strings.Contains(s, venvPython(envDir)) || !strings.Contains(s, "pip") {
		t.Fatalf("pip shim:\n%s", s)
	}
	if s := readShim(t, e, "uvx"); !strings.Contains(s, filepath.Join("/opt/kit", uvxName)) {
		t.Fatalf("uvx shim:\n%s", s)
	}

	// Otro arranque con el mismo entorno: listo sin llamar a uv.
	f2 := &fakeUV{t: t}
	e2 := newEnv(t, dir, f2)
	e2.Start(context.Background())
	e2.Wait()
	if st := e2.Status(); st.State != StateReady || st.Version != "3.13.9" || f2.count() != 0 {
		t.Fatalf("second start: %+v, calls %v", st, f2.calls)
	}
}

func TestNetworkErrorAndRepair(t *testing.T) {
	dir := t.TempDir()
	f := &fakeUV{t: t, fail: PhasePython, output: "error: Failed to download https://example.invalid/cpython.tar.gz\n  Caused by: dns error: failed to lookup address information"}
	e := newEnv(t, dir, f)
	e.Start(context.Background())
	e.Wait()
	st := e.Status()
	if st.State != StateError || !st.Network || !strings.Contains(st.Error, "no internet connection while downloading Python") || st.Usable {
		t.Fatalf("status = %+v", st)
	}
	if !strings.Contains(st.Detail, "dns error") {
		t.Fatalf("detail = %q", st.Detail)
	}
	if s := readShim(t, e, "python3"); !strings.Contains(s, "no internet connection") || !strings.Contains(s, "Repair") {
		t.Fatalf("python3 shim after error:\n%s", s)
	}
	// Con red, Reparar lo deja listo.
	f.fail = ""
	if err := e.Repair(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	if st := e.Status(); st.State != StateReady || st.Network || st.Error != "" {
		t.Fatalf("after repair: %+v", st)
	}
}

// Reparar un entorno listo lo rehace: mientras tanto python3 avisa en vez de
// apuntar a la carpeta que se está borrando.
func TestRepairReadyEnv(t *testing.T) {
	f := &fakeUV{t: t}
	e := newEnv(t, t.TempDir(), f)
	e.Start(context.Background())
	e.Wait()
	f.block = make(chan struct{})
	if err := e.Repair(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := e.Status(); st.State != StatePreparing || st.Usable || st.Version != "" {
		t.Fatalf("while repairing: %+v", st)
	}
	if s := readShim(t, e, "python3"); !strings.Contains(s, "still being installed") {
		t.Fatalf("python3 while repairing:\n%s", s)
	}
	close(f.block)
	e.Wait()
	if st := e.Status(); st.State != StateReady || !st.Usable || st.Version != "3.13.9" {
		t.Fatalf("after repair: %+v", st)
	}
}

func TestOtherFailureIsNotNetwork(t *testing.T) {
	f := &fakeUV{t: t, fail: PhasePackages, output: "error: Because there is no version of lxml==6.2.1 for this platform..."}
	e := newEnv(t, t.TempDir(), f)
	e.Start(context.Background())
	e.Wait()
	if st := e.Status(); st.State != StateError || st.Network || !strings.Contains(st.Error, "installing the libraries") {
		t.Fatalf("status = %+v", st)
	}
}

func TestOtherVersionIsRebuilt(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "envs", "0123456789abcdef")
	if err := os.MkdirAll(filepath.Join(old, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(readyMark{Key: "0123456789abcdef", Python: "3.12.4", Created: time.Now()})
	if err := os.WriteFile(filepath.Join(old, "ready.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	// Restos de un intento a medias de otra versión: se borran al arrancar.
	partial := filepath.Join(dir, "envs", "fedcba9876543210")
	if err := os.MkdirAll(partial, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fakeUV{t: t, block: make(chan struct{})}
	e := newEnv(t, dir, f)
	if _, err := os.Stat(partial); !os.IsNotExist(err) {
		t.Fatalf("partial env not removed: %v", err)
	}
	// Mientras se prepara el nuevo, el anterior sigue en uso.
	e.Start(context.Background())
	st := e.Status()
	if st.State != StatePreparing || !st.Usable || st.Version != "3.12.4" || st.Phase != PhasePython || st.Step != 1 || st.Steps != 4 {
		t.Fatalf("while preparing: %+v", st)
	}
	if s := readShim(t, e, "python3"); !strings.Contains(s, venvPython(old)) {
		t.Fatalf("python3 shim while preparing:\n%s", s)
	}
	close(f.block)
	e.Wait()
	if st := e.Status(); st.State != StateReady || st.Version != "3.13.9" {
		t.Fatalf("after prepare: %+v", st)
	}
	if s := readShim(t, e, "python3"); !strings.Contains(s, venvPython(filepath.Join(dir, "envs", Key()))) {
		t.Fatalf("python3 shim after prepare:\n%s", s)
	}
	// El anterior se borra en el siguiente arranque (ahora podría estar en uso).
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("old env removed while the engine runs: %v", err)
	}
	newEnv(t, dir, &fakeUV{t: t})
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old env not removed on the next start: %v", err)
	}
}

func TestInterruptedByShutdown(t *testing.T) {
	f := &fakeUV{t: t, block: make(chan struct{})}
	e := newEnv(t, t.TempDir(), f)
	ctx, cancel := context.WithCancel(context.Background())
	e.Start(ctx)
	cancel()
	e.Wait()
	if st := e.Status(); st.State != StateError || !strings.Contains(st.Error, "interrupted") {
		t.Fatalf("status = %+v", st)
	}
}

func TestRequirementsPinLibraries(t *testing.T) {
	text := string(requirements)
	for _, l := range Libraries {
		re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(l.Name) + `==[0-9.]+ \\\n    --hash=sha256:[0-9a-f]{64}`)
		if !re.MatchString(text) {
			t.Errorf("requirements.txt does not pin %s with hashes", l.Name)
		}
	}
	// Todo requisito va fijado con == y con hash (uv --require-hashes).
	for _, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "    --hash=") {
			continue
		}
		if !regexp.MustCompile(`^[a-z0-9-]+==[0-9.]+ \\$`).MatchString(line) {
			t.Errorf("unexpected line: %q", line)
		}
	}
}
