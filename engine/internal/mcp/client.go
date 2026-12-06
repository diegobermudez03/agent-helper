// Package mcp es el cliente MCP del motor (TASK-023, ADR-0022): lanza los
// servidores stdio que configuró el usuario, descubre sus herramientas
// (tools/list) y las llama (tools/call). Expone a la IA dos herramientas del
// protocolo, mcp_list (lectura) y mcp_call (clase mcp, pasa por propuesta y
// por el modo de permisos), en lugar de listar todo de entrada (ADR-0016).
//
// Un servidor local es un proceso hijo en su propio grupo, con la entrada y
// la salida estándar como canal JSON-RPC (un mensaje por línea; stdio.go). Un
// servidor remoto habla por HTTP (streamable HTTP, o el HTTP+SSE antiguo como
// respaldo; http.go), con inicio de sesión OAuth si lo pide (TASK-035,
// ADR-0036). El motor pone un tope al tamaño de cada mensaje y un plazo a
// cada petición.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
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

// Transportes de un servidor.
const (
	TransportStdio = "stdio" // proceso local ("" también)
	TransportHTTP  = "http"  // streamable HTTP, con respaldo al HTTP+SSE antiguo
	TransportSSE   = "sse"   // HTTP+SSE antiguo (MCP 2024-11-05)
)

// Spec es un servidor listo para lanzar.
type Spec struct {
	ID   string
	Name string
	// Transport: TransportStdio (o vacío), TransportHTTP o TransportSSE.
	Transport string
	// URL y Headers: el servidor remoto y las cabeceras que se mandan en
	// cada petición (con los secretos ya puestos).
	URL     string
	Headers map[string]string
	// Auth da el token de acceso de OAuth de un servidor remoto; nil = sin
	// inicio de sesión. No entra en la huella de la configuración.
	Auth    TokenSource `json:"-"`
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

// transport lleva los mensajes entre el cliente y el servidor. Lo que llega
// del servidor lo entrega con Client.handle; cuando termina, llama a
// Client.finish.
type transport interface {
	// send manda un mensaje. key es el id de una petición ("" en
	// notificaciones y respuestas); ctx acota el envío (en HTTP, también la
	// lectura de la respuesta).
	send(ctx context.Context, m message, key string) error
	// close detiene el transporte y vuelve cuando terminó.
	close()
	// stderr es la cola de diagnóstico (lo que un proceso local escribió en
	// stderr).
	stderr() string
}

// Client es una conexión con un servidor en marcha.
type Client struct {
	spec Spec
	t    transport

	mu      sync.Mutex
	nextID  int64
	pending map[string]chan response
	closed  bool
	exitErr error
	tools   []Tool
	toolsOK bool
	// resources: el servidor declaró la capacidad de recursos.
	resources bool
	progress  map[string]func(Progress) // progressToken → quién escucha
	inflight  int
	lastUsed  time.Time

	done     chan struct{} // se cierra cuando el transporte terminó
	doneOnce sync.Once
	info     ServerInfo
}

func newClient(spec Spec) *Client {
	return &Client{spec: spec, pending: map[string]chan response{}, progress: map[string]func(Progress){}, done: make(chan struct{}), lastUsed: time.Now()}
}

// Start lanza el servidor (o se conecta a él) y hace el saludo de MCP
// (initialize). ctx acota el arranque; la conexión vive hasta Close o hasta
// que el servidor termine. Si el saludo falla, devuelve el cliente ya cerrado
// junto con el error, para leer su Stderr.
func Start(ctx context.Context, spec Spec, clientVersion string) (*Client, error) {
	switch spec.Transport {
	case "", TransportStdio:
		c, err := startStdio(spec)
		if err != nil {
			return nil, err
		}
		return c, c.handshake(ctx, clientVersion)
	case TransportHTTP:
		c, err := startHTTP(ctx, spec, false)
		if err == nil {
			err = c.handshake(ctx, clientVersion)
		}
		// Un servidor del transporte antiguo rechaza el POST del saludo: se
		// prueba con el flujo de eventos (compatibilidad de la especificación).
		var se *StatusError
		if errors.As(err, &se) && (se.Code == 400 || se.Code == 404 || se.Code == 405) {
			c2, err2 := startHTTP(ctx, spec, true)
			if err2 == nil {
				err2 = c2.handshake(ctx, clientVersion)
			}
			if err2 == nil {
				return c2, nil
			}
			if !errors.As(err2, &se) {
				return c2, err2 // habla el transporte antiguo, pero falló otra cosa
			}
		}
		return c, err
	case TransportSSE:
		c, err := startHTTP(ctx, spec, true)
		if err == nil {
			err = c.handshake(ctx, clientVersion)
		}
		return c, err
	}
	return nil, fmt.Errorf("unknown transport %q", spec.Transport)
}

func (c *Client) handshake(ctx context.Context, clientVersion string) error {
	if err := c.initialize(ctx, clientVersion); err != nil {
		c.Close()
		return err
	}
	return nil
}

// finish marca el cliente como terminado. err explica por qué, salvo que
// Close ya lo haya dicho.
func (c *Client) finish(err error) {
	c.doneOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		if c.exitErr == nil {
			if err == nil {
				err = ErrClosed
			}
			c.exitErr = err
		}
		c.mu.Unlock()
		close(c.done)
	})
}

// fail entrega un error a la petición key si sigue esperando.
func (c *Client) fail(key string, err error) {
	c.mu.Lock()
	ch := c.pending[key]
	c.mu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- response{err: err}:
	default:
	}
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
			Tools     *json.RawMessage `json:"tools"`
			Resources *json.RawMessage `json:"resources"`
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
	if h, ok := c.t.(*httpTransport); ok {
		h.setProtocol(res.ProtocolVersion)
	}
	c.mu.Lock()
	if res.Capabilities.Tools == nil {
		c.toolsOK = true // sin herramientas: no hace falta preguntar
	}
	c.resources = res.Capabilities.Resources != nil && string(*res.Capabilities.Resources) != "null"
	c.mu.Unlock()
	return c.notify("notifications/initialized", nil)
}

// Info es lo que el servidor dijo de sí mismo.
func (c *Client) Info() ServerInfo { return c.info }

// Spec es la especificación con la que se lanzó.
func (c *Client) Spec() Spec { return c.spec }

// Stderr es la cola de lo que el servidor escribió en stderr (diagnóstico;
// puede contener datos del usuario: no va a la IA).
func (c *Client) Stderr() string { return c.t.stderr() }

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

// Progress es una notificación de progreso del servidor
// (notifications/progress) durante una petición. Total es 0 si el servidor
// no lo sabe.
type Progress struct {
	Progress float64 `json:"progress"`
	Total    float64 `json:"total,omitempty"`
	Message  string  `json:"message,omitempty"`
}

// Call llama una herramienta (tools/call). Si ctx se cancela, avisa al
// servidor (notifications/cancelled) y devuelve el error del contexto: la
// llamada pudo haber ocurrido o no. onProgress, si no es nil, recibe las
// notificaciones de progreso del servidor mientras la llamada corre.
func (c *Client) Call(ctx context.Context, tool string, args json.RawMessage, onProgress func(Progress)) (*CallResult, error) {
	if len(bytes.TrimSpace(args)) == 0 || string(bytes.TrimSpace(args)) == "null" {
		args = json.RawMessage("{}")
	}
	params := map[string]any{"name": tool, "arguments": args}
	if onProgress != nil {
		token := c.progressToken(onProgress)
		defer c.dropProgress(token)
		params["_meta"] = map[string]any{"progressToken": token}
	}
	raw, err := c.request(ctx, "tools/call", params)
	if err != nil {
		return nil, err
	}
	var res CallResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("tools/call: invalid result: %w", err)
	}
	return &res, nil
}

var progressSeq atomic.Int64

func (c *Client) progressToken(fn func(Progress)) string {
	token := "ah-" + strconv.FormatInt(progressSeq.Add(1), 10)
	c.mu.Lock()
	c.progress[token] = fn
	c.mu.Unlock()
	return token
}

func (c *Client) dropProgress(token string) {
	c.mu.Lock()
	delete(c.progress, token)
	c.mu.Unlock()
}

// onProgress entrega una notificación de progreso a quien la espera.
func (c *Client) onProgress(params json.RawMessage) {
	var p struct {
		Token    json.RawMessage `json:"progressToken"`
		Progress float64         `json:"progress"`
		Total    float64         `json:"total"`
		Message  string          `json:"message"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	var token string
	if json.Unmarshal(p.Token, &token) != nil {
		token = string(bytes.TrimSpace(p.Token)) // un servidor que lo devuelve como número
	}
	c.mu.Lock()
	fn := c.progress[token]
	c.mu.Unlock()
	if fn != nil {
		fn(Progress{Progress: p.Progress, Total: p.Total, Message: p.Message})
	}
}

// Resource es un recurso del servidor (resources/list).
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
	Size        int64  `json:"size,omitempty"`
}

// HasResources dice si el servidor declaró que tiene recursos.
func (c *Client) HasResources() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.resources
}

// Resources lista los recursos del servidor (resources/list, con paginación
// hasta max).
func (c *Client) Resources(ctx context.Context, max int) ([]Resource, bool, error) {
	if !c.HasResources() {
		return nil, false, nil
	}
	var all []Resource
	cursor := ""
	for page := 0; page < 20; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := c.request(ctx, "resources/list", params)
		if err != nil {
			return nil, false, fmt.Errorf("resources/list: %w", err)
		}
		var res struct {
			Resources  []Resource `json:"resources"`
			NextCursor string     `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return nil, false, fmt.Errorf("resources/list: invalid result: %w", err)
		}
		for _, r := range res.Resources {
			if r.URI == "" {
				continue
			}
			if len(all) == max {
				return all, true, nil
			}
			all = append(all, r)
		}
		if res.NextCursor == "" || res.NextCursor == cursor {
			break
		}
		cursor = res.NextCursor
	}
	return all, false, nil
}

// ReadResource lee un recurso (resources/read).
func (c *Client) ReadResource(ctx context.Context, uri string) ([]ResourceValue, error) {
	raw, err := c.request(ctx, "resources/read", map[string]any{"uri": uri})
	if err != nil {
		return nil, err
	}
	var res struct {
		Contents []ResourceValue `json:"contents"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("resources/read: invalid result: %w", err)
	}
	return res.Contents, nil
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
	if err := c.t.send(ctx, message{JSONRPC: "2.0", ID: json.RawMessage(key), Method: method, Params: p}, key); err != nil {
		if ctx.Err() != nil {
			_ = c.notify("notifications/cancelled", map[string]any{"requestId": id, "reason": "cancelled by the engine"})
			return nil, ctx.Err()
		}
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
	return c.t.send(context.Background(), m, "")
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
		switch m.Method {
		case "notifications/tools/list_changed":
			c.mu.Lock()
			c.toolsOK, c.tools = false, nil
			c.mu.Unlock()
		case "notifications/progress":
			c.onProgress(m.Params)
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

// Close cierra la conexión: un proceso local recibe el cierre de su entrada
// y, si no termina, señales a su grupo; en HTTP se termina la sesión. Vuelve
// cuando terminó.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.exitErr == nil {
		c.exitErr = fmt.Errorf("%w: it was stopped", ErrClosed)
	}
	c.mu.Unlock()
	c.t.close()
	<-c.done
	return nil
}
