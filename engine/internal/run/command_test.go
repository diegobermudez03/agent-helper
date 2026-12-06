//go:build unix

package run

import (
	"context"
	"encoding/json"
	"fmt"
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

// Nada corre sin aprobación; aprobado, el resultado llega al modelo. Cada
// comando empieza en la carpeta del proyecto: el cd del primero no pasa al
// segundo (TASK-051). Rechazado con motivo, el motivo llega a la IA.
func TestCommandNeedsApprovalAndStartsInProjectFolder(t *testing.T) {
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
	// El segundo comando espera su propia aprobación, en la carpeta del
	// proyecto.
	h.want(run, store.RunAwaitingApproval, ReasonApproval)
	if _, err := os.Stat(filepath.Join(h.root, "sub", "made.txt")); err != nil {
		t.Fatal("the approved command did not run")
	}
	aw, _ = h.r.Awaiting(context.Background(), run.ID)
	root, _ := filepath.EvalSymlinks(h.root)
	if p, _ := CommandPlanOf(aw[0]); p == nil || p.ShownDir != "." || p.Dir != root {
		t.Fatalf("second command folder: %+v", p)
	}
	if err := h.r.Decide(context.Background(), run.ID, aw[0].ID, false, "  usa la carpeta\n docs  "); err != nil {
		t.Fatal(err)
	}
	h.want(h.resume(run.ID), store.RunCompleted, "")
	if _, err := os.Stat(filepath.Join(h.root, "second.txt")); err == nil {
		t.Fatal("a rejected command ran")
	}
	res := lastResults(h.model.last())
	if len(res) != 2 || res[0].Status != protocol.ResultOK || res[0].Output != "hecho\n" || res[0].ExitCode == nil || *res[0].ExitCode != 0 || res[0].Cwd != "." || res[0].OutputID == "" ||
		res[1].Status != protocol.ResultDenied || !strings.Contains(res[1].Error, "rejected") || res[1].Reason != "usa la carpeta docs" {
		t.Fatalf("results %+v", res)
	}
}

// Un comando que falla o vence su tiempo es una llamada que funcionó:
// status ok, y exit_code o timed_out dicen cómo terminó (TASK-051).
func TestCommandExitCodeAndTimeout(t *testing.T) {
	h := newHarness(t, turn(
		tc("run_command", cmdArgs("echo malo >&2; exit 1")),
		tc("run_command", obj{"command": "echo empieza; sleep 300", "timeout_seconds": 1}),
	), final("x"))
	h.setMode(store.PermissionNoAsk)
	h.want(h.start(Limits{}), store.RunCompleted, "")
	res := lastResults(h.model.last())
	if len(res) != 2 {
		t.Fatalf("%+v", res)
	}
	if r := res[0]; r.Status != protocol.ResultOK || r.ExitCode == nil || *r.ExitCode != 1 || r.TimedOut || r.Output != "malo\n" || r.Error != "" {
		t.Errorf("exit 1: %+v", r)
	}
	if r := res[1]; r.Status != protocol.ResultOK || r.ExitCode != nil || !r.TimedOut || !strings.Contains(r.Output, "empieza") || r.DurationMS < 1000 {
		t.Errorf("timeout: %+v", r)
	}
	b, _ := json.Marshal(res[0])
	if !strings.Contains(string(b), `"status":"ok","exit_code":1,"duration_ms":`) {
		t.Errorf("json: %s", b)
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
	if acts[0].State != store.ActionDone || !strings.Contains(acts[0].Result, "[stopped after") || !strings.Contains(acts[0].Result, "partial") || !strings.Contains(acts[0].Result, `"output_id":"c`) {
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

// read_more con el more de un comando lee las líneas omitidas de su salida
// guardada; con el de un archivo, sigue leyéndolo (TASK-051). Los alias
// retirados siguen funcionando.
func TestReadMoreCommandOutputAndFile(t *testing.T) {
	h := newHarness(t)
	var b strings.Builder
	for i := 1; i <= 600; i++ {
		fmt.Fprintf(&b, "fila %d\n", i)
	}
	h.write("largo.txt", b.String())
	h.setMode(store.PermissionNoAsk)
	c := newChatSim(h)
	run := c.start(StartRequest{})
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			return turn(tc("run_command", cmdArgs(`i=1; while [ $i -le 1000 ]; do echo "salida $i"; i=$((i+1)); done`)),
				tc("read_files", obj{"files": []obj{{"path": "largo.txt"}}}))
		case 2:
			res := resultsIn(t, prompt)
			cmd, file := res[0], res[1]
			if cmd.More == nil || cmd.More.ID != cmd.OutputID || cmd.More.StartLine != 41 || !cmd.Truncated || strings.Contains(cmd.Output, "read_") {
				t.Fatalf("comando: more=%+v\n%s", cmd.More, cmd.Output)
			}
			if file.More == nil || file.More.Path != "largo.txt" || file.More.StartLine != 401 {
				t.Fatalf("archivo: more=%+v", file.More)
			}
			return turn(tc("read_more", obj{"id": cmd.More.ID, "start_line": cmd.More.StartLine, "end_line": 43}),
				tc("read_more", obj{"path": file.More.Path, "start_line": file.More.StartLine}),
				tc("read_command_output", obj{"output_id": cmd.OutputID, "start_line": 999}),
				tc("read_file", obj{"path": "largo.txt", "start_line": 600}),
				tc("read_more", obj{}))
		case 3:
			res := resultsIn(t, prompt)
			if len(res) != 5 {
				t.Fatalf("%+v", res)
			}
			if !strings.Contains(res[0].Output, "41\tsalida 41\n42\tsalida 42\n43\tsalida 43\n") || strings.Contains(res[0].Output, "salida 44") {
				t.Errorf("read_more del comando:\n%s", res[0].Output)
			}
			if !strings.Contains(res[1].Output, "largo.txt (lines 401-600 of 600") || !strings.Contains(res[1].Output, "600\tfila 600\n") || res[1].More != nil {
				t.Errorf("read_more del archivo:\n%.200s", res[1].Output)
			}
			if !strings.Contains(res[2].Output, "999\tsalida 999\n1000\tsalida 1000\n") || !strings.Contains(res[3].Output, "600\tfila 600") {
				t.Errorf("alias: %+v %+v", res[2], res[3])
			}
			if res[4].Status != protocol.ResultError || !strings.Contains(res[4].Error, "more") {
				t.Errorf("read_more sin argumentos: %+v", res[4])
			}
			return final("ok")
		}
		t.Fatalf("mensaje %d de más", n)
		return ""
	})
	h.want(run, store.RunCompleted, "")
}
