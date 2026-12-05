package oauth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp/mcptest"
)

func testServer(t *testing.T, auth *mcptest.AuthServer) (*httptest.Server, *url.URL) {
	t.Helper()
	srv := &mcptest.Server{Tools: &mcptest.Tools{Name: "t"}, Auth: auth}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	u, _ := url.Parse(ts.URL + "/mcp")
	return ts, u
}

// login hace el flujo completo con aprobación automática y devuelve el token.
func login(t *testing.T, d *Discovery, c Client, cb *Callback) Token {
	t.Helper()
	state, verifier := Random(), Random()
	got := make(chan Result, 1)
	cb.Serve(state, func(r Result) Page { got <- r; return Page{OK: true, Title: "ok"} })
	resp, err := http.Get(AuthURL(d, c, state, verifier))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `data-ok="true"`) {
		t.Fatalf("callback page %d: %s", resp.StatusCode, body)
	}
	r := <-got
	if r.Code == "" || r.Error != "" {
		t.Fatalf("result %+v", r)
	}
	tok, err := Exchange(context.Background(), mcp.HTTPClient, d, c, r.Code, verifier)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// TASK-035: descubrimiento, registro dinámico, inicio de sesión con PKCE y
// resource, refresco que rota, y revocación.
func TestFullFlow(t *testing.T) {
	auth := &mcptest.AuthServer{AutoApprove: true, AccessTTL: 30 * time.Second}
	ts, u := testServer(t, auth)
	ctx := context.Background()
	// Con la pista del 401 y sin ella (rutas well-known con la ruta del
	// recurso).
	for _, hint := range []string{ts.URL + "/.well-known/oauth-protected-resource/mcp", ""} {
		d, err := Discover(ctx, mcp.HTTPClient, u, hint, "")
		if err != nil {
			t.Fatalf("discover(%q): %v", hint, err)
		}
		if d.Resource != ts.URL+"/mcp" || d.Scope != "mcp" || d.Server.Issuer != ts.URL+"/auth" || d.Server.TokenEndpoint != ts.URL+"/auth/token" || d.Server.RevocationEndpoint == "" {
			t.Fatalf("discovery %+v", d)
		}
	}
	d, _ := Discover(ctx, mcp.HTTPClient, u, "", "custom:scope")
	if d.Scope != "custom:scope" {
		t.Fatalf("scope hint ignored: %q", d.Scope)
	}
	d, _ = Discover(ctx, mcp.HTTPClient, u, "", "")
	cb, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer cb.Close()
	if Port(cb.RedirectURI) == 0 || !strings.HasPrefix(cb.RedirectURI, "http://127.0.0.1:") {
		t.Fatalf("redirect %q", cb.RedirectURI)
	}
	c, err := Register(ctx, mcp.HTTPClient, d.Server, cb.RedirectURI)
	if err != nil || c.ID == "" || c.RedirectURI != cb.RedirectURI {
		t.Fatalf("register %+v %v", c, err)
	}
	tok := login(t, d, c, cb)
	if tok.Access == "" || tok.Refresh == "" || time.Until(tok.Expiry) < 20*time.Second || time.Until(tok.Expiry) > 31*time.Second {
		t.Fatalf("token %+v", tok)
	}
	if _, ok := auth.Valid(tok.Access, d.Resource); !ok {
		t.Fatal("the server does not accept the token")
	}
	// Refresco: rota el de refresco; el viejo ya no vale.
	tok2, err := Refresh(ctx, mcp.HTTPClient, d.Server.TokenEndpoint, c, tok.Refresh, d.Resource, "")
	if err != nil || tok2.Access == tok.Access || tok2.Refresh == tok.Refresh {
		t.Fatalf("refresh %+v %v", tok2, err)
	}
	_, err = Refresh(ctx, mcp.HTTPClient, d.Server.TokenEndpoint, c, tok.Refresh, d.Resource, "")
	var te *TokenError
	if !errors.As(err, &te) || !te.NeedsLogin() || te.Code != "invalid_grant" {
		t.Fatalf("old refresh: %v", err)
	}
	// Revocar el de refresco.
	if err := Revoke(ctx, mcp.HTTPClient, d.Server.RevocationEndpoint, c, tok2.Refresh, "refresh_token"); err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(ctx, mcp.HTTPClient, d.Server.TokenEndpoint, c, tok2.Refresh, d.Resource, ""); !errors.As(err, &te) || !te.NeedsLogin() {
		t.Fatalf("revoked refresh: %v", err)
	}
	if st := auth.Stats(); st.Registrations != 1 || st.Logins != 1 || st.Refreshes != 1 || st.Revocations != 1 {
		t.Fatalf("stats %+v", st)
	}
}

// Un código no se puede cambiar con otro verificador ni dos veces.
func TestExchangeNeedsVerifier(t *testing.T) {
	auth := &mcptest.AuthServer{AutoApprove: true}
	_, u := testServer(t, auth)
	ctx := context.Background()
	d, _ := Discover(ctx, mcp.HTTPClient, u, "", "")
	cb, _ := Listen(0)
	defer cb.Close()
	c, _ := Register(ctx, mcp.HTTPClient, d.Server, cb.RedirectURI)
	state := Random()
	got := make(chan Result, 1)
	cb.Serve(state, func(r Result) Page { got <- r; return Page{OK: true} })
	resp, err := http.Get(AuthURL(d, c, state, Random()))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	r := <-got
	if _, err := Exchange(ctx, mcp.HTTPClient, d, c, r.Code, Random()); err == nil {
		t.Fatal("exchange with the wrong verifier")
	}
}

// La redirección con otro state se rechaza y se sigue esperando la buena;
// una que trae un error lo entrega.
func TestCallbackState(t *testing.T) {
	cb, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer cb.Close()
	got := make(chan Result, 1)
	cb.Serve("good", func(r Result) Page { got <- r; return Page{Title: "no"} })
	resp, err := http.Get(cb.RedirectURI + "?state=evil&code=x")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 || len(got) != 0 {
		t.Fatalf("wrong state: %d", resp.StatusCode)
	}
	resp, err = http.Get(cb.RedirectURI + "?state=good&error=access_denied&error_description=No+thanks")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if r := <-got; r.Code != "" || r.Error != "access_denied: No thanks" {
		t.Fatalf("denied: %+v", r)
	}
	// Ya no escucha.
	time.Sleep(100 * time.Millisecond)
	if resp, err := http.Get(cb.RedirectURI + "?state=good&code=x"); err == nil {
		resp.Body.Close()
		t.Fatal("still listening after the redirect")
	}
}

func TestNoRegistration(t *testing.T) {
	_, u := testServer(t, &mcptest.AuthServer{NoRegistration: true})
	d, err := Discover(context.Background(), mcp.HTTPClient, u, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Register(context.Background(), mcp.HTTPClient, d.Server, "http://127.0.0.1:1/callback"); !errors.Is(err, ErrNoRegistration) {
		t.Fatalf("register: %v", err)
	}
}

// Metadatos peligrosos o incompletos se rechazan.
func TestDiscoveryChecks(t *testing.T) {
	var prm, md string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		switch {
		case strings.HasPrefix(r.URL.Path, "/.well-known/oauth-protected-resource"):
			if prm == "" {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(strings.ReplaceAll(prm, "BASE", base)))
		case strings.HasPrefix(r.URL.Path, "/.well-known/oauth-authorization-server"):
			if md == "" {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(strings.ReplaceAll(md, "BASE", base)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL + "/mcp")
	ctx := context.Background()
	good := `{"issuer":"BASE","authorization_endpoint":"BASE/authorize","token_endpoint":"BASE/token","code_challenge_methods_supported":["S256"]}`
	for _, c := range []struct{ prm, md, want string }{
		{`{"resource":"https://evil.example/mcp","authorization_servers":["BASE"]}`, good, "another site"},
		{`{"resource":"BASE/mcp","authorization_servers":[]}`, good, "no sign-in server"},
		{`{"resource":"BASE/mcp","authorization_servers":["http://evil.example"]}`, good, "https"},
		{`{"resource":"BASE/mcp","authorization_servers":["BASE"]}`, `{"issuer":"BASE","authorization_endpoint":"BASE/authorize","token_endpoint":"BASE/token","code_challenge_methods_supported":["plain"]}`, "PKCE"},
		{`{"resource":"BASE/mcp","authorization_servers":["BASE"]}`, `{"issuer":"https://other.example","authorization_endpoint":"BASE/authorize","token_endpoint":"BASE/token"}`, "another issuer"},
		{`{"resource":"BASE/mcp","authorization_servers":["BASE"]}`, `{"issuer":"BASE","authorization_endpoint":"javascript:alert(1)","token_endpoint":"BASE/token"}`, "endpoint"},
		{`{"resource":"BASE/mcp","authorization_servers":["BASE"]}`, "", "no OAuth metadata"},
	} {
		prm, md = c.prm, c.md
		if _, err := Discover(ctx, mcp.HTTPClient, u, "", ""); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("prm %s md %s: %v (want %q)", c.prm, c.md, err, c.want)
		}
	}
	// Sin metadatos del recurso: el origen hace de servidor de autorización
	// (MCP 2025-03-26), con sus metadatos o las rutas por defecto.
	prm, md = "", good
	d, err := Discover(ctx, mcp.HTTPClient, u, "", "")
	if err != nil || d.Server.TokenEndpoint != ts.URL+"/token" || d.Resource != ts.URL+"/mcp" {
		t.Fatalf("2025-03-26 with metadata: %+v %v", d, err)
	}
	prm, md = "", ""
	d, err = Discover(ctx, mcp.HTTPClient, u, "", "")
	if err != nil || d.Server.AuthorizationEndpoint != ts.URL+"/authorize" || d.Server.RegistrationEndpoint != ts.URL+"/register" {
		t.Fatalf("2025-03-26 defaults: %+v %v", d, err)
	}
}

// Un servidor remoto no puede mandar el inicio de sesión a esta máquina.
func TestLoopbackOnlyForLocalServers(t *testing.T) {
	remote, _ := url.Parse("https://mcp.example.com/mcp")
	local, _ := url.Parse("http://127.0.0.1:9/mcp")
	if _, err := checkEndpoint("http://127.0.0.1:8/token", remote); err == nil {
		t.Fatal("remote server sent the sign-in to this computer")
	}
	if _, err := checkEndpoint("https://localhost/token", remote); err == nil {
		t.Fatal("remote server sent the sign-in to localhost")
	}
	if _, err := checkEndpoint("http://127.0.0.1:8/token", local); err != nil {
		t.Fatal(err)
	}
	if _, err := checkEndpoint("https://auth.example.com/token", remote); err != nil {
		t.Fatal(err)
	}
}

func TestTokenErrorText(t *testing.T) {
	e := tokenError(400, []byte(`{"error":"invalid_grant","error_description":"Token\nrevoked"}`))
	if e.Error() != `the sign-in server answered invalid_grant ("Token revoked")` || !e.NeedsLogin() {
		t.Fatalf("%q", e.Error())
	}
	if e := tokenError(500, []byte("<html>")); e.NeedsLogin() || e.Error() != "the sign-in server answered HTTP 500" {
		t.Fatalf("%q", e.Error())
	}
}
