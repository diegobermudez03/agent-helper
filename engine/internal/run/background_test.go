//go:build unix

package run

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/command/commandtest"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

func TestMain(m *testing.M) {
	commandtest.MaybeServe()
	os.Exit(m.Run())
}

func pidIn(t *testing.T, path string) int {
	t.Helper()
	for range 250 {
		if b, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(b)) != "" {
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s not written", path)
	return 0
}

func waitDead(t *testing.T, pid int) {
	t.Helper()
	for range 250 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("process %d is still alive", pid)
}

// Criterio de TASK-054 en el bucle: la IA arranca un servidor en segundo
// plano, le pide por HTTP, lee su salida y lo para; un proceso que termina
// solo llega como aviso en el siguiente resultado, y lo que queda vivo al
// terminar la tarea muere (el servicio llama a StopRun al terminar).
func TestBackgroundProcessThroughTheLoop(t *testing.T) {
	t.Setenv(commandtest.Bin, os.Args[0])
	h := newHarness(t)
	h.procs = command.NewProcs(filepath.Join(t.TempDir(), "procs"), t.Logf)
	t.Cleanup(h.procs.Close)
	h.setMode(store.PermissionNoAsk)
	c := newChatSim(h)
	c.r.cfg.OnEvent = func(e Event) {
		if e.Kind == EventState && e.Run.State.Terminal() {
			h.procs.StopRun(e.Run.ID)
		}
	}
	run := c.start(StartRequest{})
	var url, server, sleeper string
	var serverChild int
	run = c.driveRaw(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return fenced(call("run_command", obj{"command": "sleep 300 & echo $! > child.pid; " + commandtest.Command, "background": true, "wait_seconds": 2}))
		case 2:
			res := resultsIn(t, prompt)
			m := regexp.MustCompile(`listening (http://\S+)`).FindStringSubmatch(res[0].Output)
			if len(res) != 1 || res[0].ProcessID == "" || !res[0].Running || res[0].ExitCode != nil || m == nil || res[0].Cwd != "." {
				t.Fatalf("background result %+v", res)
			}
			url, server = m[1], res[0].ProcessID
			serverChild = pidIn(t, filepath.Join(h.root, "child.pid"))
			resp, err := http.Get(url + "/datos")
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if string(body) != commandtest.Body {
				t.Fatalf("body %q", body)
			}
			time.Sleep(100 * time.Millisecond)
			return fenced(call("process_read", obj{"process_id": server}))
		case 3:
			res := resultsIn(t, prompt)
			if !res[0].Running || !strings.Contains(res[0].Output, "\tGET /datos") || res[0].ProcessID != server {
				t.Fatalf("process_read %+v", res[0])
			}
			return fenced(call("process_stop", obj{"process_id": server}))
		case 4:
			res := resultsIn(t, prompt)
			if res[0].Running || res[0].Status != "ok" || !strings.Contains(res[0].Output, "stopped with process_stop") {
				t.Fatalf("process_stop %+v", res[0])
			}
			waitDead(t, serverChild)
			if _, err := http.Get(url); err == nil {
				t.Fatal("the server still answers")
			}
			return fenced(`{"type":"tool_calls","calls":[` +
				`{"tool":"run_command","args":{"command":"echo $$ > sleeper.pid; exec sleep 300","background":true,"wait_seconds":0}},` +
				`{"tool":"run_command","args":{"command":"sleep 0.2; echo adios; exit 3","background":true,"wait_seconds":0}}]}`)
		case 5:
			res := resultsIn(t, prompt)
			if len(res) != 2 || !res[0].Running || !res[1].Running {
				t.Fatalf("two processes %+v", res)
			}
			sleeper = res[0].ProcessID
			time.Sleep(600 * time.Millisecond)
			return fenced(call("list_dir", obj{}))
		case 6:
			res := resultsIn(t, prompt)
			if !strings.Contains(res[0].Notice, "is no longer running: exited with code 3") || strings.Contains(res[0].Notice, sleeper) {
				t.Fatalf("notice %+v", res[0])
			}
			return "~~~~\n@final\nListo.\n~~~~"
		}
		t.Fatalf("message %d:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	waitDead(t, pidIn(t, filepath.Join(h.root, "sleeper.pid")))
	if l := h.procs.List(run.ID); len(l) != 0 {
		t.Fatalf("processes after the task ended: %+v", l)
	}
}
