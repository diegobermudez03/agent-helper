//go:build !windows

package pyenv

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Los guiones de bin/ se ejecutan de verdad: python3 y pip reenvían al
// Python del entorno con los argumentos tal cual, y sin entorno avisan.
func TestShimsRun(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with space's")
	f := &fakeUV{t: t, fail: PhasePython, output: "dns error"}
	e := newEnv(t, dir, f)
	e.Start(context.Background())
	e.Wait()
	out, err := exec.Command(filepath.Join(e.BinDir(), "python3"), "-c", "print(1)").CombinedOutput()
	if code := exitCode(err); code != 1 || !strings.Contains(string(out), "no internet connection") {
		t.Fatalf("python3 without env: code %d, %q", code, out)
	}

	f.fail = ""
	if err := e.Repair(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	out, err = exec.Command(filepath.Join(e.BinDir(), "python3"), "-c", "print('a b')").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "fakepy -c print('a b')" {
		t.Fatalf("python3: %v %q", err, out)
	}
	out, err = exec.Command(filepath.Join(e.BinDir(), "pip"), "install", "x").CombinedOutput()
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
