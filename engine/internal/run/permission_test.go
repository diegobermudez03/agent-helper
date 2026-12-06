//go:build unix

package run

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Tabla de ADR-0021: cada clase en cada modo.
func TestNeedsApprovalTable(t *testing.T) {
	classes := []tools.Class{tools.ClassRead, tools.ClassFileChange, tools.ClassCommand, tools.ClassNetwork, tools.ClassMCP, "unknown"}
	want := map[store.PermissionMode][]bool{
		//                         read   file   command network mcp   unknown
		store.PermissionAsk:         {false, true, true, true, true, true},
		store.PermissionAcceptEdits: {false, false, true, true, true, true},
		store.PermissionNoAsk:       {false, false, false, false, false, false},
		"":                          {false, true, true, true, true, true}, // desconocido = Preguntar
		"yolo":                      {false, true, true, true, true, true},
	}
	for mode, row := range want {
		for i, c := range classes {
			if got := NeedsApproval(mode, c); got != row[i] {
				t.Errorf("NeedsApproval(%q, %q) = %v, want %v", mode, c, got, row[i])
			}
		}
	}
}

// Las herramientas del motor declaran su clase; sin clase, cuenta por sus
// efectos.
func TestToolClasses(t *testing.T) {
	h := newHarness(t)
	env, err := h.openEnv(context.Background(), store.Run{Workdir: h.root})
	if err != nil {
		t.Fatal(err)
	}
	defer env.Close()
	want := map[string]tools.Class{
		"list_dir": tools.ClassRead, "read_file": tools.ClassRead, "search_files": tools.ClassRead,
		"apply_patch": tools.ClassFileChange, "run_command": tools.ClassCommand, "read_command_output": tools.ClassRead,
		"delete_path": tools.ClassFileChange, "move_path": tools.ClassFileChange, "http_request": tools.ClassNetwork,
		"count_read": tools.ClassRead, "side_effect": tools.ClassCommand,
	}
	got := map[string]tools.Class{}
	for name := range want {
		if d, ok := env.Tools.Get(name); ok {
			got[name] = d.PermissionClass()
		}
	}
	for name, c := range want {
		if got[name] != c {
			t.Errorf("%s is %q, want %q", name, got[name], c)
		}
	}
}

func (h *harness) setMode(m store.PermissionMode) {
	h.t.Helper()
	if err := h.st.SetPermissionMode(context.Background(), h.project.ID, m); err != nil {
		h.t.Fatal(err)
	}
}

// Una tarea con un cambio de archivo y un comando en cada modo.
func TestPermissionModes(t *testing.T) {
	script := func(h *harness) {
		h.model.inner = &model.Scripted{Replies: []string{
			turn(tc("apply_patch", obj{"path": "new.txt", "base_version": "new", "content": "hola\n"}), tc("run_command", cmdArgs("cat new.txt > copy.txt"))),
			final("done"),
		}}
	}
	exists := func(h *harness, name string) bool {
		_, err := os.Stat(filepath.Join(h.root, name))
		return err == nil
	}

	t.Run("ask", func(t *testing.T) {
		h := newHarness(t)
		script(h)
		run := h.start(Limits{})
		h.want(run, store.RunAwaitingApproval, ReasonApproval)
		if exists(h, "new.txt") {
			t.Fatal("patch applied without approval")
		}
		// El parche y el comando esperan juntos (TASK-053).
		if aw, _ := h.r.Awaiting(context.Background(), run.ID); len(aw) != 2 {
			t.Fatalf("awaiting %+v", aw)
		}
		h.approveAll(run.ID, true)
		h.want(h.resume(run.ID), store.RunCompleted, "")
		if h.read("copy.txt") != "hola\n" {
			t.Fatal("the command did not run after the patch")
		}
		for _, a := range h.actions(run.ID) {
			if a.AutoApproved {
				t.Fatalf("%s marked auto-approved", a.Tool)
			}
		}
	})

	t.Run("accept_edits", func(t *testing.T) {
		h := newHarness(t)
		h.setMode(store.PermissionAcceptEdits)
		script(h)
		run := h.start(Limits{})
		h.want(run, store.RunAwaitingApproval, ReasonApproval)
		acts := h.actions(run.ID)
		if !exists(h, "new.txt") || exists(h, "copy.txt") || acts[0].State != store.ActionDone || !acts[0].AutoApproved ||
			acts[1].State != store.ActionAwaitingApproval || acts[1].AutoApproved {
			t.Fatalf("actions %+v", acts)
		}
		h.approveAll(run.ID, true)
		h.want(h.resume(run.ID), store.RunCompleted, "")
	})

	t.Run("no_ask", func(t *testing.T) {
		h := newHarness(t)
		h.setMode(store.PermissionNoAsk)
		script(h)
		run := h.start(Limits{})
		h.want(run, store.RunCompleted, "")
		if h.read("copy.txt") != "hola\n" {
			t.Fatal("the command did not run")
		}
		// Mismo registro que una aprobación manual: plan guardado, marca y
		// la misma secuencia de estados.
		for _, a := range h.actions(run.ID) {
			if !a.AutoApproved || a.Proposal == "" || a.State != store.ActionDone {
				t.Fatalf("%+v", a)
			}
		}
		if p, err := CommandPlanOf(h.actions(run.ID)[1]); err != nil || p.Command != "cat new.txt > copy.txt" || p.ExitCode == nil || *p.ExitCode != 0 {
			t.Fatalf("plan %+v %v", p, err)
		}
		if strings.Contains(h.path(run.ID), string(store.RunAwaitingApproval)) {
			t.Fatalf("path %s", h.path(run.ID))
		}
		res := lastResults(h.model.last())
		if len(res) != 2 || res[0].Status != protocol.ResultOK || res[1].Status != protocol.ResultOK {
			t.Fatalf("results %+v", res)
		}
		var auto int
		for _, e := range h.events {
			if e.Kind == EventAutoApproved {
				auto++
			}
			if e.Kind == EventApprovalNeeded {
				t.Fatal("approval_needed emitted in no_ask")
			}
		}
		if auto != 2 {
			t.Fatalf("auto_approved events: %d", auto)
		}
	})
}

// El modo se lee en cada propuesta: lo que ya espera sigue esperando, lo
// siguiente usa el modo nuevo.
func TestPermissionModeChangesMidRun(t *testing.T) {
	h := newHarness(t, call("run_command", cmdArgs("touch one")), call("run_command", cmdArgs("touch two")), final("x"))
	run := h.start(Limits{})
	h.want(run, store.RunAwaitingApproval, ReasonApproval)
	h.setMode(store.PermissionNoAsk)
	h.want(h.resume(run.ID), store.RunAwaitingApproval, ReasonApproval)
	h.approveAll(run.ID, true)
	h.want(h.resume(run.ID), store.RunCompleted, "")
	acts := h.actions(run.ID)
	if acts[0].AutoApproved || !acts[1].AutoApproved {
		t.Fatalf("%+v", acts)
	}
	h.read("two")
}

// Un comando aprobado por el modo que se corta a mitad queda indeterminado
// con su plan, como uno aprobado a mano.
func TestAutoApprovedCommandCrash(t *testing.T) {
	h := newHarness(t, call("run_command", cmdArgs("echo x >> count.txt")), final("x"))
	h.setMode(store.PermissionNoAsk)
	h.crashAt("command_started", 1)
	if _, err := h.r.Start(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"}); err == nil ||
		!strings.Contains(err.Error(), "simulated crash") {
		t.Fatalf("err %v", err)
	}
	h.restart()
	runs, _ := h.st.ListRuns(context.Background(), h.chat.ID)
	run := h.resume(runs[0].ID)
	h.want(run, store.RunIndeterminate, ReasonUnknown)
	ind, _ := h.r.Indeterminate(context.Background(), run.ID)
	if len(ind) != 1 || !ind[0].AutoApproved {
		t.Fatalf("%+v", ind)
	}
	if p, err := CommandPlanOf(ind[0]); err != nil || p.Command != "echo x >> count.txt" {
		t.Fatalf("plan %+v %v", p, err)
	}
}

// Un parche aprobado por el modo que se corta antes de escribir se aplica al
// reanudar (reconciliación con la versión base).
func TestAutoApprovedPatchCrash(t *testing.T) {
	h := newHarness(t)
	h.write("a.txt", "uno\n")
	h.model.inner = &model.Scripted{Replies: []string{call("apply_patch", patchArgs(h, "a.txt", "uno", "dos")), final("x")}}
	h.setMode(store.PermissionAcceptEdits)
	h.crashAt("patch_started", 1)
	if _, err := h.r.Start(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"}); err == nil {
		t.Fatal("no crash")
	}
	h.restart()
	runs, _ := h.st.ListRuns(context.Background(), h.chat.ID)
	h.want(h.resume(runs[0].ID), store.RunCompleted, "")
	if h.read("a.txt") != "dos\n" {
		t.Fatalf("file %q", h.read("a.txt"))
	}
}
