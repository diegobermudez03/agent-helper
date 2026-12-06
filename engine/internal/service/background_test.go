//go:build unix

package service

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

func bgCall(command string) string {
	return "```json\n" + `{"type":"tool_calls","calls":[{"tool":"run_command","args":{"command":` + strconv.Quote(command) + `,"background":true,"wait_seconds":0}}]}` + "\n```"
}

func (h *harness) pidOf(name string) int {
	h.t.Helper()
	for range 250 {
		if b, err := os.ReadFile(filepath.Join(h.project, name)); err == nil && strings.TrimSpace(string(b)) != "" {
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				h.t.Fatal(err)
			}
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	h.t.Fatalf("%s not written", name)
	return 0
}

func (h *harness) waitDead(pid int) {
	h.t.Helper()
	for range 250 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	h.t.Fatalf("process %d is still alive", pid)
}

// TASK-054 por la API: el panel ve los procesos y "Detener" los para; la IA
// lo sabe en el siguiente resultado; al cerrar y reabrir el motor el proceso
// muere y la tarea lo sabe; al terminar o cancelar la tarea, lo que queda
// vivo muere.
func TestBackgroundProcessesOverAPI(t *testing.T) {
	h := newHarness(t, 0)
	p, c := h.chat("assisted:chatgpt")
	mode := api.PermissionNoAsk
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, PermissionMode: &mode}, nil)
	r := h.startRun(c.ID, "levanta algo")
	d := h.waitState(r.ID, api.RunAwaitingReply)

	d = h.reply(d, bgCall("echo $$ > a.pid; exec sleep 300"), api.RunAwaitingReply)
	a := h.pidOf("a.pid")
	if len(d.Processes) != 1 || !d.Processes[0].Running || d.Processes[0].Command != "echo $$ > a.pid; exec sleep 300" || d.Processes[0].ShownDir != "." {
		t.Fatalf("processes %+v", d.Processes)
	}
	if cmd := d.Actions[0].Command; cmd == nil || !cmd.Background || cmd.ProcessID != d.Processes[0].ID {
		t.Fatalf("command view %+v", d.Actions[0].Command)
	}
	if err := h.call(api.MethodRunsStopProcess, api.StopProcessParams{RunID: r.ID, ProcessID: "p0000"}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("unknown process: %v", err)
	}
	h.must(api.MethodRunsStopProcess, api.StopProcessParams{RunID: r.ID, ProcessID: d.Processes[0].ID}, nil)
	h.waitDead(a)
	d = h.waitState(r.ID, api.RunAwaitingReply)
	if d.Processes[0].Running || d.Processes[0].StoppedBy != "user" || d.Processes[0].EndedAt == 0 {
		t.Fatalf("after stop %+v", d.Processes)
	}

	d = h.reply(d, bgCall("echo $$ > b.pid; exec sleep 300"), api.RunAwaitingReply)
	b := h.pidOf("b.pid")
	if !strings.Contains(d.Run.PendingPrompt, `"notice":"Background process `+d.Processes[0].ID+` (echo $$ `+"\\u003e"+` a.pid; exec sleep 300) is no longer running: stopped by the user after `) {
		t.Fatalf("no notice of the user's stop:\n%s", d.Run.PendingPrompt)
	}

	// La tarjeta del protocolo nombra todas las herramientas del motor real
	// y sigue por debajo de 600 bytes (TASK-050).
	card := d.Run.PendingPrompt[strings.LastIndex(d.Run.PendingPrompt, "---\nagent-helper protocol:"):]
	if len(card) >= 600 || !strings.Contains(card, "process_read process_stop") || !strings.Contains(card, "mcp_propose mcp_read mcp_search") {
		t.Fatalf("card of %d bytes:\n%s", len(card), card)
	}

	// El motor se cierra (SIGTERM) y vuelve: b muere y la tarea lo sabe.
	h.stop()
	h.waitDead(b)
	h.start(0)
	d = h.waitState(r.ID, api.RunAwaitingReply)
	if len(d.Processes) != 2 || d.Processes[1].Running || d.Processes[1].StoppedBy != "engine_stopped" {
		t.Fatalf("after restart %+v", d.Processes)
	}
	d = h.reply(d, bgCall("echo $$ > c.pid; exec sleep 300"), api.RunAwaitingReply)
	cpid := h.pidOf("c.pid")
	if !strings.Contains(d.Run.PendingPrompt, "stopped because the agent-helper engine restarted") {
		t.Fatalf("no notice of the restart:\n%s", d.Run.PendingPrompt)
	}

	// La tarea termina con c vivo: muere.
	d = h.reply(d, "~~~~\n@final\nListo.\n~~~~", api.RunCompleted)
	h.waitDead(cpid)
	deadline := time.Now().Add(5 * time.Second)
	for len(d.Processes) != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		d = h.waitState(r.ID, api.RunCompleted)
	}
	if len(d.Processes) != 0 {
		t.Fatalf("processes after the task ended %+v", d.Processes)
	}

	// Cancelar mata también.
	r2 := h.startRun(c.ID, "otra")
	d = h.waitState(r2.ID, api.RunAwaitingReply)
	h.reply(d, bgCall("echo $$ > d.pid; exec sleep 300"), api.RunAwaitingReply)
	dpid := h.pidOf("d.pid")
	h.must(api.MethodRunsCancel, api.RunParams{RunID: r2.ID}, nil)
	h.waitDead(dpid)
	if _, err := os.Stat(filepath.Join(h.base, "procs", r.ID)); !os.IsNotExist(err) {
		t.Fatalf("records of the ended task: %v", err)
	}
}
