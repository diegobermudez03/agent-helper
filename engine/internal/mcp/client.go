// Package mcp es el cliente MCP del motor (TASK-023, ADR-0022): lanza los
// servidores stdio que configuró el usuario, descubre sus herramientas
// (tools/list) y las llama (tools/call). Expone a la IA dos herramientas del
// protocolo, mcp_list (lectura) y mcp_call (clase mcp, pasa por propuesta y
// por el modo de permisos), en lugar de listar todo de entrada (ADR-0016).
//
// Cada servidor es un proceso hijo en su propio grupo, con la entrada y la
// salida estándar como canal JSON-RPC (un mensaje por línea). El motor pone
// un tope al tamaño de cada mensaje, un plazo a cada petición y, al cerrar,
// cierra la entrada, espera un poco, y termina y mata el grupo.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ProtocolVersion es la versión de MCP que pide el cliente. Acepta las de
// SupportedVersions si el servidor responde con otra.
const ProtocolVersion = "2025-06-18"

// SupportedVersions son las versiones de MCP que el cliente entiende.
var SupportedVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// Límites del canal.
const (
	MaxMessageBytes = 16 << 20 // por mensaje del servidor
	stderrKeep      = 8 << 10  // cola de stderr que se conserva para diagnóstico
	closeWait       = 2 * time.Second
)

// Spec es un servidor listo para lanzar.
type Spec struct {
	ID      string
	Name    string
	Command string
	Args    []string
	// Env es el entorno completo del proceso (ya filtrado y con los
	// secretos del servidor).
	Env []string
	// Dir es la carpeta de trabajo del proceso; vacía = la del motor.
	Dir string
	// Shell, si no está vacío, lanza el comando a través de la shell del
	// usuario con perfil (-l): así encuentra npx, uvx o node del PATH de
	// Homebrew aunque el motor lo haya lanzado Chrome con un entorno mínimo.
	Shell string
	// PathFirst son carpetas que van al principio del PATH (el Python
	// incluido y uvx, ADR-0031), después del perfil de la shell.
	PathFirst []string
}

// Tool es una herramienta de un servidor (tools/list).
type Tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
	Annotations *Annotations    `json:"annotations,omitempty"`
}

// Annotations son las pistas del servidor sobre una herramienta. No son
// garantías: el motor solo usa ReadOnlyHint para saber si repetir una llamada
// cortada es seguro, nunca para saltarse una aprobación.
type Annotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    *bool  `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool  `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool  `json:"idempotentHint,omitempty"`
	OpenWorldHint   *bool  `json:"openWorldHint,omitempty"`
}

// ReadOnly dice si el servidor declara que la herramienta no cambia nada.
func (t Tool) ReadOnly() bool {
	return t.Annotations != nil && t.Annotations.ReadOnlyHint != nil && *t.Annotations.ReadOnlyHint
}

// Destructive dice si el servidor declara que la herramienta puede borrar o
// sobrescribir algo. Por defecto (sin pista y sin ser de solo lectura), MCP
// la considera destructiva.
func (t Tool) Destructive() bool {
	if t.ReadOnly() {
		return false
	}
	return t.Annotations == nil || t.Annotations.DestructiveHint == nil || *t.Annotations.DestructiveHint
}

// ServerInfo es lo que el servidor dijo de sí mismo al iniciar.
type ServerInfo struct {
	Name            string `json:"name"`
	Version         string `json:"version,omitempty"`
	ProtocolVersion string `json:"-"`
	Instructions    string `json:"-"`
}

// Content es un elemento del resultado de tools/call.
type Content struct {
	Type     string         `json:"type"`
	Text     string         `json:"text,omitempty"`
	Data     string         `json:"data,omitempty"`
	MimeType string         `json:"mimeType,omitempty"`
	URI      string         `json:"uri,omitempty"`
	Name     string         `json:"name,omitempty"`
	Resource *ResourceValue `json:"resource,omitempty"`
}

// ResourceValue es un recurso incrustado en un resultado.
type ResourceValue struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"`
}

// CallResult es el resultado de tools/call.
type CallResult struct {
	Content           []Content       `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
}

// RPCError es un error JSON-RPC devuelto por el servidor.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string { return fmt.Sprintf("server error %d: %s", e.Code, e.Message) }

// ErrClosed: el servidor terminó o se cerró.
var ErrClosed = errors.New("the MCP server is not running")

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type response struct {
	result json.RawMessage
	err    error
}

// Client es una conexión con un servidor en marcha.
type Client struct {
	spec  Spec
	cmd   *exec.Cmd
	stdin io.WriteCloser
	wmu   sync.Mutex

	mu       sync.Mutex
	nextID   int64
	pending  map[string]chan response
	closed   bool
	exitErr  error
	tools    []Tool
	toolsOK  bool
	inflight int
	lastUsed time.Time

	done   chan struct{} // se cierra cuando el proceso terminó y el lector salió
	stderr *tail
	info   ServerInfo
}

// Start lanza el servidor y hace el saludo de MCP (initialize). ctx acota el
// arranque; el proceso vive hasta Close o hasta que termine solo. Si el
// saludo falla, devuelve el cliente ya cerrado junto con el error, para leer
// su Stderr.
func Start(ctx context.Context, spec Spec, clientVersion string) (*Client, error) {
	if spec.Command == "" {
		return nil, errors.New("the server has no command")
	}
	var cmd *exec.Cmd
	env := spec.Env
	if spec.Shell != "" {
		// exec "$0" "$@": la shell solo carga el perfil y se reemplaza por el
		// comando, con los argumentos tal cual (sin volver a partirlos).
		cmd = exec.Command(spec.Shell, append([]string{"-l", "-c", pathFirstScript(spec.PathFirst) + `exec "$0" "$@"`, spec.Command}, spec.Args...)...)
	} else {
		env = withPathFirst(env, spec.PathFirst)
		cmd = exec.Command(lookPathIn(spec.Command, spec.PathFirst), spec.Args...)
	}
	cmd.Env = env
	cmd.Dir = spec.Dir
	// Si un nieto retiene stderr tras salir el servidor, Wait no espera más.
	cmd.WaitDelay = closeWait
	newProcessGroup(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c := &Client{spec: spec, cmd: cmd, stdin: stdin, pending: map[string]chan response{}, done: make(chan struct{}),
		stderr: &tail{max: stderrKeep}, lastUsed: time.Now()}
	cmd.Stderr = c.stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("could not start %q: %w", spec.Command, unwrapExec(err))
	}
	go c.read(stdout)
	if err := c.initialize(ctx, clientVersion); err != nil {
		c.Close()
		return c, err
	}
	return c, nil
}

func unwrapExec(err error) error {
	var ee *exec.Error
	if errors.As(err, &ee) {
		return ee.Err
	}
	return err
}

func (c *Client) initialize(ctx context.Context, clientVersion string) error {
	params := map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "agent-helper", "version": clientVersion},
	}
	raw, err := c.request(ctx, "initialize", params)
	if err != nil {
		return fmt.Errorf("initialize: %w", err)
	}
	var res struct {
		ProtocolVersion string     `json:"protocolVersion"`
		ServerInfo      ServerInfo `json:"serverInfo"`
		Instructions    string     `json:"instructions"`
		Capabilities    struct {
			Tools *json.RawMessage `json:"tools"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return fmt.Errorf("initialize: invalid result: %w", err)
	}
	supported := false
	for _, v := range SupportedVersions {
		supported = supported || v == res.ProtocolVersion
	}
	if !supported {
		return fmt.Errorf("the server speaks MCP %q; this engine supports %v", res.ProtocolVersion, SupportedVersions)
	}
	c.info = res.ServerInfo
	c.info.ProtocolVersion, c.info.Instructions = res.ProtocolVersion, res.Instructions
	if res.Capabilities.Tools == nil {
		c.mu.Lock()
		c.toolsOK = true // sin herramientas: no hace falta preguntar
		c.mu.Unlock()
	}
	return c.notify("notifications/initialized", nil)
}

// Info es lo que el servidor dijo de sí mismo.
func (c *Client) Info() ServerInfo { return c.info }

// Spec es la especificación con la que se lanzó.
func (c *Client) Spec() Spec { return c.spec }

// Stderr es la cola de lo que el servidor escribió en stderr (diagnóstico;
// puede contener datos del usuario: no va a la IA).
func (c *Client) Stderr() string { return c.stderr.String() }

// Done se cierra cuando el proceso terminó.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err dice por qué terminó el proceso (nil si sigue vivo).
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		return nil
	}
	if c.exitErr == nil {
		return ErrClosed
	}
	return c.exitErr
}

// Idle dice desde cuándo no se usa (cero si hay peticiones en curso).
func (c *Client) Idle(now time.Time) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inflight > 0 {
		return 0
	}
	return now.Sub(c.lastUsed)
}

// Tools devuelve las herramientas del servidor (tools/list, con paginación).
// Se guardan hasta que el servidor avise de un cambio.
func (c *Client) Tools(ctx context.Context) ([]Tool, error) {
	c.mu.Lock()
	if c.toolsOK {
		t := c.tools
		c.mu.Unlock()
		return t, nil
	}
	c.mu.Unlock()
	var all []Tool
	cursor := ""
	for page := 0; page < 50; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := c.request(ctx, "tools/list", params)
		if err != nil {
			return nil, fmt.Errorf("tools/list: %w", err)
		}
		var res struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return nil, fmt.Errorf("tools/list: invalid result: %w", err)
		}
		for _, t := range res.Tools {
			if t.Name != "" {
				all = append(all, t)
			}
		}
		if res.NextCursor == "" || res.NextCursor == cursor {
			break
		}
		cursor = res.NextCursor
	}
	c.mu.Lock()
	c.tools, c.toolsOK = all, true
	c.mu.Unlock()
	return all, nil
}

// Call llama una herramienta (tools/call). Si ctx se cancela, avisa al
// servidor (notifications/cancelled) y devuelve el error del contexto: la
// llamada pudo haber ocurrido o no.
func (c *Client) Call(ctx context.Context, tool string, args json.RawMessage) (*CallResult, error) {
	if len(bytes.TrimSpace(args)) == 0 || string(bytes.TrimSpace(args)) == "null" {
		args = json.RawMessage("{}")
	}
	raw, err := c.request(ctx, "tools/call", map[string]any{"name": tool, "arguments": args})
	if err != nil {
		return nil, err
	}
	var res CallResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("tools/call: invalid result: %w", err)
	}
	return &res, nil
}

// request manda una petición y espera su respuesta.
func (c *Client) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, c.Err()
	}
	c.nextID++
	id := c.nextID
	key := strconv.FormatInt(id, 10)
	ch := make(chan response, 1)
	c.pending[key] = ch
	c.inflight++
	c.lastUsed = time.Now()
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, key)
		c.inflight--
		c.lastUsed = time.Now()
		c.mu.Unlock()
	}()
	p, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	if err := c.write(message{JSONRPC: "2.0", ID: json.RawMessage(key), Method: method, Params: p}); err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		return r.result, r.err
	case <-ctx.Done():
		_ = c.notify("notifications/cancelled", map[string]any{"requestId": id, "reason": "cancelled by the engine"})
		return nil, ctx.Err()
	case <-c.done:
		// Puede que la respuesta haya llegado justo antes de terminar.
		select {
		case r := <-ch:
			return r.result, r.err
		default:
		}
		return nil, c.Err()
	}
}

func (c *Client) notify(method string, params any) error {
	m := message{JSONRPC: "2.0", Method: method}
	if params != nil {
		p, err := json.Marshal(params)
		if err != nil {
			return err
		}
		m.Params = p
	}
	return c.write(m)
}

func (c *Client) write(m message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := c.stdin.Write(b); err != nil {
		if e := c.Err(); e != nil {
			return e
		}
		return fmt.Errorf("%w: %v", ErrClosed, err)
	}
	return nil
}

// read lee mensajes del servidor hasta que cierra su salida.
func (c *Client) read(stdout io.Reader) {
	br := bufio.NewReaderSize(stdout, 64<<10)
	var readErr error
	for {
		line, err := readLine(br, MaxMessageBytes)
		if len(bytes.TrimSpace(line)) > 0 {
			c.handle(line)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				readErr = err
			}
			break
		}
	}
	if readErr != nil {
		killGroup(c.cmd) // mensaje demasiado grande: el canal ya no es fiable
	}
	waitErr := c.cmd.Wait()
	c.mu.Lock()
	c.closed = true
	switch {
	case c.exitErr != nil: // Close ya lo fijó
	case readErr != nil:
		c.exitErr = fmt.Errorf("%w: %v", ErrClosed, readErr)
	case waitErr != nil:
		c.exitErr = fmt.Errorf("%w: it exited (%v)", ErrClosed, waitErr)
	default:
		c.exitErr = fmt.Errorf("%w: it exited", ErrClosed)
	}
	c.mu.Unlock()
	close(c.done)
}

var errTooLarge = fmt.Errorf("a message from the server is larger than %d bytes", MaxMessageBytes)

func readLine(br *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := br.ReadSlice('\n')
		if len(buf)+len(chunk) > max {
			return nil, errTooLarge
		}
		buf = append(buf, chunk...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return buf, err
	}
}

func (c *Client) handle(line []byte) {
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		return // basura en stdout (un servidor que imprime de más): se ignora
	}
	switch {
	case m.Method != "" && len(m.ID) > 0:
		c.answer(m)
	case m.Method != "":
		if m.Method == "notifications/tools/list_changed" {
			c.mu.Lock()
			c.toolsOK, c.tools = false, nil
			c.mu.Unlock()
		}
	case len(m.ID) > 0:
		key := string(bytes.Trim(bytes.TrimSpace(m.ID), `"`))
		c.mu.Lock()
		ch := c.pending[key]
		c.mu.Unlock()
		if ch == nil {
			return
		}
		r := response{result: m.Result}
		if m.Error != nil {
			r.err = m.Error
		} else if len(m.Result) == 0 {
			r.err = errors.New("the server sent a response without result")
		}
		select {
		case ch <- r:
		default:
		}
	}
}

// answer responde a una petición del servidor. El cliente no declara
// capacidades (raíces, muestreo, elicitación): solo responde ping.
func (c *Client) answer(m message) {
	reply := message{JSONRPC: "2.0", ID: m.ID}
	if m.Method == "ping" {
		reply.Result = json.RawMessage("{}")
	} else {
		reply.Error = &RPCError{Code: -32601, Message: "method not supported by this client: " + m.Method}
	}
	_ = c.write(reply)
}

// Close cierra el servidor: cierra su entrada, espera un poco, y termina y
// mata el grupo de procesos. Vuelve cuando el proceso terminó.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.exitErr == nil {
		c.exitErr = fmt.Errorf("%w: it was stopped", ErrClosed)
	}
	c.mu.Unlock()
	c.wmu.Lock()
	_ = c.stdin.Close()
	c.wmu.Unlock()
	select {
	case <-c.done:
	case <-time.After(closeWait):
		terminateGroup(c.cmd)
		select {
		case <-c.done:
		case <-time.After(closeWait):
			killGroup(c.cmd)
			<-c.done
		}
	}
	killGroup(c.cmd) // lo que quede del grupo
	return nil
}

// tail guarda los últimos max bytes escritos.
type tail struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// pathFirstScript antepone dirs al PATH dentro del guion de la shell (tras
// leer el perfil, que en macOS reordena el PATH).
func pathFirstScript(dirs []string) string {
	if len(dirs) == 0 {
		return ""
	}
	q := make([]string, len(dirs))
	for i, d := range dirs {
		q[i] = "'" + strings.ReplaceAll(d, "'", `'\''`) + "'"
	}
	return "PATH=" + strings.Join(q, ":") + `"${PATH:+:$PATH}"; export PATH; `
}

// withPathFirst antepone dirs a la variable PATH de env (sin shell).
func withPathFirst(env, dirs []string) []string {
	if len(dirs) == 0 {
		return env
	}
	out := make([]string, 0, len(env)+1)
	path := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
			continue
		}
		out = append(out, kv)
	}
	p := strings.Join(dirs, string(os.PathListSeparator))
	if path != "" {
		p += string(os.PathListSeparator) + path
	}
	return append(out, "PATH="+p)
}

// lookPathIn busca un comando sin carpeta primero en dirs: exec.Command lo
// buscaría en el PATH del motor, no en el del proceso.
func lookPathIn(command string, dirs []string) string {
	if strings.ContainsAny(command, `/\`) {
		return command
	}
	for _, d := range dirs {
		if p, err := exec.LookPath(filepath.Join(d, command)); err == nil {
			return p
		}
	}
	return command
}
