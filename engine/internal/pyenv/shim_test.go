package pyenv

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/shim"
)

// Los guiones de bin/ se ejecutan de verdad: python3 y pip reenvían al
// Python del entorno con los argumentos tal cual, y sin entorno avisan.
func TestShimsRun(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with space's")
	f := &fakeUV{t: t, fail: PhasePython, output: "dns error"}
	e := newEnv(t, dir, f)
	e.Start(context.Background())
	e.Wait()
	out, err := runShim(t, e, "python3", "-c", "print(1)")
	if code := exitCode(err); code != 1 || !strings.Contains(string(out), "no internet connection") {
		t.Fatalf("python3 without env: code %d, %q", code, out)
	}

	f.fail = ""
	if err := e.Repair(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	out, err = runShim(t, e, "python3", "-c", "print('a b')")
	if err != nil || strings.TrimSpace(string(out)) != "fakepy -c print('a b')" {
		t.Fatalf("python3: %v %q", err, out)
	}
	out, err = runShim(t, e, "pip", "install", "x")
	if err != nil || strings.TrimSpace(string(out)) != "fakepy -m pip install x" {
		t.Fatalf("pip: %v %q", err, out)
	}
}

func exitCode(err error) int {
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	if err != nil {
		return -1
	}
	return 0
}

// runShim ejecuta un guion de bin/ con el entorno que necesita el Python de
// mentira de cada sistema.
func runShim(t *testing.T, e *Env, name string, args ...string) ([]byte, error) {
	t.Helper()
	// shim.Command envuelve los guiones por lotes de Windows (ADR-0052).
	cmd := shim.Command(shimPath(e.BinDir(), name), args...)
	cmd.Env = append(os.Environ(), fakePyEnvVars()...)
	return cmd.CombinedOutput()
}
