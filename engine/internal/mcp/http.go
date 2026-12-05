package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Servidores remotos (TASK-035, ADR-0036): transporte streamable HTTP de MCP
// (2025-03-26 en adelante) y, como respaldo, el HTTP+SSE antiguo
// (2024-11-05).
//
// Streamable HTTP: cada mensaje del cliente es un POST al endpoint. La
// respuesta a una petición llega como JSON o como un flujo de eventos (SSE)
// que puede traer antes notificaciones y peticiones del servidor. El servidor
// puede dar una sesión (Mcp-Session-Id) que se repite en cada POST; si
// responde 404 con una sesión, la sesión terminó y el cliente queda cerrado
// (el Manager abre otra al usarlo). El cliente no abre el flujo GET de
// mensajes del servidor: lo que este mande fuera de una respuesta se pierde
// (por ejemplo, tools/list_changed), y la lista se renueva al reabrir.
//
// HTTP+SSE antiguo: un GET abre un flujo de eventos cuyo primer evento
// (endpoint) dice a dónde mandar los POST; las respuestas llegan por ese
// flujo.
//
// El token de OAuth (Spec.Auth) va solo a la URL del servidor (y al endpoint
// del transporte antiguo, que debe ser del mismo origen). Las redirecciones a
// otro origen se rechazan.

// StatusError es una respuesta HTTP inesperada del servidor.
type StatusError struct {
	Code int
	Body string // comienzo del cuerpo, en una línea
}

func (e *StatusError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("the server answered HTTP %d", e.Code)
	}
	return fmt.Sprintf("the server answered HTTP %d: %s", e.Code, e.Body)
}

// ErrSessionExpired: el servidor dio por terminada la sesión (404). Una
// petición rechazada así no llegó a hacerse: se puede repetir con otra.
var ErrSessionExpired = fmt.Errorf("%w: the server ended the session", ErrClosed)

// Plazos del transporte HTTP.
const (
	notifyTimeout = 30 * time.Second
	deleteTimeout = 2 * time.Second
	maxErrBody    = 300
)

type httpTransport struct {
	c       *Client
	hc      *http.Client
	url     *url.URL
	headers map[string]string
	auth    TokenSource
	legacy  bool

	base   context.Context // vive hasta close
	cancel context.CancelFunc

	mu       sync.Mutex
	session  string
	protocol string
	postURL  *url.URL // transporte antiguo: del evento endpoint

	closeOnce sync.Once
}

// HTTPClient es el cliente HTTP de los servidores remotos: sin plazo global
// (las respuestas pueden ser flujos largos; cada petición lleva el suyo) y
// sin redirecciones a otro origen.
var HTTPClient = &http.Client{CheckRedirect: sameOriginRedirect}

func sameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	if !SameOrigin(req.URL, via[0].URL) {
		return errors.New("the server redirected to another site")
	}
	return nil
}

// SameOrigin dice si dos URL tienen el mismo esquema, host y puerto.
func SameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}

func port(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

// CheckURL comprueba la URL de un servidor remoto o de un servidor de
// autorización: https, o http solo en esta máquina (servidores de prueba o
// locales), sin usuario ni fragmento.
func CheckURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil, errors.New("not a valid URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !IsLoopback(u.Hostname()) {
			return nil, errors.New("the URL must use https (http only for this computer)")
		}
	default:
		return nil, errors.New("the URL must use https")
	}
	if u.User != nil {
		return nil, errors.New("the URL cannot carry a user or password")
	}
	if u.Fragment != "" {
		return nil, errors.New("the URL cannot have a fragment (#)")
	}
	return u, nil
}

// IsLoopback dice si el host es esta máquina.
func IsLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func startHTTP(ctx context.Context, spec Spec, legacy bool) (*Client, error) {
	u, err := CheckURL(spec.URL)
	if err != nil {
		return nil, fmt.Errorf("server URL: %w", err)
	}
	c := newClient(spec)
	base, cancel := context.WithCancel(context.Background())
	t := &httpTransport{c: c, hc: HTTPClient, url: u, headers: spec.Headers, auth: spec.Auth, legacy: legacy, base: base, cancel: cancel}
	c.t = t
	if legacy {
		if err := t.connectLegacy(ctx); err != nil {
			t.close()
			return nil, err
		}
	}
	return c, nil
}

func (t *httpTransport) stderr() string { return "" }

func (t *httpTransport) setProtocol(v string) {
	t.mu.Lock()
	t.protocol = v
	t.mu.Unlock()
}

// merge da un contexto que termina con ctx o con el transporte.
func (t *httpTransport) merge(ctx context.Context) (context.Context, context.CancelFunc) {
	m, cancel := context.WithCancel(t.base)
	stop := context.AfterFunc(ctx, cancel)
	return m, func() { stop(); cancel() }
}

// do manda la petición con las cabeceras del servidor, la sesión y el token.
// Ante un 401 con token, pide uno nuevo (refresco) y repite una vez.
func (t *httpTransport) do(ctx context.Context, method string, target *url.URL, body []byte, accept string) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, target.String(), rd)
		if err != nil {
			return nil, err
		}
		for k, v := range t.headers {
			req.Header.Set(k, v)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		t.mu.Lock()
		if t.session != "" {
			req.Header.Set("Mcp-Session-Id", t.session)
		}
		if t.protocol != "" {
			req.Header.Set("MCP-Protocol-Version", t.protocol)
		}
		t.mu.Unlock()
		token := ""
		if t.auth != nil {
			if token, err = t.auth.Token(ctx); err != nil {
				return nil, err
			}
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
		}
		resp, err := t.hc.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized || (resp.StatusCode == http.StatusForbidden && insufficientScope(resp)) {
			ae := authErrorFrom(resp)
			drain(resp)
			if attempt == 0 && t.auth != nil && token != "" {
				if _, err := t.auth.Refresh(ctx, token); err == nil {
					continue
				} else if !errors.Is(err, ErrAuthRequired) {
					return nil, err
				}
			}
			return nil, ae
		}
		return resp, nil
	}
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
}

func statusError(resp *http.Response) *StatusError {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBody*4))
	resp.Body.Close()
	return &StatusError{Code: resp.StatusCode, Body: clip(oneLine(strings.ToValidUTF8(string(b), "")), maxErrBody)}
}

func (t *httpTransport) send(ctx context.Context, m message, key string) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	var done func()
	if key == "" {
		ctx, done = context.WithTimeout(t.base, notifyTimeout)
	} else {
		ctx, done = t.merge(ctx)
	}
	if t.legacy {
		defer done()
		t.mu.Lock()
		target := t.postURL
		t.mu.Unlock()
		resp, err := t.do(ctx, http.MethodPost, target, b, "")
		if err != nil {
			return t.sendErr(err)
		}
		if resp.StatusCode/100 != 2 {
			return statusError(resp)
		}
		drain(resp)
		return nil
	}
	resp, err := t.do(ctx, http.MethodPost, t.url, b, "application/json, text/event-stream")
	if err != nil {
		done()
		return t.sendErr(err)
	}
	if m.Method == "initialize" {
		if sid := resp.Header.Get("Mcp-Session-Id"); validSession(sid) {
			t.mu.Lock()
			t.session = sid
			t.mu.Unlock()
		}
	}
	switch {
	case resp.StatusCode == http.StatusAccepted:
		drain(resp)
		done()
		if key != "" {
			return errors.New("the server accepted the request but sent no answer")
		}
		return nil
	case resp.StatusCode == http.StatusNotFound && t.hasSession():
		drain(resp)
		done()
		t.c.finish(ErrSessionExpired)
		return ErrSessionExpired
	case resp.StatusCode/100 != 2:
		done()
		return statusError(resp)
	}
	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch ct {
	case "text/event-stream":
		go func() {
			defer done()
			defer resp.Body.Close()
			err := readSSE(resp.Body, func(event, data string) error {
				if event == "" || event == "message" {
					t.deliver(data)
				}
				return nil
			})
			if key != "" {
				if err == nil {
					err = errors.New("the server closed the stream before answering")
				}
				t.c.fail(key, t.sendErr(err))
			}
		}()
	case "application/json":
		go func() {
			defer done()
			defer resp.Body.Close()
			body, err := io.ReadAll(io.LimitReader(resp.Body, MaxMessageBytes+1))
			switch {
			case err != nil:
				err = t.sendErr(err)
			case len(body) > MaxMessageBytes:
				err = errTooLarge
			default:
				t.deliver(string(body))
				err = errors.New("the server answered without a response to the request")
			}
			if key != "" {
				t.c.fail(key, err) // no hace nada si ya llegó la respuesta
			}
		}()
	default:
		drain(resp)
		done()
		if key != "" {
			return fmt.Errorf("the server answered with an unexpected content type %q", ct)
		}
	}
	return nil
}

// sendErr explica un error de red sin repetir la URL entera.
func (t *httpTransport) sendErr(err error) error {
	if e := t.c.Err(); e != nil && t.base.Err() != nil {
		return e
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("could not reach %s: %w", t.url.Host, ue.Err)
	}
	return err
}

func (t *httpTransport) hasSession() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.session != ""
}

// validSession: el id de sesión solo lleva caracteres ASCII visibles.
func validSession(s string) bool {
	if s == "" || len(s) > 1024 {
		return false
	}
	for _, r := range s {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

// deliver entrega uno o varios mensajes (un lote JSON) al cliente.
func (t *httpTransport) deliver(data string) {
	data = strings.TrimSpace(data)
	if strings.HasPrefix(data, "[") {
		var batch []json.RawMessage
		if json.Unmarshal([]byte(data), &batch) == nil {
			for _, m := range batch {
				t.c.handle(m)
			}
		}
		return
	}
	if data != "" {
		t.c.handle([]byte(data))
	}
}

// connectLegacy abre el flujo de eventos del transporte antiguo y espera su
// evento endpoint.
func (t *httpTransport) connectLegacy(ctx context.Context) error {
	resp, err := t.do(t.base, http.MethodGet, t.url, nil, "text/event-stream")
	if err != nil {
		return t.sendErr(err)
	}
	if resp.StatusCode/100 != 2 {
		return statusError(resp)
	}
	if ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); ct != "text/event-stream" {
		drain(resp)
		return fmt.Errorf("the server did not open an event stream (content type %q)", ct)
	}
	endpoint := make(chan error, 1)
	go func() {
		defer resp.Body.Close()
		got := false
		err := readSSE(resp.Body, func(event, data string) error {
			switch {
			case event == "endpoint" && !got:
				got = true
				u, err := t.url.Parse(strings.TrimSpace(data))
				if err == nil && !SameOrigin(u, t.url) {
					err = errors.New("the server's message endpoint is on another site")
				}
				if err != nil {
					endpoint <- err
					return err
				}
				t.mu.Lock()
				t.postURL = u
				t.mu.Unlock()
				endpoint <- nil
			case event == "" || event == "message":
				t.deliver(data)
			}
			return nil
		})
		if !got {
			if err == nil {
				err = errors.New("the event stream closed before the server said where to send messages")
			}
			endpoint <- err
		}
		if err == nil {
			err = errors.New("the event stream closed")
		}
		t.c.finish(fmt.Errorf("%w: %v", ErrClosed, t.sendErr(err)))
	}()
	select {
	case err := <-endpoint:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// close termina la sesión (DELETE, sin esperar mucho) y corta todo lo que
// esté en curso.
func (t *httpTransport) close() {
	t.closeOnce.Do(func() {
		if !t.legacy && t.hasSession() {
			ctx, cancel := context.WithTimeout(t.base, deleteTimeout)
			if resp, err := t.do(ctx, http.MethodDelete, t.url, nil, ""); err == nil {
				drain(resp)
			}
			cancel()
		}
		t.cancel()
		t.c.finish(nil)
	})
}

// readSSE lee un flujo de eventos y llama a fn con cada uno (tipo y datos).
// Un evento de más de MaxMessageBytes corta el flujo.
func readSSE(r io.Reader, fn func(event, data string) error) error {
	br := bufio.NewReaderSize(r, 64<<10)
	var event string
	var data strings.Builder
	has := false
	for {
		line, err := readLine(br, MaxMessageBytes)
		if err != nil && len(line) == 0 {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		l := strings.TrimRight(string(line), "\r\n")
		switch {
		case l == "":
			if has {
				if ferr := fn(event, data.String()); ferr != nil {
					return ferr
				}
			}
			event, has = "", false
			data.Reset()
		case strings.HasPrefix(l, ":"):
		default:
			field, value, _ := strings.Cut(l, ":")
			value = strings.TrimPrefix(value, " ")
			switch field {
			case "event":
				event = value
			case "data":
				if has {
					data.WriteByte('\n')
				}
				if data.Len()+len(value) > MaxMessageBytes {
					return errTooLarge
				}
				data.WriteString(value)
				has = true
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}
