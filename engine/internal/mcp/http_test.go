package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/mcp/mcptest"
)

// remote sirve un servidor de prueba y devuelve su Spec.
func remote(t *testing.T, srv *mcptest.Server, transport string) (Spec, *httptest.Server) {
	t.Helper()
	if srv.Tools == nil {
		srv.Tools = &mcptest.Tools{Name: "remote"}
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return Spec{ID: "srv_remote", Name: "remote", Transport: transport, URL: ts.URL + "/mcp"}, ts
}

func startRemote(t *testing.T, s Spec) *Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := Start(ctx, s, "test")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func checkTools(t *testing.T, c *Client) {
	t.Helper()
	ctx := context.Background()
	ts, err := c.Tools(ctx)
	if err != nil || len(ts) != 8 || !ts[0].ReadOnly() {
		t.Fatalf("tools = %v, %v", ts, err)
	}
	res, err := c.Call(ctx, "echo", json.RawMessage(`{"text":"hola"}`), nil)
	if err != nil || res.IsError || !strings.HasPrefix(FormatResult(res), "hola") {
		t.Fatalf("echo = %+v, %v", res, err)
	}
	res, err = c.Call(ctx, "fail", nil, nil)
	if err != nil || !res.IsError {
		t.Fatalf("fail = %+v, %v", res, err)
	}
	var re *RPCError
	if _, err := c.Call(ctx, "nope", nil, nil); !errors.As(err, &re) || re.Code != -32602 {
		t.Fatalf("unknown tool: %v", err)
	}
}

// TASK-035: streamable HTTP con respuestas JSON y con flujos de eventos.
func TestHTTPStreamable(t *testing.T) {
	for _, sse := range []bool{false, true} {
		srv := &mcptest.Server{SSE: sse}
		s, _ := remote(t, srv, TransportHTTP)
		c := startRemote(t, s)
		if c.Info().Name != "remote" || c.Info().ProtocolVersion != ProtocolVersion {
			t.Fatalf("info = %+v", c.Info())
		}
		checkTools(t, c)
		if srv.Calls("echo") != 1 {
			t.Fatalf("calls = %d", srv.Calls("echo"))
		}
		// Varias llamadas a la vez.
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := c.Call(context.Background(), "echo", json.RawMessage(`{"text":"x"}`), nil); err != nil {
					errs <- err
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatalf("parallel: %v", err)
		}
		// Cancelar una llamada larga vuelve enseguida.
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		t0 := time.Now()
		_, err := c.Call(ctx, "slow", json.RawMessage(`{"seconds":30}`), nil)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(t0) > 5*time.Second {
			t.Fatalf("cancel: %v after %v", err, time.Since(t0))
		}
		c.Close()
		if _, err := c.Call(context.Background(), "echo", json.RawMessage(`{"text":"x"}`), nil); !errors.Is(err, ErrClosed) {
			t.Fatalf("after close: %v", err)
		}
	}
}

// El transporte antiguo: directo (sse) o como respaldo de http.
func TestHTTPLegacySSE(t *testing.T) {
	for _, tr := range []string{TransportSSE, TransportHTTP} {
		s, ts := remote(t, &mcptest.Server{Legacy: true}, tr)
		c := startRemote(t, s)
		if _, ok := c.t.(*httpTransport); !ok || !c.t.(*httpTransport).legacy {
			t.Fatalf("%s: not on the legacy transport", tr)
		}
		checkTools(t, c)
		// Si el servidor cierra el flujo, el cliente lo nota.
		ts.CloseClientConnections()
		select {
		case <-c.Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: did not notice the closed stream", tr)
		}
	}
}

// Una sesión que el servidor olvida (404): el Manager abre otra y repite.
func TestHTTPSessionExpired(t *testing.T) {
	srv := &mcptest.Server{}
	s, _ := remote(t, srv, TransportHTTP)
	m := NewManager(ManagerConfig{Catalog: func(context.Context) ([]Spec, error) { return []Spec{s}, nil }})
	defer m.Close()
	ctx := context.Background()
	if _, _, err := m.toolsOf(ctx, s); err != nil {
		t.Fatal(err)
	}
	srv.ExpireSessions()
	plan, err := m.Prepare(ctx, CallArgs{Server: "remote", Tool: "echo", Arguments: json.RawMessage(`{"text":"otra vez"}`)})
	if err != nil {
		t.Fatalf("prepare after expiry: %v", err)
	}
	srv.ExpireSessions()
	out, err := m.Execute(ctx, plan)
	if err != nil || !strings.HasPrefix(out.Text, "otra vez") {
		t.Fatalf("execute after expiry: %+v, %v", out, err)
	}
	if srv.Calls("echo") != 1 {
		t.Fatalf("echo calls = %d", srv.Calls("echo"))
	}
}

type fakeTokens struct {
	mu        sync.Mutex
	token     string
	next      string // lo que da Refresh ("" = hay que iniciar sesión)
	refreshes int
}

func (f *fakeTokens) Token(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.token, nil
}

func (f *fakeTokens) Refresh(_ context.Context, rejected string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refreshes++
	if f.next == "" {
		return "", &AuthError{}
	}
	f.token = f.next
	return f.token, nil
}

// Con inicio de sesión: sin token, el servidor dice dónde iniciarla; con un
// token rechazado, se refresca una vez y se repite.
func TestHTTPAuth(t *testing.T) {
	auth := &mcptest.AuthServer{}
	srv := &mcptest.Server{Auth: auth}
	s, ts := remote(t, srv, TransportHTTP)
	ctx := context.Background()
	_, err := Start(ctx, s, "test")
	var ae *AuthError
	if !errors.As(err, &ae) || !errors.Is(err, ErrAuthRequired) || ae.ResourceMetadata != ts.URL+"/.well-known/oauth-protected-resource/mcp" || ae.Scope != "mcp" {
		t.Fatalf("no token: %v (%+v)", err, ae)
	}
	tokens := &fakeTokens{token: "expired", next: auth.IssueToken(s.URL)}
	s.Auth = tokens
	c := startRemote(t, s)
	res, err := c.Call(ctx, "echo", json.RawMessage(`{"text":"hola"}`), nil)
	if err != nil || FormatResult(res) != "hola (as tester)" || tokens.refreshes != 1 {
		t.Fatalf("echo = %+v, %v, refreshes %d", res, err, tokens.refreshes)
	}
	// El token se revoca a mitad de la sesión y el refresco ya no vale.
	auth.Revoke()
	tokens.mu.Lock()
	tokens.next = ""
	tokens.mu.Unlock()
	if _, err := c.Call(ctx, "echo", json.RawMessage(`{"text":"x"}`), nil); !errors.Is(err, ErrAuthRequired) {
		t.Fatalf("revoked: %v", err)
	}
	for _, h := range srv.Authorizations() {
		if h != "" && !strings.HasPrefix(h, "Bearer ") {
			t.Fatalf("authorization header %q", h)
		}
	}
}

// Cabeceras propias (una clave de API) en cada petición.
func TestHTTPHeaders(t *testing.T) {
	srv := &mcptest.Server{}
	s, _ := remote(t, srv, TransportHTTP)
	s.Headers = map[string]string{"Authorization": "Bearer static-key"}
	c := startRemote(t, s)
	if _, err := c.Tools(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, h := range srv.Authorizations() {
		if h != "Bearer static-key" {
			t.Fatalf("authorization = %q", h)
		}
	}
}

// Una redirección a otro sitio no se sigue (el token no sale del servidor).
func TestHTTPRedirectToOtherSite(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the other site got a request with %q", r.Header.Get("Authorization"))
	}))
	defer other.Close()
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/mcp", http.StatusTemporaryRedirect)
	}))
	defer redir.Close()
	_, err := Start(context.Background(), Spec{Name: "r", Transport: TransportHTTP, URL: redir.URL + "/mcp", Auth: &fakeTokens{token: "secret"}}, "t")
	if err == nil || !strings.Contains(err.Error(), "another site") {
		t.Fatalf("redirect: %v", err)
	}
}

// Errores HTTP claros.
func TestHTTPErrors(t *testing.T) {
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream exploded", 502)
	}))
	defer broken.Close()
	_, err := Start(context.Background(), Spec{Name: "b", Transport: TransportHTTP, URL: broken.URL + "/mcp"}, "t")
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 502 || !strings.Contains(err.Error(), "upstream exploded") {
		t.Fatalf("502: %v", err)
	}
	_, err = Start(context.Background(), Spec{Name: "d", Transport: TransportHTTP, URL: "http://127.0.0.1:1/mcp"}, "t")
	if err == nil || !strings.Contains(err.Error(), "could not reach 127.0.0.1:1") {
		t.Fatalf("down: %v", err)
	}
}

func TestCheckURL(t *testing.T) {
	for _, ok := range []string{"https://mcp.example.com/mcp", "http://127.0.0.1:8080/mcp", "http://localhost/x", "http://[::1]:9/mcp"} {
		if _, err := CheckURL(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://mcp.example.com/mcp", "ftp://x/y", "https://user:pw@x.com/", "https://x.com/#frag", "javascript:alert(1)", "notaurl", "file:///etc/passwd"} {
		if _, err := CheckURL(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestParseChallenge(t *testing.T) {
	scheme, p := ParseChallenge(`Bearer resource_metadata="https://x.com/.well-known/oauth-protected-resource", scope="files:read files:write", error=invalid_token`)
	if scheme != "Bearer" || p["resource_metadata"] != "https://x.com/.well-known/oauth-protected-resource" || p["scope"] != "files:read files:write" || p["error"] != "invalid_token" {
		t.Fatalf("%s %v", scheme, p)
	}
	if _, p := ParseChallenge(`Bearer realm="a \"quoted\" one"`); p["realm"] != `a "quoted" one` {
		t.Fatalf("%v", p)
	}
}

// Recursos, imagen, progreso y estructurado por HTTP (TASK-056): JSON (las
// notificaciones convierten la respuesta en flujo), SSE y el transporte
// antiguo.
func TestResourcesFilesProgressHTTP(t *testing.T) {
	for _, c := range []struct {
		name string
		srv  *mcptest.Server
		tr   string
	}{{"json", &mcptest.Server{}, TransportHTTP}, {"sse", &mcptest.Server{SSE: true}, TransportHTTP}, {"legacy", &mcptest.Server{Legacy: true}, TransportSSE}} {
		t.Run(c.name, func(t *testing.T) {
			s, _ := remote(t, c.srv, c.tr)
			richChecks(t, newRich(t, s), s.Name)
		})
	}
}
