package enginelink

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tmpdir"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// buildAgentd compila el motor real del workspace.
func buildAgentd(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), AgentdName)
	cmd := exec.Command("go", "build", "-o", bin, "github.com/diegobermudez03/agent-helper/engine/cmd/agentd")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build agentd: %v\n%s", err, out)
	}
	return bin
}

func engineDir(t *testing.T) string {
	t.Helper()
	base, err := tmpdir.Make("link")
	if err != nil {
		t.Fatal(err)
	}
	if abs, err := filepath.Abs(base); err == nil {
		base = abs
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	dir := filepath.Join(base, "engine")
	t.Cleanup(func() { unloadJob(dir) })
	return dir
}

func stopEngine(t *testing.T, pid int, sock string) {
	t.Helper()
	if err := termProc(pid); err != nil {
		t.Fatalf("kill %d: %v", pid, err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, err := os.Lstat(sock)
		alive := procAlive(pid)
		// Donde no se puede pedir al motor que termine (Windows no tiene
		// SIGTERM), el socket queda ahí: lo borra el motor siguiente.
		if (errors.Is(err, os.ErrNotExist) || !gracefulTerm) && !alive {
			if !gracefulTerm {
				os.Remove(sock)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("engine %d did not stop (socket err %v, alive %v)", pid, err, alive)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestLaunchesThenReuses(t *testing.T) {
	bin := buildAgentd(t)
	for _, launcher := range launchers {
		t.Run("launcher="+launcher, func(t *testing.T) { testLaunchesThenReuses(t, bin, launcher) })
	}
}

func testLaunchesThenReuses(t *testing.T, bin, launcher string) {
	dir := engineDir(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := Config{Dir: dir, Agentd: bin, Client: "test", Launcher: launcher}

	c1, s1, err := Connect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	if !s1.Launched || s1.Agentd != bin || s1.PID <= 0 || s1.PID == os.Getpid() || s1.Protocol != ipc.ProtocolVersion || s1.Engine == "" {
		t.Errorf("first connect = %+v", s1)
	}
	t.Cleanup(func() { stopEngine(t, s1.PID, s1.Socket) })
	checkLaunched(t, launcher, s1)

	// Windows no tiene bits de permiso: el socket lo protege la lista de
	// control de acceso de la carpeta del motor (ADR-0052).
	if info, err := os.Lstat(s1.Socket); err != nil || (gracefulTerm && info.Mode().Perm() != 0o600) {
		t.Errorf("socket: %v %v", info, err)
	}

	c2, s2, err := Connect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if s2.Launched || s2.PID != s1.PID {
		t.Errorf("second connect = %+v, want reuse of pid %d", s2, s1.PID)
	}

	// Un segundo motor lanzado a mano sobre el mismo directorio no arranca.
	out, err := exec.Command(bin, "serve", "--dir", dir).CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != exitRunning || !strings.Contains(string(out), "already running") {
		t.Errorf("second agentd: %v %s", err, out)
	}
}

func TestConcurrentConnectsShareOneEngine(t *testing.T) {
	bin := buildAgentd(t)
	for _, launcher := range launchers {
		t.Run("launcher="+launcher, func(t *testing.T) { testConcurrentConnects(t, bin, launcher) })
	}
}

func testConcurrentConnects(t *testing.T, bin, launcher string) {
	dir := engineDir(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := Config{Dir: dir, Agentd: bin, Client: "test", Launcher: launcher}

	type res struct {
		s   Status
		err error
	}
	results := make(chan res, 4)
	for range 4 {
		go func() {
			c, s, err := Connect(ctx, cfg)
			if err == nil {
				c.Close()
			}
			results <- res{s, err}
		}()
	}
	pid, launched := 0, 0
	for range 4 {
		r := <-results
		if r.err != nil {
			t.Fatalf("connect: %v", r.err)
		}
		if r.s.Launched {
			launched++
		}
		if pid == 0 {
			pid = r.s.PID
			t.Cleanup(func() { stopEngine(t, r.s.PID, r.s.Socket) })
		} else if r.s.PID != pid {
			t.Errorf("two engines: pids %d and %d", pid, r.s.PID)
		}
	}
	if launched != 1 {
		t.Errorf("%d connects claim to have launched the engine, want 1", launched)
	}
	// Todos los agentd lanzados de más ya salieron: solo queda uno sirviendo.
	if n := countServing(t, dir); n != 1 {
		t.Errorf("%d agentd processes serve %s, want 1", n, dir)
	}
}

func TestMissingAgentd(t *testing.T) {
	for _, launcher := range launchers {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_, _, err := Connect(ctx, Config{Dir: engineDir(t), Agentd: "/nonexistent/agentd", Launcher: launcher})
		cancel()
		if err == nil || !strings.Contains(err.Error(), "start /nonexistent/agentd") {
			t.Fatalf("launcher %q: err = %v", launcher, err)
		}
	}
}
