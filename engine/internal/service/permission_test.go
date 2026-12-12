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
		{"tool":"run_command","args":{"command":"` + cmdCopyHello + `"}}
	]},
	{"type":"final","text":"Listo."}
]`

// TASK-027: settings.update cambia el modo de permisos del motor; en "Sin
// preguntar" una tarea con un cambio de archivo y un comando termina sin
// decisiones, y las acciones salen marcadas como aprobadas por el modo.
func TestPermissionModeOverAPI(t *testing.T) {
	h := newHarness(t, 0)
	writeFile(t, filepath.Join(h.base, "scripts", "edit_run.json"), editAndRunScript)
	var set api.Settings
	h.must(api.MethodSettingsGet, struct{}{}, &set)
	if set.PermissionMode != api.PermissionAsk {
		t.Fatalf("modo por defecto %q", set.PermissionMode)
	}
	if err := h.call(api.MethodSettingsUpdate, api.UpdateSettingsParams{PermissionMode: ptr("yolo")}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("modo desconocido: %v", err)
	}
	h.must(api.MethodSettingsUpdate, api.UpdateSettingsParams{PermissionMode: ptr(api.PermissionNoAsk)}, &set)
	if set.PermissionMode != api.PermissionNoAsk {
		t.Fatalf("ajustes tras cambiar = %+v", set)
	}

	d := h.waitState(h.startRun("script:edit_run", "crea y copia").ID, api.RunCompleted)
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
	h.setMode(api.PermissionAsk)
	if err := os.Remove(filepath.Join(h.project, "hello.txt")); err != nil {
		t.Fatal(err)
	}
	d = h.waitState(h.startRun("script:edit_run", "otra vez").ID, api.RunAwaitingApproval)
	if d.Actions[0].State != api.ActionAwaitingApproval || d.Actions[0].AutoApproved {
		t.Fatalf("action = %+v", d.Actions[0])
	}
	h.must(api.MethodRunsCancel, api.RunParams{RunID: d.Run.ID}, nil)
}

// ADR-0053: los cuatro ajustes del motor se leen y se guardan juntos.
func TestSettingsRoundTrip(t *testing.T) {
	h := newHarness(t, 0)
	var set api.Settings
	h.must(api.MethodSettingsGet, struct{}{}, &set)
	if set.Workdir != "" || !set.AutoSend || set.MessageDelaySeconds == 0 {
		t.Fatalf("ajustes iniciales = %+v", set)
	}
	auto := false // por defecto la extensión envía sola
	h.must(api.MethodSettingsUpdate, api.UpdateSettingsParams{Workdir: &h.project, AutoSend: &auto, MessageDelaySeconds: iptr(30)}, &set)
	if set.Workdir != h.project || set.AutoSend || set.MessageDelaySeconds != 30 || set.PermissionMode != api.PermissionAsk {
		t.Fatalf("ajustes tras cambiar = %+v", set)
	}
	set = api.Settings{}
	h.must(api.MethodSettingsGet, struct{}{}, &set)
	if set.Workdir != h.project || set.AutoSend || set.MessageDelaySeconds != 30 {
		t.Fatalf("ajustes guardados = %+v", set)
	}
}
