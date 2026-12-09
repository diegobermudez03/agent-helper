package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/tmpdir"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestServeHelloSingleInstanceAndShutdown(t *testing.T) {
	base, err := tmpdir.Make("agentd")
	if err != nil {
		t.Fatal(err)
	}
	// Absoluta: el motor imprime la ruta ya resuelta.
	if abs, err := filepath.Abs(base); err == nil {
		base = abs
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	dir := filepath.Join(base, "engine")
	sock := filepath.Join(dir, ipc.SocketName)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out, errOut syncBuffer
	done := make(chan int, 1)
	go func() {
		a := &app{stdin: strings.NewReader(""), stdout: &out, stderr: &errOut}
		done <- a.main(ctx, []string{"serve", "--dir", dir})
	}()

	var c *ipc.Client
	deadline := time.Now().Add(10 * time.Second)
	for {
		dctx, dcancel := context.WithTimeout(context.Background(), time.Second)
		c, err = ipc.Dial(dctx, sock, protocol.Version, "test")
		dcancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("engine never answered: %v; stderr: %s", err, errOut.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	defer c.Close()
	if c.Hello.Engine != version.Engine || c.Hello.Protocol != protocol.Version {
		t.Errorf("hello = %+v", c.Hello)
	}
	// Windows no tiene bits de permiso: el socket lo protege la lista de
	// control de acceso de la carpeta del motor (ADR-0052).
	if info, err := os.Lstat(sock); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("socket mode: %v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "agentd.db")); err != nil {
		t.Errorf("default db not created next to the socket: %v", err)
	}

	second := cli(t, "", "serve", "--dir", dir)
	if second.code != exitRunning || !strings.Contains(second.errOut, "already running") {
		t.Errorf("second serve = %+v", second)
	}
	if err := c.Call(context.Background(), ipc.MethodPing, nil, nil); err != nil {
		t.Errorf("first engine stopped answering after the second tried: %v", err)
	}

	cancel()
	select {
	case code := <-done:
		if code != exitOK {
			t.Errorf("serve exit = %d; stderr: %s", code, errOut.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop")
	}
	if _, err := os.Lstat(sock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("socket left behind: %v", err)
	}
	if !strings.Contains(out.String(), "listening on "+sock) {
		t.Errorf("stdout = %q", out.String())
	}
}
