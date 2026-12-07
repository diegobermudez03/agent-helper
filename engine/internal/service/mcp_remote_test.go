package service

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp/mcptest"
)

func (h *harness) mcpServer(id string) api.MCPServer {
	h.t.Helper()
	var list api.MCPServersResult
	h.must(api.MethodMCPList, struct{}{}, &list)
	for _, s := range list.Servers {
		if s.ID == id {
			return s
		}
	}
	h.t.Fatalf("server %s not listed", id)
	return api.MCPServer{}
}

// signIn abre la página de inicio de sesión como lo haría la pestaña del
// navegador (con aprobación automática) y devuelve la página final.
func signIn(t *testing.T, authURL string) string {
	t.Helper()
	resp, err := http.Get(authURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

// TASK-035: un conector remoto con inicio de sesión. La prueba pide iniciar
// sesión; mcp.connect da la página; tras la redirección los tokens quedan en
// el llavero (no en la base ni en el panel) y la IA usa el conector con
// aprobación. Un token vencido se refresca solo; uno revocado pide volver a
// iniciar sesión; desconectar borra los tokens; cambiar la URL o quitar el
// conector borra la sesión.
func TestRemoteMCPSignIn(t *testing.T) {
	h := newHarness(t, 0)
	auth := &mcptest.AuthServer{AutoApprove: true}
	srv := &mcptest.Server{Tools: &mcptest.Tools{Name: "remote-notes"}, Auth: auth, SSE: true}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	var s api.MCPServer
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: "notas", Transport: "http", URL: ts.URL + "/mcp"}, &s)
	if s.Transport != "http" || s.URL != ts.URL+"/mcp" || s.Command != "" || s.Auth != "" {
		t.Fatalf("saved %+v", s)
	}
	var test api.MCPTestResult
	h.must(api.MethodMCPTest, api.MCPServerParams{ID: s.ID}, &test)
	if test.OK || !test.AuthRequired || !strings.Contains(test.Error, "sign in") {
		t.Fatalf("test before sign-in %+v", test)
	}
	if got := h.mcpServer(s.ID); got.Auth != "required" {
		t.Fatalf("auth before sign-in %+v", got)
	}
	// La IA, sin sesión: un error que dice qué hacer.
	writeFile(t, filepath.Join(h.base, "scripts", "r0.json"), `[
		{"type":"tool_calls","calls":[{"tool":"mcp_list","args":{"server":"notas"}}]},
		{"type":"final","text":"No pude."}]`)
	_, c0 := h.chat("script:r0")
	d := h.waitState(h.startRun(c0.ID, "lista").ID, api.RunCompleted)
	if !strings.Contains(d.Actions[0].Error, `needs the user to sign in`) || !strings.Contains(d.Actions[0].Error, "Connectors") {
		t.Fatalf("list without sign-in %+v", d.Actions[0])
	}

	var conn api.MCPConnectResult
	h.must(api.MethodMCPConnect, api.MCPServerParams{ID: s.ID}, &conn)
	if !strings.HasPrefix(conn.AuthURL, ts.URL+"/auth/authorize?") || conn.AuthServer != strings.TrimPrefix(ts.URL, "http://") {
		t.Fatalf("connect %+v", conn)
	}
	if got := h.mcpServer(s.ID); !got.AuthPending {
		t.Fatalf("not pending %+v", got)
	}
	// Sin idioma comunicado por el panel, la página va en inglés (ADR-0048).
	if page := signIn(t, conn.AuthURL); !strings.Contains(page, `data-ok="true"`) || !strings.Contains(page, "Done: notas is connected") || !strings.Contains(page, `lang="en"`) {
		t.Fatalf("callback page %s", page)
	}
	got := h.mcpServer(s.ID)
	if got.Auth != "connected" || got.AuthPending || got.AuthError != "" || got.AuthServer == "" {
		t.Fatalf("after sign-in %+v", got)
	}
	// Los tokens, solo en el llavero.
	v, err := h.keys.Get("mcp-oauth/" + s.ID)
	if err != nil || !strings.Contains(v, `"access":"at-`) {
		t.Fatalf("keyring %q %v", v, err)
	}
	var rec oauthRecord
	json.Unmarshal([]byte(v), &rec)
	var raw json.RawMessage
	h.must(api.MethodMCPList, struct{}{}, &raw)
	if strings.Contains(string(raw), rec.Token.Access) || strings.Contains(string(raw), rec.Token.Refresh) {
		t.Fatalf("mcp.list leaks a token: %s", raw)
	}
	h.must(api.MethodMCPTest, api.MCPServerParams{ID: s.ID}, &test)
	if !test.OK || test.ServerName != "remote-notes" || len(test.Tools) != 8 {
		t.Fatalf("test after sign-in %+v", test)
	}

	// La IA lo descubre y una llamada se aprueba.
	writeFile(t, filepath.Join(h.base, "scripts", "r1.json"), `[
		{"type":"tool_calls","calls":[{"tool":"mcp_list","args":{}}]},
		{"type":"tool_calls","calls":[{"tool":"mcp_call","args":{"server":"notas","tool":"echo","arguments":{"text":"hola"}}}]},
		{"type":"final","text":"Listo."}]`)
	_, c1 := h.chat("script:r1")
	r1 := h.startRun(c1.ID, "usa el conector")
	d = h.waitState(r1.ID, api.RunAwaitingApproval)
	if !strings.Contains(d.Actions[0].Output, "- notas (remote-notes): 8 tools: echo") {
		t.Fatalf("mcp_list %+v", d.Actions[0])
	}
	if e := d.Actions[1].Effect; e == nil || e.Kind != "mcp" || e.Server != "notas" || e.Tool != "echo" {
		t.Fatalf("effect %+v", d.Actions[1])
	}
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r1.ID, ActionID: d.Actions[1].ID, Approve: true}, nil)
	d = h.waitState(r1.ID, api.RunCompleted)
	if d.Actions[1].Status != "ok" || d.Actions[1].Output != "hola (as tester)" {
		t.Fatalf("echo %+v", d.Actions[1])
	}

	// El token de acceso vence: se refresca solo.
	auth.ExpireAccess()
	h.must(api.MethodSettingsUpdate, api.UpdateSettingsParams{PermissionMode: ptr(api.PermissionNoAsk)}, nil)
	writeFile(t, filepath.Join(h.base, "scripts", "r2.json"), `[
		{"type":"tool_calls","calls":[{"tool":"mcp_call","args":{"server":"notas","tool":"echo","arguments":{"text":"otra"}}}]},
		{"type":"final","text":"Hecho."}]`)
	_, c2 := h.chat("script:r2")
	d = h.waitState(h.startRun(c2.ID, "otra vez").ID, api.RunCompleted)
	if d.Actions[0].Status != "ok" || d.Actions[0].Output != "otra (as tester)" || auth.Stats().Refreshes != 1 {
		t.Fatalf("after expiry %+v, stats %+v", d.Actions[0], auth.Stats())
	}

	// Revocado en el servicio: hay que volver a iniciar sesión.
	auth.Revoke()
	_, c3 := h.chat("script:r2")
	d = h.waitState(h.startRun(c3.ID, "tras revocar").ID, api.RunCompleted)
	if d.Actions[0].Status == "ok" || !strings.Contains(d.Actions[0].Error, "needs the user to sign in") {
		t.Fatalf("after revoke %+v", d.Actions[0])
	}
	if got := h.mcpServer(s.ID); got.Auth != "expired" {
		t.Fatalf("auth after revoke %+v", got)
	}

	// Otra vez conectado (reutiliza el cliente registrado) y luego
	// desconectado: los tokens salen del llavero.
	h.must(api.MethodMCPConnect, api.MCPServerParams{ID: s.ID}, &conn)
	signIn(t, conn.AuthURL)
	if got := h.mcpServer(s.ID); got.Auth != "connected" || auth.Stats().Registrations != 1 {
		t.Fatalf("second sign-in %+v %+v", got, auth.Stats())
	}
	h.must(api.MethodMCPDisconnect, api.MCPServerParams{ID: s.ID}, nil)
	v, _ = h.keys.Get("mcp-oauth/" + s.ID)
	if strings.Contains(v, `"access":"at-`) || strings.Contains(v, `"refresh":"rt-`) || auth.Stats().Revocations != 1 {
		t.Fatalf("after disconnect %q %+v", v, auth.Stats())
	}
	if got := h.mcpServer(s.ID); got.Auth != "required" {
		t.Fatalf("auth after disconnect %+v", got)
	}

	// Cambiar la URL borra la sesión; quitar el conector también.
	h.must(api.MethodMCPConnect, api.MCPServerParams{ID: s.ID}, &conn)
	signIn(t, conn.AuthURL)
	h.must(api.MethodMCPSave, api.SaveMCPParams{ID: s.ID, Name: "notas", Transport: "http", URL: ts.URL + "/otro"}, &s)
	if _, err := h.keys.Get("mcp-oauth/" + s.ID); err == nil || s.Auth == "connected" {
		t.Fatalf("session kept after the URL changed: %+v", s)
	}
	h.must(api.MethodMCPRemove, api.MCPServerParams{ID: s.ID}, nil)
	if keys := h.keys.Keys(); len(keys) != 0 {
		t.Fatalf("keyring after remove: %v", keys)
	}
}

// Un inicio de sesión que el usuario rechaza, o que vuelve con otro
// conector, no deja sesión y lo explica.
func TestRemoteMCPSignInDenied(t *testing.T) {
	h := newHarness(t, 0)
	auth := &mcptest.AuthServer{} // con página: la prueba elige Denegar
	srv := &mcptest.Server{Tools: &mcptest.Tools{Name: "r"}, Auth: auth}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	lang := "es"
	var set api.Settings
	h.must(api.MethodSettingsUpdate, api.UpdateSettingsParams{UILanguage: &lang}, &set)
	if set.UILanguage != "es" {
		t.Fatalf("settings %+v", set)
	}
	bad := "de"
	if err := h.call(api.MethodSettingsUpdate, api.UpdateSettingsParams{UILanguage: &bad}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("unknown language: %v", err)
	}
	var s api.MCPServer
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: "r", Transport: "http", URL: ts.URL + "/mcp"}, &s)
	var conn api.MCPConnectResult
	h.must(api.MethodMCPConnect, api.MCPServerParams{ID: s.ID}, &conn)
	u := strings.Replace(conn.AuthURL, "?", "?deny=1&", 1)
	resp, err := http.Post(u, "application/x-www-form-urlencoded", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	// En el idioma que comunicó el panel antes de conectar.
	if !strings.Contains(string(b), `data-ok="false"`) || !strings.Contains(string(b), "access_denied") ||
		!strings.Contains(string(b), "No se pudo conectar r") || !strings.Contains(string(b), `lang="es"`) {
		t.Fatalf("denied page %s", b)
	}
	got := h.mcpServer(s.ID)
	if got.Auth == "connected" || got.AuthPending || !strings.Contains(got.AuthError, "access_denied") {
		t.Fatalf("after deny %+v", got)
	}
	// Un conector sin inicio de sesión no lo ofrece.
	plain := httptest.NewServer((&mcptest.Server{Tools: &mcptest.Tools{Name: "p"}}).Handler())
	defer plain.Close()
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: "p", Transport: "http", URL: plain.URL + "/mcp"}, &s)
	if err := h.call(api.MethodMCPConnect, api.MCPServerParams{ID: s.ID}, nil); code(err) != api.CodeInvalid || !strings.Contains(err.Error(), "does not ask to sign in") {
		t.Fatalf("connect without auth: %v", err)
	}
	// Uno local tampoco.
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: "local", Command: testServer(t)}, &s)
	if err := h.call(api.MethodMCPConnect, api.MCPServerParams{ID: s.ID}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("connect local: %v", err)
	}
}

// Validación de los remotos y sus cabeceras secretas.
func TestRemoteMCPValidationAndHeaders(t *testing.T) {
	h := newHarness(t, 0)
	srv := &mcptest.Server{Tools: &mcptest.Tools{Name: "k"}}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	for _, p := range []api.SaveMCPParams{
		{Name: "a", Transport: "http", URL: "http://example.com/mcp"}, // http fuera de esta máquina
		{Name: "a", Transport: "http", URL: "notaurl"},
		{Name: "a", Transport: "http", URL: ts.URL, Command: "npx"},
		{Name: "a", Transport: "http", URL: ts.URL, Headers: map[string]string{"Bad Header": "x"}},
		{Name: "a", Transport: "http", URL: ts.URL, Headers: map[string]string{"Mcp-Session-Id": "x"}},
		{Name: "a", Transport: "http", URL: ts.URL, Headers: map[string]string{"X": "a\nb"}},
		{Name: "a", Transport: "ws", URL: ts.URL},
		{Name: "a", Command: "npx", URL: ts.URL},
	} {
		if err := h.call(api.MethodMCPSave, p, nil); code(err) != api.CodeInvalid {
			t.Errorf("%+v: %v", p, err)
		}
	}
	var s api.MCPServer
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: "k", Transport: "http", URL: ts.URL + "/mcp", Headers: map[string]string{"X-Team": "a"},
		Secrets: map[string]*string{"Authorization": ptr("Bearer my-key")}}, &s)
	if s.Headers["X-Team"] != "a" || s.SecretNames[0] != "Authorization" {
		t.Fatalf("%+v", s)
	}
	var raw json.RawMessage
	h.must(api.MethodMCPList, struct{}{}, &raw)
	if strings.Contains(string(raw), "my-key") {
		t.Fatalf("leak: %s", raw)
	}
	var test api.MCPTestResult
	h.must(api.MethodMCPTest, api.MCPServerParams{ID: s.ID}, &test)
	if !test.OK {
		t.Fatalf("%+v", test)
	}
	for _, a := range srv.Authorizations() {
		if a != "Bearer my-key" {
			t.Fatalf("authorization %q", a)
		}
	}
	// Pasar a local borra las cabeceras secretas.
	h.must(api.MethodMCPSave, api.SaveMCPParams{ID: s.ID, Name: "k", Command: testServer(t)}, &s)
	if s.Transport != "stdio" || len(s.SecretNames) != 0 || len(h.keys.Keys()) != 0 {
		t.Fatalf("to local %+v %v", s, h.keys.Keys())
	}
}
