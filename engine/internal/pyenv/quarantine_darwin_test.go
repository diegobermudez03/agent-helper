package pyenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func hasQuarantine(p string) bool {
	_, err := unix.Lgetxattr(p, quarantineAttr, make([]byte, 128))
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
			if err := unix.Lsetxattr(python, quarantineAttr, mark, 0); err != nil {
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
	n, err := clearQuarantine(filepath.Join(dir, "missing"))
	if n != 0 || err != nil {
		t.Errorf("missing dir: %d %v", n, err)
	}
}
