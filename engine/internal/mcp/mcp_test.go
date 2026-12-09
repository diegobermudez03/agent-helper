package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/files"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp/mcptest"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

var serverBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "mcp-test-")
	if err != nil {
		panic(err)
	}
	serverBin = filepath.Join(dir, "mcp-testserver"+exeSuffix)
	out, err := exec.Command("go", "build", "-o", serverBin, "github.com/diegobermudez03/agent-helper/engine/cmd/mcp-testserver").CombinedOutput()
	if err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func spec(name string, args ...string) Spec {
	return Spec{ID: "srv_" + name, Name: name, Command: serverBin, Args: append([]string{"--name", name}, args...), Env: os.Environ()}
}

func start(t *testing.T, s Spec) *Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := Start(ctx, s, "test")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func alive(pid int) bool { return procAlive(pid) }

func TestClientToolsAndCalls(t *testing.T) {
	c := start(t, spec("notes", "--noise"))
	if c.Info().Name != "notes" || c.Info().ProtocolVersion != ProtocolVersion {
		t.Fatalf("info = %+v", c.Info())
	}
	ctx := context.Background()
	ts, err := c.Tools(ctx)
	if err != nil || len(ts) != 8 {
		t.Fatalf("tools = %v, %v", ts, err)
	}
	if !ts[0].ReadOnly() || ts[1].ReadOnly() || ts[1].Destructive() || !ts[2].Destructive() {
		t.Fatalf("hints: %+v", ts)
	}
	res, err := c.Call(ctx, "echo", json.RawMessage(`{"text":"hola"}`), nil)
	if err != nil || res.IsError || FormatResult(res) != "hola" {
		t.Fatalf("echo = %+v, %v", res, err)
	}
	res, err = c.Call(ctx, "fail", nil, nil)
	if err != nil || !res.IsError || FormatResult(res) != "something broke" {
		t.Fatalf("fail = %+v, %v", res, err)
	}
	res, err = c.Call(ctx, "picture", nil, nil)
	if want := fmt.Sprintf("here is a picture\n[image image/png, %d bytes, not shown]", len(mcptest.Picture())); err != nil || FormatResult(res) != want {
		t.Fatalf("picture = %q, %v", FormatResult(res), err)
	}
	_, err = c.Call(ctx, "nope", nil, nil)
	var re *RPCError
	if !errors.As(err, &re) || re.Code != -32602 {
		t.Fatalf("unknown tool err = %v", err)
	}
	if !strings.Contains(c.Stderr(), "starting") {
		t.Fatalf("stderr = %q", c.Stderr())
	}
}

func TestCallCancelAndClose(t *testing.T) {
	c := start(t, spec("slow"))
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	_, err := c.Call(ctx, "slow", json.RawMessage(`{"seconds":30}`), nil)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(t0) > 5*time.Second {
		t.Fatalf("cancel: %v after %v", err, time.Since(t0))
	}
	// Sigue vivo y responde.
	if _, err := c.Call(context.Background(), "echo", json.RawMessage(`{"text":"x"}`), nil); err != nil {
		t.Fatalf("after cancel: %v", err)
	}
	pid := c.t.(*stdioTransport).cmd.Process.Pid
	c.Close()
	if alive(pid) {
		t.Fatalf("process %d still alive after Close", pid)
	}
	if _, err := c.Call(context.Background(), "echo", json.RawMessage(`{"text":"x"}`), nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("after close: %v", err)
	}
}

func TestServerExits(t *testing.T) {
	// El servidor se va justo después de responder a initialize: en una
	// máquina rápida el cliente aún no mandó "initialized" y Start falla con
	// la tubería rota. Las dos cosas son una caída bien detectada.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := Start(ctx, spec("dies", "--exit-after-init"), "test")
	if err != nil {
		return
	}
	t.Cleanup(func() { c.Close() })
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("did not notice the exit")
	}
	if _, err := c.Tools(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("tools after exit: %v", err)
	}
}

func TestStartErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := Start(ctx, Spec{Command: "/nonexistent/server"}, "t"); err == nil {
		t.Fatal("expected error for missing command")
	}
	// Un programa que no habla MCP: termina sin responder.
	c, err := Start(ctx, Spec{Command: serverBin, Args: []string{"--die", "oops"}}, "t")
	if err == nil || c == nil || !strings.Contains(c.Stderr(), "oops") {
		t.Fatalf("non-MCP program: %v", err)
	}
}

func TestShellLaunchKeepsArgs(t *testing.T) {
	s := spec("with space", "--env", "MCP_TEST_SECRET")
	if testShell == "" {
		t.Skip("en este sistema los servidores MCP se lanzan sin shell")
	}
	s.Shell = testShell
	s.Env = append(os.Environ(), "MCP_TEST_SECRET=s3cr3t")
	c := start(t, s)
	if c.Info().Name != "with space" {
		t.Fatalf("name = %q", c.Info().Name)
	}
	res, err := c.Call(context.Background(), "echo", json.RawMessage(`{"text":"a b"}`), nil)
	if err != nil || FormatResult(res) != "a b MCP_TEST_SECRET=s3cr3t" {
		t.Fatalf("echo = %q, %v", FormatResult(res), err)
	}
}

// Un servidor por nombre (como uvx) se encuentra en PathFirst, con shell y
// sin ella, y el servidor ve esas carpetas primero en su PATH (ADR-0031).
func TestPathFirstFindsServer(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "it's bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// El nombre lleva la extensión de ejecutable del sistema (en Windows,
	// los guiones de pyenv y nodeenv son .cmd o .exe); la IA lo escribe sin
	// ella y lo encuentra la búsqueda del PATH.
	if err := os.Symlink(serverBin, filepath.Join(dir, "bundled-server"+exeSuffix)); err != nil {
		t.Skipf("no se pueden crear enlaces simbólicos: %v", err)
	}
	sep := string(os.PathListSeparator)
	for _, shell := range []string{testShell, ""} {
		s := Spec{ID: "srv_p", Name: "p", Command: "bundled-server", Args: []string{"--name", "p", "--env", "PATH"},
			Env: append(baseEnv(t), "PATH="+strings.Join(systemPathDirs(), sep)), Shell: shell, PathFirst: []string{dir}}
		c := start(t, s)
		res, err := c.Call(context.Background(), "echo", json.RawMessage(`{"text":"x"}`), nil)
		if err != nil || !strings.HasPrefix(FormatResult(res), "x PATH="+dir+sep) {
			t.Fatalf("shell %q: echo = %q, %v", shell, FormatResult(res), err)
		}
	}
}

func newManager(t *testing.T, specs *[]Spec) *Manager {
	m := NewManager(ManagerConfig{ClientVersion: "t", Catalog: func(context.Context) ([]Spec, error) { return *specs, nil }})
	t.Cleanup(m.Close)
	return m
}

func TestManagerReuseRestartAndStop(t *testing.T) {
	specs := []Spec{spec("a")}
	m := newManager(t, &specs)
	ctx := context.Background()
	c1, err := m.Client(ctx, specs[0])
	if err != nil {
		t.Fatal(err)
	}
	c2, _ := m.Client(ctx, specs[0])
	if c1 != c2 {
		t.Fatal("expected the same client")
	}
	changed := specs[0]
	changed.Args = append(changed.Args, "--noise")
	c3, err := m.Client(ctx, changed)
	if err != nil || c3 == c1 {
		t.Fatalf("expected a restart after a config change: %v", err)
	}
	select {
	case <-c1.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("old client not closed")
	}
	if st := m.Status(changed.ID); !st.Running {
		t.Fatalf("status = %+v", st)
	}
	m.Stop(changed.ID)
	if st := m.Status(changed.ID); st.Running {
		t.Fatalf("status after stop = %+v", st)
	}
	bad := Spec{ID: "srv_bad", Name: "bad", Command: serverBin, Args: []string{"--die", "broken"}}
	if _, err := m.Client(ctx, bad); err == nil {
		t.Fatal("expected start error")
	}
	if st := m.Status("srv_bad"); st.Error == "" || !strings.Contains(st.Stderr, "broken") {
		t.Fatalf("bad status = %+v", st)
	}
}

func TestManagerIdleReap(t *testing.T) {
	specs := []Spec{spec("idle")}
	m := NewManager(ManagerConfig{ClientVersion: "t", IdleTimeout: 200 * time.Millisecond,
		Catalog: func(context.Context) ([]Spec, error) { return specs, nil }})
	defer m.Close()
	c, err := m.Client(context.Background(), specs[0])
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("idle server not stopped")
	}
}

func TestProtocolTools(t *testing.T) {
	specs := []Spec{spec("notes"), spec("other")}
	m := newManager(t, &specs)
	reg := tools.NewRegistry()
	if err := m.Register(reg); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	out, err := reg.Execute(ctx, ListTool, json.RawMessage(`{}`))
	if err != nil || !strings.Contains(out.Text, "- notes: 8 tools: echo, write_note, slow, fail, picture, progress, structured, linked; has resources") || !strings.Contains(out.Text, "- other:") {
		t.Fatalf("list = %q, %v", out.Text, err)
	}
	out, err = reg.Execute(ctx, ListTool, json.RawMessage(`{"server":"NOTES"}`))
	if err != nil || !strings.Contains(out.Text, "- echo {text*: string}: Echo the text back. [read-only]") ||
		!strings.Contains(out.Text, "Server instructions: Test server") || out.External != "MCP notes" {
		t.Fatalf("list server = %+v, %v", out, err)
	}
	out, err = reg.Execute(ctx, ListTool, json.RawMessage(`{"server":"notes","tool":"write_note"}`))
	if err != nil || !strings.Contains(out.Text, `"required":["path","text"]`) {
		t.Fatalf("list tool = %q, %v", out.Text, err)
	}
	if _, err := reg.Execute(ctx, ListTool, json.RawMessage(`{"server":"nope"}`)); err == nil || !strings.Contains(err.Error(), "connected: notes, other") {
		t.Fatalf("unknown server: %v", err)
	}

	def, _ := reg.Get(CallTool)
	if def.PermissionClass() != tools.ClassMCP || def.Effect == nil {
		t.Fatalf("mcp_call def = %+v", def)
	}
	// Validación por esquema antes de llamar.
	for _, tc := range []struct{ args, want string }{
		{`{"server":"notes","tool":"echo","arguments":{}}`, `missing required property "text"`},
		{`{"server":"notes","tool":"echo","arguments":{"text":"x","extra":1}}`, `unknown property "extra"`},
		{`{"server":"notes","tool":"echo","arguments":{"text":5}}`, `arguments.text: expected string, got number`},
		{`{"server":"notes","tool":"nope"}`, `has no tool "nope"`},
	} {
		if err := reg.ValidateArgs(CallTool, json.RawMessage(tc.args)); err != nil {
			t.Fatalf("%s: registry validation: %v", tc.args, err)
		}
		if _, err := def.Effect.Prepare(ctx, json.RawMessage(tc.args)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err = %v, want %q", tc.args, err, tc.want)
		}
	}
	note := filepath.Join(t.TempDir(), "note.txt")
	args, _ := json.Marshal(map[string]any{"server": "notes", "tool": "write_note", "arguments": map[string]any{"path": note, "text": "hola", "big": json.Number("12345678901234567890")}})
	plan, err := def.Effect.Prepare(ctx, args)
	if err != nil {
		t.Fatal(err)
	}
	p := plan.(*CallPlan)
	if p.Server != "notes" || p.Tool != "write_note" || p.ReadOnly || p.TimeoutSeconds != 60 || !strings.Contains(string(p.Arguments), "12345678901234567890") {
		t.Fatalf("plan = %+v", p)
	}
	if _, err := os.Stat(note); err == nil {
		t.Fatal("Prepare must not call the tool")
	}
	raw, _ := json.Marshal(p)
	if st, _ := def.Effect.Status(ctx, raw); st != tools.EffectUnknown {
		t.Fatalf("status = %s", st)
	}
	res, err := def.Effect.Execute(ctx, raw)
	if err != nil || !strings.Contains(res.Text, "wrote 4 bytes") || res.External != "MCP notes/write_note" {
		t.Fatalf("execute = %+v, %v", res, err)
	}
	if b, _ := os.ReadFile(note); string(b) != "hola" {
		t.Fatalf("note = %q", b)
	}
	// Herramienta de solo lectura: repetir tras un corte es seguro.
	plan, _ = def.Effect.Prepare(ctx, json.RawMessage(`{"server":"notes","tool":"echo","arguments":{"text":"x"}}`))
	raw, _ = json.Marshal(plan)
	if st, _ := def.Effect.Status(ctx, raw); st != tools.EffectNotApplied {
		t.Fatalf("read-only status = %s", st)
	}
	// Error de la herramienta.
	plan, _ = def.Effect.Prepare(ctx, json.RawMessage(`{"server":"notes","tool":"fail"}`))
	raw, _ = json.Marshal(plan)
	var ext *tools.ExternalError
	if _, err := def.Effect.Execute(ctx, raw); err == nil || !strings.Contains(err.Error(), "reported an error: something broke") ||
		!errors.As(err, &ext) || ext.Source != "MCP notes/fail" {
		t.Fatalf("fail = %v", err)
	}
	// Tiempo agotado.
	plan, _ = def.Effect.Prepare(ctx, json.RawMessage(`{"server":"notes","tool":"slow","arguments":{"seconds":30},"timeout_seconds":1}`))
	raw, _ = json.Marshal(plan)
	if _, err := def.Effect.Execute(ctx, raw); err == nil || !strings.Contains(err.Error(), "timed out after 1 s") {
		t.Fatalf("timeout = %v", err)
	}
	// Servidor quitado entre la aprobación y la ejecución.
	specs = specs[1:]
	if _, err := def.Effect.Execute(ctx, raw); err == nil || !strings.Contains(err.Error(), "no longer connected") {
		t.Fatalf("removed server = %v", err)
	}
}

func TestNoServers(t *testing.T) {
	var specs []Spec
	m := newManager(t, &specs)
	reg := tools.NewRegistry()
	m.Register(reg)
	out, err := reg.Execute(context.Background(), ListTool, json.RawMessage(`{}`))
	if err != nil || !strings.Contains(out.Text, "has not connected any MCP server") {
		t.Fatalf("list = %q, %v", out.Text, err)
	}
}

func TestValidateArgs(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","required":["n"],"properties":{
		"n":{"type":"integer","minimum":1},
		"mode":{"enum":["a","b"]},
		"tags":{"type":"array","items":{"type":"string"},"maxItems":2},
		"opt":{"type":["string","null"]},
		"either":{"anyOf":[{"type":"string"},{"type":"number"}]},
		"ref":{"$ref":"#/defs/x"}}}`)
	ok := []string{`{"n":1}`, `{"n":2.0,"mode":"a","tags":["x"],"opt":null,"either":3,"ref":{"any":1},"free":true}`}
	for _, a := range ok {
		if err := ValidateArgs(schema, json.RawMessage(a)); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
	bad := map[string]string{
		`{}`:                           `missing required property "n"`,
		`{"n":0}`:                      `arguments.n: must be >= 1`,
		`{"n":1.5}`:                    `expected integer`,
		`{"n":1,"mode":"c"}`:           `must be one of: "a", "b"`,
		`{"n":1,"tags":["a","b","c"]}`: `at most 2 items`,
		`{"n":1,"tags":[1]}`:           `arguments.tags[0]: expected string`,
		`{"n":1,"either":true}`:        `does not match any allowed form`,
		`[]`:                           `expected an object`,
	}
	for a, want := range bad {
		if err := ValidateArgs(schema, json.RawMessage(a)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", a, err, want)
		}
	}
	if err := ValidateArgs(nil, json.RawMessage(`{"x":1}`)); err != nil {
		t.Errorf("no schema: %v", err)
	}
	if got := Signature(schema); got != `{either: string|number, mode: "a"|"b", n*: integer, opt: string|null, ref: any, tags: [string]}` {
		t.Errorf("signature = %s", got)
	}
}

// richHarness es un Manager con un servidor y una carpeta de archivos, y el
// progreso que recibe por acción (TASK-056).
type richHarness struct {
	m        *Manager
	reg      *tools.Registry
	dir      string
	mu       sync.Mutex
	progress []Progress
	cleared  bool
}

func newRich(t *testing.T, s Spec) *richHarness {
	h := &richHarness{dir: t.TempDir()}
	specs := []Spec{s}
	h.m = NewManager(ManagerConfig{ClientVersion: "t", Catalog: func(context.Context) ([]Spec, error) { return specs, nil },
		Files: files.New(h.dir), OnProgress: func(ref tools.ActionRef, p *Progress) {
			if ref.ActionID != "act_1" {
				t.Errorf("progress for %+v", ref)
			}
			h.mu.Lock()
			defer h.mu.Unlock()
			if p == nil {
				h.cleared = true
				return
			}
			h.progress = append(h.progress, *p)
		}})
	t.Cleanup(h.m.Close)
	h.reg = tools.NewRegistry()
	if err := h.m.Register(h.reg); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *richHarness) run(t *testing.T, tool, args string) (tools.Output, error) {
	t.Helper()
	def, _ := h.reg.Get(tool)
	ctx := tools.WithAction(context.Background(), tools.ActionRef{RunID: "run_1", ActionID: "act_1"})
	plan, err := def.Effect.Prepare(ctx, json.RawMessage(args))
	if err != nil {
		return tools.Output{}, err
	}
	raw, _ := json.Marshal(plan)
	return def.Effect.Execute(ctx, raw)
}

var savedPath = regexp.MustCompile(`saved as file: (\S+?)\. Use it`)

// richChecks recorre recursos, imagen, progreso y resultados estructurados
// contra un servidor (stdio o HTTP).
func richChecks(t *testing.T, h *richHarness, server string) {
	ctx := context.Background()
	out, err := h.reg.Execute(ctx, ListTool, json.RawMessage(`{"server":"`+server+`"}`))
	if err != nil || !strings.Contains(out.Text, "- test://docs/readme Readme (text/markdown): Notes about the test server.") ||
		!strings.Contains(out.Text, "- test://images/dot.png dot.png (image/png, ") || !strings.Contains(out.Text, `mcp_read {"server":"`+server+`"`) {
		t.Fatalf("list resources = %q, %v", out.Text, err)
	}
	// Leer un recurso de texto.
	def, _ := h.reg.Get(ReadTool)
	if def.PermissionClass() != tools.ClassMCP || def.Effect == nil || !def.Guarded() {
		t.Fatalf("mcp_read def = %+v", def)
	}
	plan, err := def.Effect.Prepare(ctx, json.RawMessage(`{"server":"`+server+`","uri":"test://docs/readme"}`))
	if p, _ := plan.(*ReadPlan); err != nil || p.Name != "Readme" || p.MimeType != "text/markdown" || p.TimeoutSeconds != 60 {
		t.Fatalf("read plan = %+v, %v", plan, err)
	}
	raw, _ := json.Marshal(plan)
	if st, _ := def.Effect.Status(ctx, raw); st != tools.EffectNotApplied {
		t.Fatalf("read status = %s", st)
	}
	out, err = h.run(t, ReadTool, `{"server":"`+server+`","uri":"test://docs/readme"}`)
	if err != nil || out.Text != "[resource test://docs/readme (text/markdown)]\n"+mcptest.ReadmeText || out.External != "MCP "+server {
		t.Fatalf("read readme = %+v, %v", out, err)
	}
	if _, err := h.run(t, ReadTool, `{"server":"`+server+`","uri":"test://nope"}`); err == nil || !strings.Contains(err.Error(), "Resource not found") {
		t.Fatalf("read missing = %v", err)
	}
	// Recurso binario: se guarda con sus bytes exactos.
	out, err = h.run(t, ReadTool, `{"server":"`+server+`","uri":"test://images/dot.png"}`)
	checkSaved(t, h, out, err, "resource test://images/dot.png image/png")
	// Imagen en el resultado de una herramienta.
	out, err = h.run(t, CallTool, `{"server":"`+server+`","tool":"picture"}`)
	checkSaved(t, h, out, err, "image image/png")
	if !strings.HasPrefix(out.Text, "here is a picture\n") {
		t.Fatalf("picture = %q", out.Text)
	}
	// Enlace a un recurso: dice cómo leerlo.
	out, err = h.run(t, CallTool, `{"server":"`+server+`","tool":"linked"}`)
	if err != nil || !strings.Contains(out.Text, `[resource link: readme.md test://docs/readme (text/markdown); read it with mcp_read {"server":"`+server+`","uri":"test://docs/readme"}]`) {
		t.Fatalf("linked = %q, %v", out.Text, err)
	}
	// structuredContent aparte del texto.
	out, err = h.run(t, CallTool, `{"server":"`+server+`","tool":"structured"}`)
	if err != nil || out.Text != "the sum is 5\nStructured result (JSON):\n{\"sum\":5}" {
		t.Fatalf("structured = %q, %v", out.Text, err)
	}
	// Progreso: llega mientras corre y el resultado trae el último.
	out, err = h.run(t, CallTool, `{"server":"`+server+`","tool":"progress","arguments":{"steps":3,"delay_ms":50}}`)
	if err != nil || out.Text != "done after 3 steps\n[last progress from the server: 3 of 3: step 3]" {
		t.Fatalf("progress = %q, %v", out.Text, err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.progress) != 3 || h.progress[0] != (Progress{Progress: 1, Total: 3, Message: "step 1"}) || !h.cleared {
		t.Fatalf("progress seen = %+v, cleared %v", h.progress, h.cleared)
	}
}

func checkSaved(t *testing.T, h *richHarness, out tools.Output, err error, what string) {
	t.Helper()
	m := savedPath.FindStringSubmatch(out.Text)
	if err != nil || m == nil || !strings.Contains(out.Text, "["+what+", ") {
		t.Fatalf("saved = %q, %v", out.Text, err)
	}
	p := m[1]
	if filepath.Dir(p) != filepath.Join(h.dir, "run_1") || filepath.Ext(p) != ".png" {
		t.Fatalf("path = %s", p)
	}
	b, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(b, mcptest.Picture()) {
		t.Fatalf("saved bytes = %v, %v", b, err)
	}
	// Windows no tiene bits de permiso (ADR-0052).
	if st, _ := os.Stat(p); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", st.Mode())
	}
	if q, err := exec.Command("xattr", "-p", "com.apple.quarantine", p).CombinedOutput(); err == nil {
		t.Fatalf("quarantine on the saved file: %s", q)
	}
}

func TestResourcesFilesProgressStdio(t *testing.T) {
	h := newRich(t, spec("rich"))
	richChecks(t, h, "rich")
}

func TestNoResources(t *testing.T) {
	// Sin carpeta de archivos ni acción: lo binario se describe sin guardar.
	specs := []Spec{spec("plain")}
	m := newManager(t, &specs)
	res := &CallResult{Content: []Content{{Type: "image", MimeType: "image/png", Data: mcptest.PictureBase64}}, StructuredContent: json.RawMessage(`{"a":1}`)}
	if got := m.format(context.Background(), "plain", res); !strings.Contains(got, "not shown") || !strings.Contains(got, `{"a":1}`) {
		t.Fatalf("format = %q", got)
	}
	// El texto que ya es el JSON estructurado no se repite.
	res = &CallResult{Content: []Content{{Type: "text", Text: "{ \"a\": 1 }"}}, StructuredContent: json.RawMessage(`{"a":1}`)}
	if got := FormatResult(res); got != `{ "a": 1 }` {
		t.Fatalf("dup = %q", got)
	}
	if got := FormatResult(&CallResult{StructuredContent: json.RawMessage(`{"a": 1}`)}); got != `{"a":1}` {
		t.Fatalf("only structured = %q", got)
	}
}
