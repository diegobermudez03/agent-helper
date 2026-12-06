package service

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp/mcptest"
)

// TASK-056: la IA lee un recurso (con su tarjeta), recibe una imagen como
// archivo de la tarea y el panel ve el progreso de una llamada larga.
func TestMCPResourceBinaryProgress(t *testing.T) {
	h := newHarness(t, 0)
	bin := testServer(t)
	var srv api.MCPServer
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: "notes", Command: bin, Args: []string{"--name", "notes-server"}}, &srv)

	writeFile(t, filepath.Join(h.base, "scripts", "rich.json"), `[
		{"type":"tool_calls","calls":[{"tool":"mcp_list","args":{"server":"notes"}}]},
		{"type":"tool_calls","calls":[{"tool":"mcp_read","args":{"server":"notes","uri":"test://docs/readme"}}]},
		{"type":"tool_calls","calls":[{"tool":"mcp_call","args":{"server":"notes","tool":"picture"}}]},
		{"type":"tool_calls","calls":[{"tool":"mcp_call","args":{"server":"notes","tool":"progress","arguments":{"steps":4,"delay_ms":400}}}]},
		{"type":"final","text":"Listo."}]`)
	p, c := h.chat("script:rich")
	r := h.startRun(c.ID, "usa los recursos")

	// La lectura del recurso pide aprobación con su tarjeta.
	d := h.waitState(r.ID, api.RunAwaitingApproval)
	if !strings.Contains(d.Actions[0].Output, "- test://docs/readme Readme (text/markdown)") || !strings.Contains(d.Actions[0].Output, "mcp_read") {
		t.Fatalf("mcp_list %+v", d.Actions[0])
	}
	a := awaitingAction(t, d)
	if e := a.Effect; e == nil || a.Tool != "mcp_read" || e.Kind != "mcp" || e.Server != "notes" || e.Resource != "test://docs/readme" ||
		e.ResourceName != "Readme" || e.ResourceMimeType != "text/markdown" || e.Tool != "" || !e.ReadOnly {
		t.Fatalf("mcp_read view %+v %+v", a, a.Effect)
	}
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: a.ID, Approve: true}, nil)

	// El resto, sin preguntar: tras leer el recurso (contenido externo,
	// ADR-0029) cada llamada al conector pide aprobación igualmente.
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, PermissionMode: ptr(api.PermissionNoAsk)}, nil)

	// Mientras corre progress, la vista trae su progreso.
	var seen *api.Progress
	deadline := time.Now().Add(15 * time.Second)
	for seen == nil && time.Now().Before(deadline) {
		d = api.RunDetail{}
		h.must(api.MethodRunsGet, api.RunParams{RunID: r.ID}, &d)
		for _, x := range d.Actions {
			if x.Tool == "mcp_call" && x.State == api.ActionStarted && x.Progress != nil {
				seen = x.Progress
			}
			if x.State == api.ActionAwaitingApproval && len(x.Guard) > 0 {
				h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: x.ID, Approve: true}, nil)
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if seen == nil || seen.Total != 4 || seen.Progress < 1 || !strings.HasPrefix(seen.Message, "step ") {
		t.Fatalf("progress in the view: %+v", seen)
	}
	d = h.waitState(r.ID, api.RunCompleted)
	if d.Actions[1].Output != "[resource test://docs/readme (text/markdown)]\n"+mcptest.ReadmeText || d.Actions[1].External != "MCP notes" {
		t.Fatalf("read %+v", d.Actions[1])
	}
	m := regexp.MustCompile(`saved as file: (\S+?)\. Use it`).FindStringSubmatch(d.Actions[2].Output)
	if m == nil || filepath.Dir(m[1]) != filepath.Join(h.base, "files", r.ID) {
		t.Fatalf("picture %+v", d.Actions[2])
	}
	if b, err := os.ReadFile(m[1]); err != nil || !bytes.Equal(b, mcptest.Picture()) {
		t.Fatalf("saved image %v %v", b, err)
	}
	if out, err := exec.Command("xattr", "-p", "com.apple.quarantine", m[1]).CombinedOutput(); err == nil {
		t.Fatalf("the saved image is quarantined: %s", out)
	}
	if last := d.Actions[3]; last.Progress != nil || !strings.HasSuffix(last.Output, "[last progress from the server: 4 of 4: step 4]") {
		t.Fatalf("progress result %+v", last)
	}

	// La limpieza borra los archivos de una tarea terminada vieja, no los
	// de una en curso.
	old := time.Now().Add(-filesMaxAge - time.Hour)
	os.Chtimes(filepath.Dir(m[1]), old, old)
	live := filepath.Join(h.base, "files", "run_live")
	os.MkdirAll(live, 0o700)
	os.Chtimes(live, old, old)
	h.svc.pruneFiles(func(runID string) bool { return runID == "run_live" })
	if _, err := os.Stat(m[1]); !os.IsNotExist(err) {
		t.Fatalf("old task files not pruned: %v", err)
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatalf("running task files pruned: %v", err)
	}
}
