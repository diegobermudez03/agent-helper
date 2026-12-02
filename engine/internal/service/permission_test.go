package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

const editAndRunScript = `[
	{"type":"tool_calls","calls":[
		{"tool":"apply_patch","args":{"path":"hello.txt","base_version":"new","content":"hola\n"}},
		{"tool":"run_command","args":{"command":"cat hello.txt > copy.txt"}}
	]},
	{"type":"final","text":"Listo."}
]`

// TASK-027: projects.update cambia el modo de permisos; en "Sin preguntar"
// una tarea con un cambio de archivo y un comando termina sin decisiones, y
// las acciones salen marcadas como aprobadas por el modo.
func TestPermissionModeOverAPI(t *testing.T) {
	h := newHarness(t, 0)
	writeFile(t, filepath.Join(h.base, "scripts", "edit_run.json"), editAndRunScript)
	p, c := h.chat("script:edit_run")
	if p.PermissionMode != api.PermissionAsk {
		t.Fatalf("new project mode %q", p.PermissionMode)
	}
	bad := "yolo"
	if err := h.call(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, PermissionMode: &bad}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("unknown mode: %v", err)
	}
	mode := api.PermissionNoAsk
	var got api.ProjectDetail
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, PermissionMode: &mode}, &got)
	if got.PermissionMode != api.PermissionNoAsk || got.Workdir != p.Workdir || got.Name != p.Name {
		t.Fatalf("after update = %+v", got)
	}
	var list api.ProjectsResult
	h.must(api.MethodProjectsList, struct{}{}, &list)
	if len(list.Projects) != 1 || list.Projects[0].PermissionMode != api.PermissionNoAsk {
		t.Fatalf("list = %+v", list)
	}

	d := h.waitState(h.startRun(c.ID, "crea y copia").ID, api.RunCompleted)
	if len(d.Actions) != 2 {
		t.Fatalf("actions = %+v", d.Actions)
	}
	for _, a := range d.Actions {
		if !a.AutoApproved || a.Status != "ok" {
			t.Fatalf("action = %+v", a)
		}
	}
	if d.Actions[1].Command == nil || d.Actions[1].Command.ExitCode == nil || *d.Actions[1].Command.ExitCode != 0 {
		t.Fatalf("command = %+v", d.Actions[1].Command)
	}
	if b, err := os.ReadFile(filepath.Join(h.project, "copy.txt")); err != nil || string(b) != "hola\n" {
		t.Fatalf("copy.txt %q %v", b, err)
	}

	// De vuelta en Preguntar, el cambio espera la aprobación.
	mode = api.PermissionAsk
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, PermissionMode: &mode}, &got)
	if err := os.Remove(filepath.Join(h.project, "hello.txt")); err != nil {
		t.Fatal(err)
	}
	d = h.waitState(h.startRun(c.ID, "otra vez").ID, api.RunAwaitingApproval)
	if d.Actions[0].State != api.ActionAwaitingApproval || d.Actions[0].AutoApproved {
		t.Fatalf("action = %+v", d.Actions[0])
	}
}
