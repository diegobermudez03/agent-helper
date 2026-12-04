//go:build !windows

package nodeenv

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRealNode descarga el Node de verdad de nodejs.org (~30 MB), comprueba
// su hash, lo abre y ejecuta node, npm y npx por los guiones de bin/. Solo
// a pedido (ejecuta un binario descargado):
//
//	AGENTD_TEST_REAL_NODE=1 [AGENTD_TEST_KEEP=<carpeta>] go test -run RealNode -v -timeout 10m ./internal/nodeenv/
func TestRealNode(t *testing.T) {
	if os.Getenv("AGENTD_TEST_REAL_NODE") == "" {
		t.Skip("set AGENTD_TEST_REAL_NODE=1 to download Node.js from nodejs.org")
	}
	dir := os.Getenv("AGENTD_TEST_KEEP")
	if dir == "" {
		dir = t.TempDir()
	}
	e := New(Config{Dir: dir, Logf: t.Logf})
	start := time.Now()
	e.Start(context.Background())
	e.Wait()
	st := e.Status()
	if st.State != StateReady || st.Version != Pinned().Version {
		t.Fatalf("status = %+v", st)
	}
	t.Logf("ready in %s", time.Since(start).Round(time.Second))
	env := append(os.Environ(), e.Vars()...)
	env = append(env, "PATH="+strings.Join(e.PathDirs(), string(os.PathListSeparator))+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, args := range [][]string{{"node", "-v"}, {"npm", "--version"}, {"npx", "--version"}} {
		cmd := exec.Command(filepath.Join(e.PathDirs()[0], args[0]), args[1:]...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		t.Logf("%v → %s", args, strings.TrimSpace(string(out)))
	}
	out, _ := exec.Command("du", "-sh", dir).Output()
	t.Logf("disk: %s", strings.TrimSpace(string(out)))
}
