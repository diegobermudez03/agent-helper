//go:build unix

package run

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

func cmdArgs(c string) obj { return obj{"command": c} }

// Nada corre sin aprobación; aprobado, corre en la carpeta donde terminó el
// comando anterior y el resultado llega al modelo.
func TestCommandNeedsApprovalAndKeepsFolder(t *testing.T) {
	h := newHarness(t)
	if err := os.Mkdir(filepath.Join(h.root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.model.inner = &model.Scripted{Replies: []string{
		turn(tc("run_command", cmdArgs("cd sub && touch made.txt && echo hecho")), tc("run_command", cmdArgs("pwd; touch second.txt"))),
		final("done"),
	}}
	run := h.start(Limits{})
	h.want(run, store.RunAwaitingApproval, ReasonApproval)
	if _, err := os.Stat(filepath.Join(h.root, "sub", "made.txt")); err == nil {
		t.Fatal("the command ran before approval")
	}
	aw, _ := h.r.Awaiting(context.Background(), run.ID)
	p, err := CommandPlanOf(aw[0])
	if len(aw) != 1 || err != nil || p.Command != "cd sub && touch made.txt && echo hecho" || p.ShownDir != "." || p.TimeoutSeconds != 120 {
		t.Fatalf("awaiting %+v plan %+v %v", aw, p, err)
	}
	h.approveAll(run.ID, true)
	run = h.resume(run.ID)
	// El segundo comando espera su propia aprobación, ya en sub.
	h.want(run, store.RunAwaitingApproval, ReasonApproval)
	if _, err := os.Stat(filepath.Join(h.root, "sub", "made.txt")); err != nil {
		t.Fatal("the approved command did not run")
	}
	aw, _ = h.r.Awaiting(context.Background(), run.ID)
	if p, _ := CommandPlanOf(aw[0]); p == nil || p.ShownDir != "sub" {
		t.Fatalf("second command folder: %+v", p)
	}
	h.approveAll(run.ID, false)
	h.want(h.resume(run.ID), store.RunCompleted, "")
	if _, err := os.Stat(filepath.Join(h.root, "sub", "second.txt")); err == nil {
		t.Fatal("a rejected command ran")
	}
	res := lastResults(h.model.last())
	if len(res) != 2 || res[0].Status != protocol.ResultOK || !strings.Contains(res[0].Output, "hecho") || !strings.Contains(res[0].Output, "the working folder is now sub") ||
		res[1].Status != protocol.ResultDenied || !strings.Contains(res[1].Error, "rejected") {
		t.Fatalf("results %+v", res)
	}
}

func TestCommandErrorsGoBackToModel(t *testing.T) {
	h := newHarness(t, call("run_command", obj{"command": "true", "cwd": "missing"}), final("x"))
	h.want(h.start(Limits{}), store.RunCompleted, "")
	res := lastResults(h.model.last())
	if len(res) != 1 || res[0].Status != protocol.ResultError || !strings.Contains(res[0].Error, "does not exist") {
		t.Fatalf("%+v", res)
	}
}

// Si el motor muere con el comando en marcha, la acción queda indeterminada
// y no se repite sola.
func TestCommandCrashIsIndeterminate(t *testing.T) {
	h := newHarness(t, call("run_command", cmdArgs("echo x >> count.txt")), final("x"))
	run := h.start(Limits{})
	h.approveAll(run.ID, true)
	h.crashAt("command_started", 1)
	if _, err := h.r.Resume(context.Background(), run.ID); err == nil || !strings.Contains(err.Error(), "simulated crash") {
		t.Fatalf("err %v", err)
	}
	h.restart()
	run = h.resume(run.ID)
	h.want(run, store.RunIndeterminate, ReasonUnknown)
	if _, err := os.Stat(filepath.Join(h.root, "count.txt")); err == nil {
		t.Fatal("the command was repeated after the crash")
	}
	ind, _ := h.r.Indeterminate(context.Background(), run.ID)
	if len(ind) != 1 || ind[0].Tool != "run_command" {
		t.Fatalf("%+v", ind)
	}
	if err := h.r.Resolve(context.Background(), run.ID, ind[0].ID, false); err != nil {
		t.Fatal(err)
	}
	h.want(h.resume(run.ID), store.RunCompleted, "")
}

// Cancelar la tarea mata el comando (y sus hijos); la salida parcial queda
// registrada.
func TestCancelKillsCommand(t *testing.T) {
	h := newHarness(t)
	pidFile := filepath.Join(t.TempDir(), "pid")
	h.model.inner = &model.Scripted{Replies: []string{call("run_command", cmdArgs("echo partial; sleep 300 & echo $! > "+pidFile+"; wait")), final("x")}}
	run := h.start(Limits{})
	h.approveAll(run.ID, true)
	go func() {
		for range 200 {
			if b, err := os.ReadFile(pidFile); err == nil && len(b) > 0 {
				if _, err := h.r.Cancel(context.Background(), run.ID); err != nil {
					t.Error(err)
				}
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Error("command did not start")
	}()
	begin := time.Now()
	got, err := h.r.Resume(context.Background(), run.ID)
	if err != nil || time.Since(begin) > 5*time.Second {
		t.Fatalf("resume: %v after %v", err, time.Since(begin))
	}
	h.want(got, store.RunCancelled, ReasonCancelled)
	acts := h.actions(run.ID)
	if acts[0].State != store.ActionDone || !strings.Contains(acts[0].Result, "STOPPED") || !strings.Contains(acts[0].Result, "partial") {
		t.Fatalf("%+v", acts[0])
	}
	b, _ := os.ReadFile(pidFile)
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	for range 100 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("child %d still alive", pid)
}

func TestCommandPlanOfOtherTool(t *testing.T) {
	if _, err := CommandPlanOf(store.Action{Tool: "apply_patch", Proposal: "{}"}); err == nil {
		t.Fatal("expected error")
	}
}
