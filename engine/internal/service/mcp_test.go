package service

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

var (
	mcpBinOnce sync.Once
	mcpBin     string
	mcpBinErr  error
)

// testServer compila cmd/mcp-testserver una vez por proceso de prueba.
func testServer(t *testing.T) string {
	t.Helper()
	mcpBinOnce.Do(func() {
		dir, err := os.MkdirTemp("", "svc-mcp-")
		if err != nil {
			mcpBinErr = err
			return
		}
		mcpBin = filepath.Join(dir, "mcp-testserver")
		if out, err := exec.Command("go", "build", "-o", mcpBin, "github.com/diegobermudez03/agent-helper/engine/cmd/mcp-testserver").CombinedOutput(); err != nil {
			mcpBinErr = fmt.Errorf("%v: %s", err, out)
		}
	})
	if mcpBinErr != nil {
		t.Fatal(mcpBinErr)
	}
	return mcpBin
}

func ptr[T any](v T) *T { return &v }

// TASK-023: el usuario configura un servidor MCP (con un secreto), la IA lo
// descubre con mcp_list, lista sus herramientas y llama dos con aprobación;
// el panel ve la llamada exacta antes de aprobarla.
func TestMCPOverAPI(t *testing.T) {
	h := newHarness(t, 0)
	bin := testServer(t)

	var srv api.MCPServer
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: "notes", Command: bin, Args: []string{"--name", "notes-server", "--env", "NOTES_TOKEN"},
		Env: map[string]string{"LOG_LEVEL": "debug"}, Secrets: map[string]*string{"NOTES_TOKEN": ptr("s3cr3t")}}, &srv)
	if srv.ID == "" || !srv.Enabled || !slices.Equal(srv.SecretNames, []string{"NOTES_TOKEN"}) || srv.Env["LOG_LEVEL"] != "debug" || srv.Tools != -1 {
		t.Fatalf("saved %+v", srv)
	}
	if v, err := h.keys.Get("mcp/" + srv.ID + "/NOTES_TOKEN"); err != nil || v != "s3cr3t" {
		t.Fatalf("keyring %q %v", v, err)
	}
	var raw json.RawMessage
	h.must(api.MethodMCPList, struct{}{}, &raw)
	if strings.Contains(string(raw), "s3cr3t") {
		t.Fatalf("mcp.list leaks the secret: %s", raw)
	}
	var test api.MCPTestResult
	h.must(api.MethodMCPTest, api.MCPServerParams{ID: srv.ID}, &test)
	if !test.OK || test.ServerName != "notes-server" || len(test.Tools) != 8 || !test.Tools[0].ReadOnly || !strings.Contains(test.Stderr, "starting") {
		t.Fatalf("test %+v", test)
	}

	note := filepath.Join(h.base, "note.txt")
	script, _ := json.Marshal([]any{
		map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "mcp_list", "args": map[string]any{}}}},
		map[string]any{"type": "tool_calls", "calls": []any{map[string]any{"tool": "mcp_list", "args": map[string]any{"server": "notes"}}}},
		map[string]any{"type": "tool_calls", "calls": []any{
			map[string]any{"tool": "mcp_call", "args": map[string]any{"server": "notes", "tool": "echo", "arguments": map[string]any{"text": "hola"}}},
			map[string]any{"tool": "mcp_call", "args": map[string]any{"server": "notes", "tool": "write_note", "arguments": map[string]any{"path": note, "text": "desde MCP"}}},
		}},
		map[string]any{"type": "final", "text": "Listo."},
	})
	writeFile(t, filepath.Join(h.base, "scripts", "mcp.json"), string(script))
	_, c := h.chat("script:mcp")
	r := h.startRun(c.ID, "usa el MCP")

	d := h.waitState(r.ID, api.RunAwaitingApproval)
	if !strings.Contains(d.Actions[0].Output, "- notes (notes-server): 8 tools: echo, write_note, slow, fail, picture, progress, structured, linked") {
		t.Fatalf("mcp_list %+v", d.Actions[0])
	}
	if !strings.Contains(d.Actions[1].Output, "- write_note {path*: string, text*: string}: Write a note") {
		t.Fatalf("mcp_list server %+v", d.Actions[1])
	}
	e := d.Actions[2].Effect
	if e == nil || e.Kind != "mcp" || e.Server != "notes" || e.Tool != "echo" || !e.ReadOnly || e.Destructive ||
		e.Arguments != "{\n  \"text\": \"hola\"\n}" || e.ToolDescription != "Echo the text back." || e.TimeoutSeconds != 60 {
		t.Fatalf("echo view %+v", d.Actions[2])
	}
	if d.Actions[2].State != "awaiting_approval" {
		t.Fatalf("echo state %s", d.Actions[2].State)
	}
	// Las dos llamadas del paso esperan juntas (TASK-053): aprobar la
	// primera no ejecuta nada hasta decidir la segunda.
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: d.Actions[2].ID, Approve: true}, nil)
	d = h.waitState(r.ID, api.RunAwaitingApproval)
	if d.Actions[2].State != "approved" || d.Actions[3].State != "awaiting_approval" {
		t.Fatalf("after the first decision: %s %s", d.Actions[2].State, d.Actions[3].State)
	}
	e = d.Actions[3].Effect
	if e == nil || e.Tool != "write_note" || e.ReadOnly || e.Destructive || !strings.Contains(e.Arguments, note) {
		t.Fatalf("write view %+v", d.Actions[3])
	}
	if _, err := os.Stat(note); err == nil {
		t.Fatal("the note exists before the approval")
	}
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: d.Actions[3].ID, Approve: true}, nil)
	d = h.waitState(r.ID, api.RunCompleted)
	if b, err := os.ReadFile(note); err != nil || string(b) != "desde MCP" {
		t.Fatalf("note %q %v", b, err)
	}
	// El servidor recibió su secreto y su entorno.
	if d.Actions[2].Status != "ok" || d.Actions[2].Output != "hola NOTES_TOKEN=s3cr3t" {
		t.Fatalf("echo done %+v", d.Actions[2])
	}
	var list api.MCPServersResult
	h.must(api.MethodMCPList, struct{}{}, &list)
	if len(list.Servers) != 1 || !list.Servers[0].Running || list.Servers[0].Tools != 8 || list.Servers[0].ServerName != "notes-server" || !list.SecretsSupported {
		t.Fatalf("list %+v", list)
	}

	// Sin preguntar: la llamada se hace sola y queda marcada.
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: c.ProjectID, PermissionMode: ptr(api.PermissionNoAsk)}, nil)
	writeFile(t, filepath.Join(h.base, "scripts", "mcp2.json"), `[
		{"type":"tool_calls","calls":[{"tool":"mcp_call","args":{"server":"NOTES","tool":"echo","arguments":{"text":"solo"}}}]},
		{"type":"final","text":"Hecho."}]`)
	_, c2 := h.chat("script:mcp2")
	r2 := h.startRun(c2.ID, "otra vez")
	d = h.waitState(r2.ID, api.RunCompleted)
	if !d.Actions[0].AutoApproved || d.Actions[0].Status != "ok" || !strings.HasPrefix(d.Actions[0].Output, "solo") {
		t.Fatalf("no_ask %+v", d.Actions[0])
	}

	// Apagado, la IA no lo ve; borrado, sus secretos salen del llavero.
	h.must(api.MethodMCPSave, api.SaveMCPParams{ID: srv.ID, Name: "notes", Command: bin, Enabled: ptr(false)}, &srv)
	if srv.Enabled || !slices.Equal(srv.SecretNames, []string{"NOTES_TOKEN"}) || srv.Running {
		t.Fatalf("disabled %+v", srv)
	}
	writeFile(t, filepath.Join(h.base, "scripts", "mcp3.json"), `[
		{"type":"tool_calls","calls":[{"tool":"mcp_list","args":{}}]},
		{"type":"final","text":"Nada."}]`)
	_, c3 := h.chat("script:mcp3")
	d = h.waitState(h.startRun(c3.ID, "lista").ID, api.RunCompleted)
	if !strings.Contains(d.Actions[0].Output, "has not connected any MCP server") {
		t.Fatalf("disabled list %+v", d.Actions[0])
	}
	h.must(api.MethodMCPRemove, api.MCPServerParams{ID: srv.ID}, nil)
	if keys := h.keys.Keys(); len(keys) != 0 {
		t.Fatalf("keyring after remove: %v", keys)
	}
	if err := h.call(api.MethodMCPRemove, api.MCPServerParams{ID: srv.ID}, nil); code(err) != api.CodeNotFound {
		t.Fatalf("remove twice: %v", err)
	}
}

func TestMCPSaveValidation(t *testing.T) {
	h := newHarness(t, 0)
	bin := testServer(t)
	var srv api.MCPServer
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: "a", Command: bin, Secrets: map[string]*string{"TOKEN": ptr("x")}}, &srv)
	for _, p := range []api.SaveMCPParams{
		{Name: "", Command: bin},
		{Name: "-bad", Command: bin},
		{Name: "ok", Command: ""},
		{Name: "A", Command: bin}, // nombre repetido (sin distinguir mayúsculas)
		{Name: "ok", Command: bin, Env: map[string]string{"1X": "v"}},
		{Name: "ok", Command: bin, Env: map[string]string{"T": "v"}, Secrets: map[string]*string{"T": ptr("v")}},
		{Name: "ok", Command: bin, Secrets: map[string]*string{"T": ptr("two\nlines")}},
		{ID: "mcp_missing", Name: "ok", Command: bin},
	} {
		err := h.call(api.MethodMCPSave, p, nil)
		if want := api.CodeInvalid; p.ID != "" {
			if code(err) != api.CodeNotFound {
				t.Errorf("%+v: %v", p, err)
			}
		} else if code(err) != want {
			t.Errorf("%+v: %v", p, err)
		}
	}
	// Una variable secreta que pasa a normal sale del llavero; null borra.
	h.must(api.MethodMCPSave, api.SaveMCPParams{ID: srv.ID, Name: "a", Command: bin, Env: map[string]string{"TOKEN": "public"},
		Secrets: map[string]*string{"OTHER": ptr("y")}}, &srv)
	if !slices.Equal(srv.SecretNames, []string{"OTHER"}) || srv.Env["TOKEN"] != "public" {
		t.Fatalf("%+v", srv)
	}
	if _, err := h.keys.Get("mcp/" + srv.ID + "/TOKEN"); err == nil {
		t.Fatal("old secret still in the keyring")
	}
	h.must(api.MethodMCPSave, api.SaveMCPParams{ID: srv.ID, Name: "a", Command: bin, Secrets: map[string]*string{"OTHER": nil}}, &srv)
	if len(srv.SecretNames) != 0 || len(h.keys.Keys()) != 0 {
		t.Fatalf("%+v %v", srv, h.keys.Keys())
	}
	// Un secreto que falta en el llavero se avisa.
	h.must(api.MethodMCPSave, api.SaveMCPParams{ID: srv.ID, Name: "a", Command: bin, Secrets: map[string]*string{"GONE": ptr("z")}}, &srv)
	h.keys.Delete("mcp/" + srv.ID + "/GONE")
	var list api.MCPServersResult
	h.must(api.MethodMCPList, struct{}{}, &list)
	if !slices.Equal(list.Servers[0].MissingSecrets, []string{"GONE"}) {
		t.Fatalf("%+v", list.Servers[0])
	}
	// Un servidor que no arranca: la prueba explica por qué.
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: "broken", Command: "/bin/sh", Args: []string{"-c", "echo nope >&2"}}, &srv)
	var test api.MCPTestResult
	h.must(api.MethodMCPTest, api.MCPServerParams{ID: srv.ID}, &test)
	if test.OK || test.Error == "" || !strings.Contains(test.Stderr, "nope") {
		t.Fatalf("broken test %+v", test)
	}
}
