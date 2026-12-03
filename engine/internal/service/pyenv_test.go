//go:build !windows

package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/pyenv"
)

// fakeKit es una instalación con un uv simulado: uv y uvx son guiones que
// se presentan, y la preparación (Run) crea un entorno cuyo python responde
// "bundled". offline hace fallar la descarga como sin red.
type fakeKit struct {
	uv      string
	offline atomic.Bool
}

func newFakeKit(t *testing.T, dir string) *fakeKit {
	t.Helper()
	k := &fakeKit{uv: filepath.Join(dir, "kit", "uv")}
	if err := os.MkdirAll(filepath.Dir(k.uv), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"uv", "uvx"} {
		writeFile(t, filepath.Join(dir, "kit", n), "#!/bin/sh\necho fake "+n+" \"$@\"\n")
		if err := os.Chmod(filepath.Join(dir, "kit", n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return k
}

func (k *fakeKit) run(_ context.Context, name string, args, _ []string) ([]byte, error) {
	switch {
	case filepath.Base(name) == "python":
		return []byte("3.13.9\n"), nil
	case args[0] == "python" && k.offline.Load():
		return []byte("error: Failed to download cpython: dns error: failed to lookup address information"), errors.New("exit status 1")
	case args[0] == "venv":
		dir := args[len(args)-1]
		if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
			return nil, err
		}
		return nil, os.WriteFile(filepath.Join(dir, "bin", "python"), []byte("#!/bin/sh\necho bundled \"$@\"\n"), 0o755)
	}
	return nil, nil
}

func (h *harness) envStatus() api.PythonEnv {
	h.t.Helper()
	var st api.EnvStatus
	h.must(api.MethodEnvStatus, struct{}{}, &st)
	return st.Python
}

func (h *harness) waitEnv(want string) api.PythonEnv {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		st := h.envStatus()
		if st.State == want {
			return st
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("python env state %q, want %q: %+v", st.State, want, st)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TASK-031: el motor prepara el Python incluido al arrancar; run_command ve
// su python3, uv y uvx primero en el PATH (con las variables de uv en la
// carpeta del motor); sin red, el estado y python3 lo dicen, y env.repair lo
// arregla. El informe para soporte lleva el estado.
func TestBundledPythonOverAPI(t *testing.T) {
	var kit *fakeKit
	h := newHarnessWith(t, 0, func(c *Config) {
		kit = newFakeKit(t, c.DataDir)
		kit.offline.Store(true)
		c.PyEnv = pyenv.New(pyenv.Config{UV: kit.uv, Dir: filepath.Join(c.DataDir, "pyenv"), Run: kit.run, Logf: t.Logf})
	})
	st := h.waitEnv("error")
	if !st.Network || !strings.Contains(st.Error, "no internet connection") || st.Usable || len(st.Libraries) == 0 {
		t.Fatalf("offline status = %+v", st)
	}
	var rep api.SupportReport
	h.must(api.MethodSupportReport, struct{}{}, &rep)
	if rep.Python.State != "error" || !strings.Contains(rep.Python.Error, "no internet") {
		t.Fatalf("support report python = %+v", rep.Python)
	}

	writeFile(t, filepath.Join(h.base, "scripts", "py.json"), `[
		{"type":"tool_calls","calls":[{"tool":"run_command","args":{"command":"python3 -c 'print(1)' > py.txt 2>&1; uvx --version >> py.txt; echo \"tools=$UV_TOOL_DIR\" >> py.txt"}}]},
		{"type":"final","text":"Listo."}
	]`)
	p, c := h.chat("script:py")
	mode := api.PermissionNoAsk
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, PermissionMode: &mode}, nil)
	h.waitState(h.startRun(c.ID, "sin red").ID, api.RunCompleted)
	out := readText(t, filepath.Join(h.project, "py.txt"))
	if !strings.Contains(out, "agent-helper: the bundled Python is not available: no internet connection") {
		t.Fatalf("python3 offline:\n%s", out)
	}
	if !strings.Contains(out, "fake uvx --version") || !strings.Contains(out, "tools="+filepath.Join(h.base, "pyenv", "tools")) {
		t.Fatalf("uvx and uv vars:\n%s", out)
	}

	kit.offline.Store(false)
	var rs api.EnvStatus
	h.must(api.MethodEnvRepair, struct{}{}, &rs)
	if rs.Python.State != "preparing" && rs.Python.State != "ready" {
		t.Fatalf("repair = %+v", rs.Python)
	}
	if st := h.waitEnv("ready"); !st.Usable || st.Version != "3.13.9" || st.Error != "" {
		t.Fatalf("ready status = %+v", st)
	}
	h.waitState(h.startRun(c.ID, "con red").ID, api.RunCompleted)
	if out := readText(t, filepath.Join(h.project, "py.txt")); !strings.HasPrefix(out, "bundled -c print(1)\n") {
		t.Fatalf("python3 ready:\n%s", out)
	}
}

// Sin uv en la instalación no hay entorno: env.repair lo dice y env.status
// queda en unavailable.
func TestNoBundledPython(t *testing.T) {
	h := newHarness(t, 0)
	if st := h.envStatus(); st.State != "unavailable" || st.Usable {
		t.Fatalf("status = %+v", st)
	}
	if err := h.call(api.MethodEnvRepair, struct{}{}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("repair: %v", err)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
