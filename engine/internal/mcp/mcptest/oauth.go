package mcptest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
)

// authPrefix es la ruta del servidor de autorización (su issuer es
// <origen>/auth, para probar el descubrimiento con ruta de RFC 8414).
const authPrefix = "/auth"

// AuthServer es un servidor de autorización OAuth 2.1 mínimo: metadatos
// (RFC 8414), registro dinámico (RFC 7591), autorización con PKCE S256 y
// resource (RFC 8707), tokens con refresco que rota y revocación (RFC 7009).
type AuthServer struct {
	// AutoApprove: la autorización redirige enseguida (pruebas de Go). Si
	// no, muestra una página con los botones Autorizar y Denegar.
	AutoApprove bool
	// AccessTTL es la vida del token de acceso; por defecto 1 h.
	AccessTTL time.Duration
	// NoRegistration: sin registro dinámico.
	NoRegistration bool
	// User es el nombre que el servidor MCP pone en echo; por defecto
	// "tester".
	User string

	mu      sync.Mutex
	clients map[string][]string // client_id → redirect_uris
	codes   map[string]grant
	access  map[string]token
	refresh map[string]token
	stats   Stats
}

// Stats cuenta lo que pasó en el servidor de autorización.
type Stats struct {
	Registrations, Logins, Refreshes, Revocations int
}

type grant struct {
	client, redirect, challenge, resource string
	exp                                   time.Time
}

type token struct {
	client, resource string
	exp              time.Time
}

// Stats devuelve los contadores.
func (a *AuthServer) Stats() Stats {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stats
}

// Revoke invalida todos los tokens de acceso y de refresco (como si el
// usuario quitara el acceso en el servicio).
func (a *AuthServer) Revoke() {
	a.mu.Lock()
	a.access, a.refresh = map[string]token{}, map[string]token{}
	a.mu.Unlock()
}

// ExpireAccess hace vencer los tokens de acceso (los de refresco siguen).
func (a *AuthServer) ExpireAccess() {
	a.mu.Lock()
	a.access = map[string]token{}
	a.mu.Unlock()
}

func (a *AuthServer) user() string {
	if a.User == "" {
		return "tester"
	}
	return a.User
}

// IssueToken da un token de acceso para resource sin pasar por el inicio de
// sesión (pruebas del transporte).
func (a *AuthServer) IssueToken(resource string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.access == nil {
		a.clients, a.codes, a.access, a.refresh = map[string][]string{}, map[string]grant{}, map[string]token{}, map[string]token{}
	}
	tok := "at-" + newID()
	a.access[tok] = token{client: "test", resource: resource, exp: time.Now().Add(time.Hour)}
	return tok
}

// Valid dice si el token vale para resource y devuelve el usuario.
func (a *AuthServer) Valid(tok, resource string) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.access[tok]
	if !ok || time.Now().After(t.exp) || t.resource != resource {
		return "", false
	}
	return a.user(), true
}

func (a *AuthServer) register(mux *http.ServeMux) {
	a.mu.Lock()
	if a.clients == nil {
		a.clients, a.codes, a.access, a.refresh = map[string][]string{}, map[string]grant{}, map[string]token{}, map[string]token{}
	}
	a.mu.Unlock()
	mux.HandleFunc("GET /.well-known/oauth-authorization-server"+authPrefix, func(w http.ResponseWriter, r *http.Request) {
		b := Base(r) + authPrefix
		md := map[string]any{
			"issuer":                                b,
			"authorization_endpoint":                b + "/authorize",
			"token_endpoint":                        b + "/token",
			"revocation_endpoint":                   b + "/revoke",
			"response_types_supported":              []string{"code"},
			"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported":      []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"},
			"scopes_supported":                      []string{"mcp"},
		}
		if !a.NoRegistration {
			md["registration_endpoint"] = b + "/register"
		}
		writeJSON(w, 200, md)
	})
	mux.HandleFunc("POST "+authPrefix+"/register", func(w http.ResponseWriter, r *http.Request) {
		if a.NoRegistration {
			http.NotFound(w, r)
			return
		}
		var req struct {
			RedirectURIs []string `json:"redirect_uris"`
			AuthMethod   string   `json:"token_endpoint_auth_method"`
		}
		if err := jsonBody(r, &req); err != nil || len(req.RedirectURIs) == 0 {
			writeJSON(w, 400, map[string]any{"error": "invalid_client_metadata"})
			return
		}
		id := "client-" + newID()[:12]
		a.mu.Lock()
		a.clients[id] = req.RedirectURIs
		a.stats.Registrations++
		a.mu.Unlock()
		writeJSON(w, 201, map[string]any{"client_id": id, "redirect_uris": req.RedirectURIs, "token_endpoint_auth_method": "none",
			"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}})
	})
	mux.HandleFunc(authPrefix+"/authorize", a.authorize)
	mux.HandleFunc("POST "+authPrefix+"/token", a.token)
	mux.HandleFunc("POST "+authPrefix+"/revoke", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		a.mu.Lock()
		tok := r.PostForm.Get("token")
		if _, ok := a.refresh[tok]; ok {
			delete(a.refresh, tok)
			a.stats.Revocations++
		}
		if _, ok := a.access[tok]; ok {
			delete(a.access, tok)
			a.stats.Revocations++
		}
		a.mu.Unlock()
		w.WriteHeader(200)
	})
}

func (a *AuthServer) authorize(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	q := r.Form
	a.mu.Lock()
	redirects, known := a.clients[q.Get("client_id")]
	a.mu.Unlock()
	redirect := q.Get("redirect_uri")
	switch {
	case !known:
		http.Error(w, "unknown client", 400)
		return
	case !slices.Contains(redirects, redirect):
		http.Error(w, "redirect_uri not registered", 400)
		return
	case q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "":
		http.Error(w, "PKCE S256 and response_type=code are required", 400)
		return
	case q.Get("resource") == "":
		http.Error(w, "resource is required", 400)
		return
	}
	back, _ := url.Parse(redirect)
	bq := back.Query()
	bq.Set("state", q.Get("state"))
	if r.Method == http.MethodGet && !a.AutoApprove {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var hidden string
		for _, k := range []string{"response_type", "client_id", "redirect_uri", "code_challenge", "code_challenge_method", "state", "resource", "scope"} {
			hidden += `<input type="hidden" name="` + k + `" value="` + html.EscapeString(q.Get(k)) + `">`
		}
		w.Write([]byte(`<!doctype html><meta charset="utf-8"><title>Test sign-in</title>
<h1>Servidor de prueba</h1><p>Agent Helper quiere acceder a tu cuenta de prueba.</p>
<form method="post">` + hidden + `<button id="approve" type="submit">Autorizar</button>
<button id="deny" type="submit" name="deny" value="1">Denegar</button></form>`))
		return
	}
	if q.Get("deny") != "" {
		bq.Set("error", "access_denied")
		back.RawQuery = bq.Encode()
		http.Redirect(w, r, back.String(), http.StatusFound)
		return
	}
	code := newID()
	a.mu.Lock()
	a.codes[code] = grant{client: q.Get("client_id"), redirect: redirect, challenge: q.Get("code_challenge"), resource: q.Get("resource"), exp: time.Now().Add(time.Minute)}
	a.mu.Unlock()
	bq.Set("code", code)
	back.RawQuery = bq.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (a *AuthServer) issue(w http.ResponseWriter, client, resource string) {
	ttl := a.AccessTTL
	if ttl == 0 {
		ttl = time.Hour
	}
	acc, ref := "at-"+newID(), "rt-"+newID()
	a.access[acc] = token{client: client, resource: resource, exp: time.Now().Add(ttl)}
	a.refresh[ref] = token{client: client, resource: resource, exp: time.Now().Add(30 * 24 * time.Hour)}
	writeJSON(w, 200, map[string]any{"access_token": acc, "token_type": "Bearer", "expires_in": int(ttl / time.Second), "refresh_token": ref, "scope": "mcp"})
}

func (a *AuthServer) token(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	f := r.PostForm
	bad := func(code string) { writeJSON(w, 400, map[string]any{"error": code}) }
	a.mu.Lock()
	defer a.mu.Unlock()
	switch f.Get("grant_type") {
	case "authorization_code":
		g, ok := a.codes[f.Get("code")]
		delete(a.codes, f.Get("code"))
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		switch {
		case !ok || time.Now().After(g.exp):
			bad("invalid_grant")
		case g.client != f.Get("client_id") || g.redirect != f.Get("redirect_uri"):
			bad("invalid_grant")
		case base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge:
			bad("invalid_grant")
		case f.Get("resource") != g.resource:
			bad("invalid_target")
		default:
			a.stats.Logins++
			a.issue(w, g.client, g.resource)
		}
	case "refresh_token":
		t, ok := a.refresh[f.Get("refresh_token")]
		if !ok || t.client != f.Get("client_id") || time.Now().After(t.exp) {
			bad("invalid_grant")
			return
		}
		if res := f.Get("resource"); res != "" && res != t.resource {
			bad("invalid_target")
			return
		}
		delete(a.refresh, f.Get("refresh_token")) // rota
		a.stats.Refreshes++
		a.issue(w, t.client, t.resource)
	default:
		bad("unsupported_grant_type")
	}
}

func jsonBody(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}
