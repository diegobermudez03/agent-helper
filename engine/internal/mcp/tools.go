package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Nombres de las herramientas del protocolo.
const (
	ListTool = "mcp_list"
	CallTool = "mcp_call"
)

// Límites de lo que se muestra a la IA y de las llamadas.
const (
	DefaultCallTimeout = 60 * time.Second
	MaxCallTimeout     = 600 * time.Second
	maxListDesc        = 300
	maxFullDesc        = 4 << 10
	maxSchemaShown     = 8 << 10
	maxInstructions    = 1 << 10
	maxToolNames       = 80
	maxPlanDesc        = 1 << 10
	MaxArgsBytes       = 256 << 10
)

// ListArgs son los argumentos de mcp_list.
type ListArgs struct {
	Server string `json:"server"`
	Tool   string `json:"tool"`
}

// CallArgs son los argumentos de mcp_call.
type CallArgs struct {
	Server         string          `json:"server"`
	Tool           string          `json:"tool"`
	Arguments      json.RawMessage `json:"arguments"`
	TimeoutSeconds int             `json:"timeout_seconds"`
}

// CallPlan es una llamada validada, lista para aprobar: lo que ve el usuario
// y lo que se ejecuta.
type CallPlan struct {
	ServerID       string          `json:"server_id"`
	Server         string          `json:"server"`
	Tool           string          `json:"tool"`
	Title          string          `json:"title,omitempty"`
	Description    string          `json:"description,omitempty"`
	Arguments      json.RawMessage `json:"arguments"`
	ReadOnly       bool            `json:"read_only,omitempty"`
	Destructive    bool            `json:"destructive,omitempty"`
	TimeoutSeconds int             `json:"timeout_seconds"`
}

// Error es un error de la herramienta, en inglés para el modelo.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

func errf(format string, args ...any) error { return &Error{Message: fmt.Sprintf(format, args...)} }

// Register añade mcp_list y mcp_call al registro.
func (m *Manager) Register(reg *tools.Registry) error {
	if err := reg.Register(tools.Definition{
		Name: ListTool,
		Description: "List the MCP servers the user connected (outside services and apps) and their tools. " +
			"No args: every server with its tool names. With server: its tools and their arguments. With server and tool: that tool's full description and JSON schema.",
		Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
			"server": {Type: "string", Description: "Server name, from mcp_list.", MaxLength: tools.Ptr(100)},
			"tool":   {Type: "string", Description: "Tool name (needs server).", MaxLength: tools.Ptr(200)},
		}},
		Run:   tools.Typed(m.list),
		Class: tools.ClassRead,
	}); err != nil {
		return err
	}
	return reg.Register(tools.Definition{
		Name: CallTool,
		Description: "Call a tool of an MCP server the user connected (see mcp_list for its arguments). " +
			"The user sees the server, tool and arguments before it runs.",
		Params: &tools.Schema{Type: "object", Required: []string{"server", "tool"}, Properties: map[string]*tools.Schema{
			"server":          {Type: "string", Description: "Server name.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(100)},
			"tool":            {Type: "string", Description: "Tool name.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(200)},
			"arguments":       {Type: "object", Description: "The tool's arguments, as its schema says.", Free: true},
			"timeout_seconds": {Type: "integer", Description: "Default 60.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxCallTimeout / time.Second))},
		}},
		Effect: tools.TypedEffect(m.Prepare, m.Execute, m.status),
		Class:  tools.ClassMCP,
	})
}

// find busca un servidor habilitado por nombre (sin distinguir mayúsculas).
func (m *Manager) find(ctx context.Context, name string) (Spec, []Spec, error) {
	all, err := m.Servers(ctx)
	if err != nil {
		return Spec{}, nil, err
	}
	for _, s := range all {
		if strings.EqualFold(s.Name, strings.TrimSpace(name)) {
			return s, all, nil
		}
	}
	return Spec{}, all, errf("there is no connected MCP server named %q (connected: %s)", name, names(all))
}

func names(all []Spec) string {
	if len(all) == 0 {
		return "none"
	}
	n := make([]string, len(all))
	for i, s := range all {
		n[i] = s.Name
	}
	return strings.Join(n, ", ")
}

func (m *Manager) toolsOf(ctx context.Context, s Spec) (*Client, []Tool, error) {
	var c *Client
	var ts []Tool
	err := m.withClient(ctx, s, func(cl *Client) error {
		var err error
		c = cl
		ts, err = cl.Tools(ctx)
		return err
	})
	if err != nil {
		return nil, nil, startErr(s, err)
	}
	return c, ts, nil
}

// withClient da el cliente del servidor a fn. Si el servidor remoto dio por
// terminada la sesión, la petición no llegó a hacerse: se repite una vez con
// una sesión nueva.
func (m *Manager) withClient(ctx context.Context, s Spec, fn func(*Client) error) error {
	for attempt := 0; ; attempt++ {
		c, err := m.Client(ctx, s)
		if err != nil {
			return &startError{err}
		}
		err = fn(c)
		if attempt == 0 && errors.Is(err, ErrSessionExpired) {
			continue
		}
		return err
	}
}

type startError struct{ err error }

func (e *startError) Error() string { return e.err.Error() }
func (e *startError) Unwrap() error { return e.err }

// startErr explica a la IA por qué no se pudo usar un servidor.
func startErr(s Spec, err error) error {
	var se *startError
	switch {
	case errors.Is(err, ErrAuthRequired):
		return errf("the MCP server %q needs the user to sign in (or sign in again); they can do it in the agent-helper panel (Connectors, Connect)", s.Name)
	case errors.As(err, &se):
		return errf("%v. The user can check it in the agent-helper panel (Connectors)", err)
	}
	return errf("the MCP server %q did not list its tools: %v", s.Name, err)
}

func (m *Manager) list(ctx context.Context, a ListArgs) (tools.Output, error) {
	if strings.TrimSpace(a.Server) == "" {
		if a.Tool != "" {
			return tools.Output{}, errf("tool needs server")
		}
		return m.listServers(ctx)
	}
	s, _, err := m.find(ctx, a.Server)
	if err != nil {
		return tools.Output{}, err
	}
	c, ts, err := m.toolsOf(ctx, s)
	if err != nil {
		return tools.Output{}, err
	}
	if a.Tool != "" {
		t, ok := findTool(ts, a.Tool)
		if !ok {
			return tools.Output{}, errf("the server %q has no tool %q (tools: %s)", s.Name, a.Tool, toolNames(ts, maxToolNames))
		}
		return tools.Output{Text: describeTool(s.Name, t), External: Source(s.Name, "")}, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Tools of %s", s.Name)
	if info := c.Info(); info.Name != "" {
		fmt.Fprintf(&b, " (%s)", strings.TrimSpace(info.Name+" "+info.Version))
	}
	fmt.Fprintf(&b, ". Call one with mcp_call {\"server\":%q,\"tool\":\"<name>\",\"arguments\":{…}}; * = required.\n", s.Name)
	if ins := strings.TrimSpace(c.Info().Instructions); ins != "" {
		fmt.Fprintf(&b, "Server instructions: %s\n", clip(oneLine(ins), maxInstructions))
	}
	if len(ts) == 0 {
		b.WriteString("(no tools)\n")
	}
	for _, t := range ts {
		fmt.Fprintf(&b, "- %s %s: %s%s\n", t.Name, Signature(t.InputSchema), clip(oneLine(t.Description), maxListDesc), hint(t))
	}
	// Las descripciones e instrucciones las escribe el servidor (ADR-0029).
	return tools.Output{Text: b.String(), External: Source(s.Name, "")}, nil
}

// Source nombra un servidor MCP (y una herramienta suya) como fuente de
// contenido externo (ADR-0029).
func Source(server, tool string) string {
	if tool == "" {
		return "MCP " + server
	}
	return "MCP " + server + "/" + tool
}

func (m *Manager) listServers(ctx context.Context) (tools.Output, error) {
	all, err := m.Servers(ctx)
	if err != nil {
		return tools.Output{}, err
	}
	if len(all) == 0 {
		return tools.Output{Text: "The user has not connected any MCP server. They can add one in the agent-helper panel (Connectors)."}, nil
	}
	lines := make([]string, len(all))
	var wg sync.WaitGroup
	for i, s := range all {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, ts, err := m.toolsOf(ctx, s)
			if err != nil {
				lines[i] = fmt.Sprintf("- %s: unavailable: %v", s.Name, err)
				return
			}
			label := s.Name
			if info := c.Info(); info.Name != "" && !strings.EqualFold(info.Name, s.Name) {
				label += " (" + info.Name + ")"
			}
			lines[i] = fmt.Sprintf("- %s: %d tools: %s", label, len(ts), toolNames(ts, maxToolNames))
		}()
	}
	wg.Wait()
	return tools.Output{Text: "MCP servers connected by the user (mcp_list with \"server\" shows a server's tools and their arguments):\n" +
		strings.Join(lines, "\n") + "\n"}, nil
}

func findTool(ts []Tool, name string) (Tool, bool) {
	for _, t := range ts {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

func toolNames(ts []Tool, max int) string {
	if len(ts) == 0 {
		return "none"
	}
	n := make([]string, 0, min(len(ts), max))
	for i, t := range ts {
		if i == max {
			n = append(n, fmt.Sprintf("… (%d more)", len(ts)-max))
			break
		}
		n = append(n, t.Name)
	}
	return strings.Join(n, ", ")
}

func hint(t Tool) string {
	switch {
	case t.ReadOnly():
		return " [read-only]"
	case t.Annotations != nil && t.Annotations.DestructiveHint != nil && *t.Annotations.DestructiveHint:
		return " [destructive]"
	}
	return ""
}

func describeTool(server string, t Tool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s / %s", server, t.Name)
	if title := t.Title; title != "" {
		fmt.Fprintf(&b, " (%s)", title)
	}
	b.WriteString(hint(t) + "\n")
	if d := strings.TrimSpace(t.Description); d != "" {
		b.WriteString(clip(d, maxFullDesc) + "\n")
	}
	schema := "{}"
	if len(t.InputSchema) > 0 {
		var v any
		if json.Unmarshal(t.InputSchema, &v) == nil {
			if c, err := json.Marshal(v); err == nil {
				schema = string(c)
			}
		}
	}
	fmt.Fprintf(&b, "Arguments (JSON schema): %s\n", clip(schema, maxSchemaShown))
	return b.String()
}

// Prepare valida la llamada sin hacerla: el servidor existe, la herramienta
// también y los argumentos cumplen su esquema. Lanza el servidor si hacía
// falta (para conocer sus herramientas), pero no llama nada.
func (m *Manager) Prepare(ctx context.Context, a CallArgs) (*CallPlan, error) {
	s, _, err := m.find(ctx, a.Server)
	if err != nil {
		return nil, err
	}
	_, ts, err := m.toolsOf(ctx, s)
	if err != nil {
		return nil, err
	}
	t, ok := findTool(ts, strings.TrimSpace(a.Tool))
	if !ok {
		return nil, errf("the server %q has no tool %q (tools: %s)", s.Name, a.Tool, toolNames(ts, maxToolNames))
	}
	args := a.Arguments
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	if len(args) > MaxArgsBytes {
		return nil, errf("the arguments take %d bytes; the limit is %d", len(args), MaxArgsBytes)
	}
	if err := ValidateArgs(t.InputSchema, args); err != nil {
		return nil, errf("%v. Check the tool's arguments with mcp_list {\"server\":%q,\"tool\":%q}", err, s.Name, t.Name)
	}
	var clean bytes.Buffer // compacto, sin perder la precisión de los números
	if err := json.Compact(&clean, args); err != nil {
		return nil, errf("arguments: invalid JSON")
	}
	timeout := a.TimeoutSeconds
	if timeout == 0 {
		timeout = int(DefaultCallTimeout / time.Second)
	}
	title := t.Title
	if title == "" && t.Annotations != nil {
		title = t.Annotations.Title
	}
	return &CallPlan{ServerID: s.ID, Server: s.Name, Tool: t.Name, Title: title, Description: clip(strings.TrimSpace(t.Description), maxPlanDesc),
		Arguments: clean.Bytes(), ReadOnly: t.ReadOnly(), Destructive: t.Destructive(), TimeoutSeconds: timeout}, nil
}

// Execute hace la llamada aprobada.
func (m *Manager) Execute(ctx context.Context, p *CallPlan) (tools.Output, error) {
	all, err := m.Servers(ctx)
	if err != nil {
		return tools.Output{}, err
	}
	var spec *Spec
	for i := range all {
		if all[i].ID == p.ServerID {
			spec = &all[i]
		}
	}
	if spec == nil {
		return tools.Output{}, errf("the MCP server %q is no longer connected (the user removed or turned it off)", p.Server)
	}
	cctx, cancel := context.WithTimeout(ctx, time.Duration(p.TimeoutSeconds)*time.Second)
	defer cancel()
	var res *CallResult
	err = m.withClient(cctx, *spec, func(c *Client) error {
		var err error
		res, err = c.Call(cctx, p.Tool, p.Arguments)
		return err
	})
	if err != nil {
		var se *startError
		if errors.As(err, &se) || errors.Is(err, ErrAuthRequired) {
			// No llegó al servidor: falla limpio.
			if ctx.Err() != nil {
				return tools.Output{}, ctx.Err()
			}
			return tools.Output{}, startErr(*spec, err)
		}
		if ctx.Err() != nil {
			return tools.Output{}, ctx.Err()
		}
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			return tools.Output{}, errf("the call to %s/%s timed out after %d s; it may or may not have taken effect", p.Server, p.Tool, p.TimeoutSeconds)
		}
		var re *RPCError
		if errors.As(err, &re) {
			return tools.Output{}, errf("the MCP server %q rejected the call: %s", p.Server, re.Message)
		}
		return tools.Output{}, errf("the call to %s/%s failed: %v", p.Server, p.Tool, err)
	}
	text := FormatResult(res)
	if res.IsError {
		if text == "" {
			text = "(no details)"
		}
		return tools.Output{}, &tools.ExternalError{Source: Source(p.Server, p.Tool),
			Err: errf("the tool %s/%s reported an error: %s", p.Server, p.Tool, text)}
	}
	if text == "" {
		text = "(the tool returned no content)"
	}
	return tools.Output{Text: text, External: Source(p.Server, p.Tool)}, nil
}

// status: tras un corte, repetir una herramienta que el servidor declara de
// solo lectura es seguro; cualquier otra queda para que el usuario confirme.
func (m *Manager) status(_ context.Context, p *CallPlan) (tools.EffectState, error) {
	if p.ReadOnly {
		return tools.EffectNotApplied, nil
	}
	return tools.EffectUnknown, nil
}

// FormatResult pasa el resultado de una herramienta a texto para la IA. Lo
// binario (imágenes, audio, recursos con blob) se describe sin incluirlo.
func FormatResult(r *CallResult) string {
	var parts []string
	for _, c := range r.Content {
		switch c.Type {
		case "text":
			parts = append(parts, c.Text)
		case "image", "audio":
			parts = append(parts, fmt.Sprintf("[%s %s, %s, not shown]", c.Type, c.MimeType, size(base64Len(c.Data))))
		case "resource_link":
			parts = append(parts, fmt.Sprintf("[resource link: %s %s]", c.Name, c.URI))
		case "resource":
			if c.Resource == nil {
				continue
			}
			if c.Resource.Text != "" || c.Resource.Blob == "" {
				parts = append(parts, fmt.Sprintf("[resource %s]\n%s", c.Resource.URI, c.Resource.Text))
			} else {
				parts = append(parts, fmt.Sprintf("[resource %s (%s, %s), not shown]", c.Resource.URI, c.Resource.MimeType, size(base64Len(c.Resource.Blob))))
			}
		default:
			parts = append(parts, fmt.Sprintf("[%s content, not shown]", c.Type))
		}
	}
	if len(parts) == 0 && len(r.StructuredContent) > 0 {
		var v any
		if json.Unmarshal(r.StructuredContent, &v) == nil {
			if b, err := json.Marshal(v); err == nil {
				return string(b)
			}
		}
	}
	return strings.Join(parts, "\n")
}

// base64Len es el tamaño de los datos decodificados, sin decodificarlos.
func base64Len(s string) int {
	s = strings.TrimSpace(s)
	return len(s)*3/4 - (len(s) - len(strings.TrimRight(s, "=")))
}

func size(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// clip recorta s a n bytes sin partir un carácter.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 {
		if r, sz := utf8.DecodeLastRuneInString(s); r != utf8.RuneError || sz > 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return s + "…"
}
