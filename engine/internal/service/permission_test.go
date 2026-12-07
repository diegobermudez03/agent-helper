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

// TASK-027: chats.update cambia el modo de permisos del chat; en "Sin
// preguntar" una tarea con un cambio de archivo y un comando termina sin
// decisiones, y las acciones salen marcadas como aprobadas por el modo.
func TestPermissionModeOverAPI(t *testing.T) {
	h := newHarness(t, 0)
	writeFile(t, filepath.Join(h.base, "scripts", "edit_run.json"), editAndRunScript)
	p, c := h.chat("script:edit_run")
	if p.PermissionMode != "" || p.EffectivePermissionMode != api.PermissionAsk {
		t.Fatalf("new chat mode %q (effective %q)", p.PermissionMode, p.EffectivePermissionMode)
	}
	bad := "yolo"
	if err := h.call(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: p.ID, PermissionMode: &bad}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("unknown mode: %v", err)
	}
	mode := api.PermissionNoAsk
	var got api.ChatDetail
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: p.ID, PermissionMode: &mode}, &got)
	if got.PermissionMode != api.PermissionNoAsk || got.EffectivePermissionMode != api.PermissionNoAsk || got.Workdir != p.Workdir || got.Title != p.Title {
		t.Fatalf("after update = %+v", got)
	}
	var list api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &list)
	if len(list.Chats) != 1 || list.Chats[0].PermissionMode != api.PermissionNoAsk {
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
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: p.ID, PermissionMode: &mode}, &got)
	if err := os.Remove(filepath.Join(h.project, "hello.txt")); err != nil {
		t.Fatal(err)
	}
	d = h.waitState(h.startRun(c.ID, "otra vez").ID, api.RunAwaitingApproval)
	if d.Actions[0].State != api.ActionAwaitingApproval || d.Actions[0].AutoApproved {
		t.Fatalf("action = %+v", d.Actions[0])
	}
}

// TASK-068: el modo global vale para los chats sin modo propio; un chat con
// modo propio no cambia al cambiar el global, y "" lo devuelve al global.
func TestGlobalPermissionMode(t *testing.T) {
	h := newHarness(t, 0)
	writeFile(t, filepath.Join(h.base, "scripts", "edit_run.json"), editAndRunScript)
	_, follows := h.chat("script:edit_run")
	var own api.ChatDetail
	h.must(api.MethodChatsCreate, api.CreateChatParams{Workdir: h.project, Title: "propio", Provider: "script:edit_run",
		PermissionMode: api.PermissionAsk}, &own)

	var set api.Settings
	h.must(api.MethodSettingsGet, struct{}{}, &set)
	if set.PermissionMode != api.PermissionAsk {
		t.Fatalf("default global mode %q", set.PermissionMode)
	}
	h.must(api.MethodSettingsUpdate, api.UpdateSettingsParams{PermissionMode: ptr(api.PermissionNoAsk)}, &set)
	if set.PermissionMode != api.PermissionNoAsk {
		t.Fatalf("settings after update = %+v", set)
	}
	var list api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &list)
	for _, c := range list.Chats {
		want := api.PermissionNoAsk
		if c.ID == own.ID {
			want = api.PermissionAsk
		}
		if c.EffectivePermissionMode != want {
			t.Fatalf("chat %s effective mode %q, want %q", c.Title, c.EffectivePermissionMode, want)
		}
	}

	// El chat sin modo propio corre sin preguntar; el otro pregunta.
	d := h.waitState(h.startRun(follows.ID, "crea y copia").ID, api.RunCompleted)
	if !d.Actions[0].AutoApproved {
		t.Fatalf("action = %+v", d.Actions[0])
	}
	if err := os.Remove(filepath.Join(h.project, "hello.txt")); err != nil {
		t.Fatal(err)
	}
	d = h.waitState(h.startRun(own.ID, "otra vez").ID, api.RunAwaitingApproval)
	if d.Actions[0].State != api.ActionAwaitingApproval {
		t.Fatalf("own mode ignored: %+v", d.Actions[0])
	}
	h.must(api.MethodRunsCancel, api.RunParams{RunID: d.Run.ID}, nil)

	// "" quita el modo propio: el chat sigue al global.
	var got api.ChatDetail
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: own.ID, PermissionMode: ptr("")}, &got)
	if got.PermissionMode != "" || got.EffectivePermissionMode != api.PermissionNoAsk {
		t.Fatalf("back to global = %+v", got)
	}
}
