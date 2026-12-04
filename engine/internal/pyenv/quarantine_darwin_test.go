package pyenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/diegobermudez03/agent-helper/engine/internal/quarantine"
)

func hasQuarantine(p string) bool {
	_, err := unix.Lgetxattr(p, quarantine.Attr, make([]byte, 128))
	return err == nil
}

// Un Python con la marca de cuarentena (escrito bajo Chrome) muere al
// consultarlo: la preparación la quita antes de usarlo, también la de un
// Python que ya estaba instalado de un intento anterior.
func TestClearsQuarantine(t *testing.T) {
	dir := t.TempDir()
	python := filepath.Join(dir, "python", "cpython-3.13-macos-aarch64-none", "bin", "python3.13")
	mark := []byte("0081;6b11c5d0;Chrome;")
	f := &fakeUV{t: t}
	run := func(ctx context.Context, name string, args, env []string) ([]byte, error) {
		switch {
		case len(args) >= 2 && args[0] == "python":
			if err := os.MkdirAll(filepath.Dir(python), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(python, []byte("bin"), 0o755); err != nil {
				return nil, err
			}
			if err := unix.Lsetxattr(python, quarantine.Attr, mark, 0); err != nil {
				return nil, err
			}
		case len(args) >= 1 && args[0] == "venv":
			if hasQuarantine(python) {
				return []byte("Querying Python failed with exit status signal: 9 (SIGKILL)"), errors.New("exit status 2")
			}
		}
		return f.run(ctx, name, args, env)
	}
	e := New(Config{UV: filepath.Join("/opt/kit", uvName), Dir: dir, Env: []string{"PATH=/usr/bin:/bin"}, Run: run, Logf: t.Logf})
	e.Start(context.Background())
	e.Wait()
	if st := e.Status(); st.State != StateReady {
		t.Fatalf("status = %+v", st)
	}
	if hasQuarantine(python) {
		t.Error("python still quarantined")
	}
	n, err := quarantine.Clear(filepath.Join(dir, "missing"))
	if n != 0 || err != nil {
		t.Errorf("missing dir: %d %v", n, err)
	}
}

// Un entorno listo cuya caché de uv tiene archivos con la marca (uvx bajo un
// motor anterior) se limpia al arrancar, sin preparar nada.
func TestStartClearsQuarantineOfReadyEnv(t *testing.T) {
	dir := t.TempDir()
	f := &fakeUV{t: t}
	e := newEnv(t, dir, f)
	e.Start(context.Background())
	e.Wait()
	lib := filepath.Join(dir, "cache", "archive-v0", "x", "lib", "_core.so")
	if err := os.MkdirAll(filepath.Dir(lib), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lib, []byte("so"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := unix.Lsetxattr(lib, quarantine.Attr, []byte("0081;6b11c5d0;Chrome;"), 0); err != nil {
		t.Fatal(err)
	}
	calls := f.count()
	e2 := newEnv(t, dir, f)
	e2.Start(context.Background())
	e2.Wait()
	if st := e2.Status(); st.State != StateReady || f.count() != calls {
		t.Fatalf("status %+v, %d new uv calls", st, f.count()-calls)
	}
	if hasQuarantine(lib) {
		t.Error("cached library still quarantined")
	}
}
