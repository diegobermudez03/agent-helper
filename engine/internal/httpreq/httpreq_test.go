package httpreq

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/files"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

var ctx = context.Background()

func str(s string) *string { return &s }

func prepare(t *testing.T, c *Client, a Args) *Plan {
	t.Helper()
	p, err := c.Prepare(ctx, a)
	if err != nil {
		t.Fatalf("prepare %+v: %v", a, err)
	}
	return p
}

func TestRequestAndResponse(t *testing.T) {
	var got struct {
		method, ua, ctype, auth, body, cookie string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.method, got.ua, got.ctype, got.auth, got.body, got.cookie = r.Method, r.UserAgent(), r.Header.Get("Content-Type"), r.Header.Get("Authorization"), string(b), r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "abc")
		w.WriteHeader(201)
		io.WriteString(w, `{"ok":true,"name":"ñandú"}`)
	}))
	defer srv.Close()
	c := New(Config{UserAgent: "agent-helper/test"})
	p := prepare(t, c, Args{Method: "post", URL: srv.URL + "/items?x=1#frag", Body: str(`{"a":1}`),
		Headers: map[string]string{"content-type": "application/json", "Authorization": "Bearer t"}})
	if p.Method != "POST" || p.URL != srv.URL+"/items?x=1" || len(p.Headers) != 2 || p.Headers[0].Name != "Authorization" || p.TimeoutSeconds != 30 {
		t.Fatalf("plan %+v", p)
	}
	out, err := c.Do(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if out.External != srv.URL+"/items?x=1" {
		t.Fatalf("external = %q", out.External)
	}
	if got.method != "POST" || got.ua != "agent-helper/test" || got.ctype != "application/json" || got.auth != "Bearer t" || got.body != `{"a":1}` || got.cookie != "" {
		t.Fatalf("server saw %+v", got)
	}
	for _, want := range []string{"HTTP 201 Created (POST " + srv.URL + "/items?x=1", "content-type: application/json", "x-request-id: abc", `{"ok":true,"name":"ñandú"}`} {
		if !strings.Contains(out.Text, want) {
			t.Fatalf("output lacks %q:\n%s", want, out.Text)
		}
	}
}

func TestPrepareRefuses(t *testing.T) {
	c := New(Config{})
	bad := []Args{
		{Method: "TRACE", URL: "http://example.com"},
		{Method: "GET", URL: "ftp://example.com/x"},
		{Method: "GET", URL: "file:///etc/passwd"},
		{Method: "GET", URL: "example.com"},
		{Method: "GET", URL: "http://user:pass@example.com/"},
		{Method: "GET", URL: "http://example.com", Body: str("x")},
		{Method: "GET", URL: "http://example.com", TimeoutSeconds: 500},
		{Method: "GET", URL: "http://example.com", Headers: map[string]string{"Bad Name": "x"}},
		{Method: "GET", URL: "http://example.com", Headers: map[string]string{"X-A": "a\r\nInjected: 1"}},
		{Method: "GET", URL: "http://example.com", Headers: map[string]string{"Host": "other"}},
		{Method: "POST", URL: "http://example.com", Body: str(strings.Repeat("x", MaxRequestBody+1))},
	}
	for _, a := range bad {
		if p, err := c.Prepare(ctx, a); err == nil {
			t.Errorf("accepted %+v: %+v", a, p)
		}
	}
}

// Las redirecciones al mismo sitio se siguen; a otro sitio, no.
func TestRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("followed a redirect to another site")
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			http.Redirect(w, r, "/new", http.StatusFound)
		case "/new":
			io.WriteString(w, "landed")
		case "/away":
			http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
		}
	}))
	defer srv.Close()
	c := New(Config{})
	out, err := c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: srv.URL + "/old"}))
	if err != nil || !strings.Contains(out.Text, "HTTP 200 OK (GET "+srv.URL+"/new") || !strings.Contains(out.Text, "redirected from") || !strings.Contains(out.Text, "landed") {
		t.Fatalf("same site: %v\n%s", err, out.Text)
	}
	out, err = c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: srv.URL + "/away"}))
	if err != nil || !strings.Contains(out.Text, "HTTP 302 Found") || !strings.Contains(out.Text, "location: "+other.URL+"/steal") || !strings.Contains(out.Text, "not followed") {
		t.Fatalf("other site: %v\n%s", err, out.Text)
	}
}

func TestBodies(t *testing.T) {
	big := strings.Repeat("línea de texto\n", 20000) // ~300 KB
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/big":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			io.WriteString(w, big)
		case "/png":
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG\r\n\x1a\n\x00\x00binary"))
		case "/untyped":
			w.Header()["Content-Type"] = nil
			w.Write([]byte("plain words"))
		case "/empty":
			w.WriteHeader(204)
		}
	}))
	defer srv.Close()
	c := New(Config{})
	get := func(path string) tools.Output {
		t.Helper()
		out, err := c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: srv.URL + path}))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := get("/big")
	if !out.Truncated || len(out.Text) > MaxShownBody+4096 || !strings.Contains(out.Text, "[body truncated") || !strings.Contains(out.Text, "of "+itoa(len(big))+" bytes") {
		t.Fatalf("big body: truncated=%v len=%d tail=%q", out.Truncated, len(out.Text), out.Text[len(out.Text)-300:])
	}
	if !utf8.ValidString(out.Text) || strings.ContainsRune(out.Text, '\uFFFD') {
		t.Fatal("cut a character in half")
	}
	if out := get("/png"); !strings.Contains(out.Text, "[binary body: 16 bytes, image/png; not shown") {
		t.Fatalf("binary: %s", out.Text)
	}
	if out := get("/untyped"); !strings.Contains(out.Text, "plain words") {
		t.Fatalf("untyped: %s", out.Text)
	}
	if out := get("/empty"); !strings.Contains(out.Text, "HTTP 204") || !strings.Contains(out.Text, "[empty body]") {
		t.Fatalf("empty: %s", out.Text)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestErrorsAndTimeout(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)
	c := New(Config{})
	_, err := c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: srv.URL, TimeoutSeconds: 1}))
	if err == nil || !strings.Contains(err.Error(), "timed out after 1 seconds") {
		t.Fatalf("timeout: %v", err)
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()
	if _, err := c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: url})); err == nil || !strings.Contains(err.Error(), "could not connect") {
		t.Fatalf("closed port: %v", err)
	}
}

// Tras un corte, GET se puede repetir; POST queda para el usuario.
func TestStatusAfterCrash(t *testing.T) {
	c := New(Config{})
	for method, want := range map[string]tools.EffectState{"GET": tools.EffectNotApplied, "HEAD": tools.EffectNotApplied,
		"POST": tools.EffectUnknown, "DELETE": tools.EffectUnknown, "PUT": tools.EffectUnknown} {
		if st, _ := c.Status(ctx, &Plan{Method: method}); st != want {
			t.Errorf("%s: %s, want %s", method, st, want)
		}
	}
}

// Registrada: clase red, con propuesta, y sin correr por el registro.
func TestRegistered(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	reg := tools.NewRegistry()
	c := New(Config{})
	if err := c.Register(reg); err != nil {
		t.Fatal(err)
	}
	def, _ := reg.Get(Tool)
	if def.Effect == nil || def.PermissionClass() != tools.ClassNetwork {
		t.Fatalf("definition %+v", def)
	}
	if _, err := reg.Execute(ctx, Tool, json.RawMessage(`{"method":"GET","url":"`+srv.URL+`"}`)); err != tools.ErrNeedsApproval {
		t.Fatalf("ran without approval: %v", err)
	}
	if err := reg.ValidateArgs(Tool, json.RawMessage(`{"method":"GET","url":"http://x","headers":{"A":1}}`)); err == nil {
		t.Fatal("accepted a non-string header")
	}
	if err := reg.ValidateArgs(Tool, json.RawMessage(`{"method":"GET","url":"http://x","headers":{"Accept":"text/plain"}}`)); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 0 {
		t.Fatal("the server was called")
	}
	// El modelo ve el mapa de cabeceras como tal.
	b, _ := json.Marshal(def.Params)
	if !strings.Contains(string(b), `"headers":{"type":"object","description":"Request headers, name to value. Optional.","maxProperties":30,"additionalProperties":{"type":"string","maxLength":8192}}`) {
		t.Fatalf("schema: %s", b)
	}
}

// Un cuerpo binario se guarda entero como archivo de la tarea (TASK-056).
func TestBinaryBodySaved(t *testing.T) {
	blob := bytes.Repeat([]byte{0, 1, 2, 0xff, 'x'}, 60_000) // 300 KB, más que lo que se muestra
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/download":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="report final.pdf"`)
			w.Write(blob)
		case "/img/logo.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG\r\n\x1a\n\x00\x00binary"))
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	c := New(Config{Files: files.New(dir)})
	actx := tools.WithAction(ctx, tools.ActionRef{RunID: "run_9", ActionID: "act_3"})
	saved := regexp.MustCompile(`saved as file: (\S+?)\. Use it`)
	for _, tc := range []struct {
		path, ext string
		body      []byte
	}{{"/download", ".pdf", blob}, {"/img/logo.png", ".png", []byte("\x89PNG\r\n\x1a\n\x00\x00binary")}} {
		out, err := c.Do(actx, prepare(t, c, Args{Method: "GET", URL: srv.URL + tc.path}))
		m := saved.FindStringSubmatch(out.Text)
		if err != nil || m == nil || out.Truncated || out.External == "" {
			t.Fatalf("%s: %+v, %v", tc.path, out, err)
		}
		if filepath.Dir(m[1]) != filepath.Join(dir, "run_9") || filepath.Ext(m[1]) != tc.ext {
			t.Fatalf("%s: path %s", tc.path, m[1])
		}
		if b, err := os.ReadFile(m[1]); err != nil || !bytes.Equal(b, tc.body) {
			t.Fatalf("%s: saved %d bytes, %v", tc.path, len(b), err)
		}
	}
	// Sin acción en el contexto (CLI): se describe sin guardar.
	out, err := c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: srv.URL + "/img/logo.png"}))
	if err != nil || !strings.Contains(out.Text, "[binary body: 16 bytes, image/png; not shown") {
		t.Fatalf("no action: %s, %v", out.Text, err)
	}
}
