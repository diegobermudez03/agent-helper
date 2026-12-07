package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/diegobermudez03/agent-helper/engine/internal/i18n"
	"net/url"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/keyring"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
	"github.com/diegobermudez03/agent-helper/engine/internal/oauth"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Inicio de sesión de los servidores MCP remotos (TASK-035, ADR-0036).
//
// La sesión de cada servidor es un elemento del llavero (oauthKey): el
// cliente registrado, los endpoints y los tokens, y la URL del servidor para
// la que valen. Nada de eso va a la base, al panel ni al registro. El
// servicio guarda en memoria una copia para no leer el llavero en cada
// petición.

const (
	// authFlowTimeout: lo que espera el puerto local a que el usuario
	// termine de iniciar sesión.
	authFlowTimeout = 10 * time.Minute
	// connectTimeout acota mcp.connect (por debajo de los 60 s del host).
	connectTimeout = 45 * time.Second
	// refreshEarly: un token que vence antes de esto se renueva antes de
	// usarlo.
	refreshEarly = time.Minute
)

func oauthKey(serverID string) string { return "mcp-oauth/" + serverID }

// oauthRecord es la sesión guardada en el llavero.
type oauthRecord struct {
	V                  int          `json:"v"`
	ServerURL          string       `json:"server_url"`
	Resource           string       `json:"resource"`
	Issuer             string       `json:"issuer"`
	TokenEndpoint      string       `json:"token_endpoint"`
	RevocationEndpoint string       `json:"revocation_endpoint,omitempty"`
	Scope              string       `json:"scope,omitempty"`
	Client             oauth.Client `json:"client"`
	Token              oauth.Token  `json:"token"`
	// NeedsLogin: el refresco falló; hay que volver a iniciar sesión.
	NeedsLogin bool `json:"needs_login,omitempty"`
}

func (r *oauthRecord) connected(serverURL string) bool {
	return r != nil && r.Token.Access != "" && !r.NeedsLogin && r.ServerURL == serverURL
}

// authFlow es un inicio de sesión esperando la redirección.
type authFlow struct {
	cb    *oauth.Callback
	timer *time.Timer
}

// authState es el estado de las sesiones en memoria.
type authState struct {
	mu      sync.Mutex
	records map[string]*oauthRecord // copia del llavero; nil = no hay
	loaded  map[string]bool
	flows   map[string]*authFlow
	errs    map[string]string // por qué falló el último intento
	needed  map[string]bool   // el servidor pidió iniciar sesión
	locks   map[string]*sync.Mutex
}

func newAuthState() *authState {
	return &authState{records: map[string]*oauthRecord{}, loaded: map[string]bool{}, flows: map[string]*authFlow{},
		errs: map[string]string{}, needed: map[string]bool{}, locks: map[string]*sync.Mutex{}}
}

// lock serializa los refrescos de un servidor.
func (a *authState) lock(id string) *sync.Mutex {
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.locks[id]
	if l == nil {
		l = &sync.Mutex{}
		a.locks[id] = l
	}
	return l
}

// loadAuth lee la sesión de un servidor (de la copia o del llavero). Devuelve
// una copia que se puede cambiar.
func (s *Service) loadAuth(id string) *oauthRecord {
	a := s.auth
	a.mu.Lock()
	if a.loaded[id] {
		r := a.records[id]
		a.mu.Unlock()
		if r == nil {
			return nil
		}
		c := *r
		return &c
	}
	a.mu.Unlock()
	var rec *oauthRecord
	v, err := s.keys.Get(oauthKey(id))
	switch {
	case err == nil:
		var r oauthRecord
		if json.Unmarshal([]byte(v), &r) == nil {
			rec = &r
		} else {
			s.cfg.Logf("mcp %s: unreadable sign-in record", id)
		}
	case !errors.Is(err, keyring.ErrNotFound) && !errors.Is(err, keyring.ErrUnsupported):
		s.cfg.Logf("mcp %s: read sign-in: %q", id, err.Error())
		return nil // sin guardar en la copia: se reintenta
	}
	a.mu.Lock()
	a.records[id], a.loaded[id] = rec, true
	a.mu.Unlock()
	if rec == nil {
		return nil
	}
	c := *rec
	return &c
}

// saveAuth guarda la sesión en el llavero y en la copia.
func (s *Service) saveAuth(id string, r *oauthRecord) error {
	r.V = 1
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := s.keys.Set(oauthKey(id), string(b)); err != nil {
		return err
	}
	c := *r
	s.auth.mu.Lock()
	s.auth.records[id], s.auth.loaded[id] = &c, true
	s.auth.mu.Unlock()
	return nil
}

// forgetAuth borra la sesión de un servidor y cancela su inicio de sesión
// pendiente (al quitarlo o cambiar su URL).
func (s *Service) forgetAuth(id string) {
	if err := s.keys.Delete(oauthKey(id)); err != nil && !errors.Is(err, keyring.ErrUnsupported) {
		s.cfg.Logf("mcp %s: delete sign-in: %q", id, err.Error())
	}
	a := s.auth
	a.mu.Lock()
	f := a.flows[id]
	delete(a.flows, id)
	a.records[id], a.loaded[id] = nil, true
	delete(a.errs, id)
	delete(a.needed, id)
	a.mu.Unlock()
	if f != nil {
		f.timer.Stop()
		f.cb.Close()
	}
}

// serverToken es el mcp.TokenSource de un servidor remoto.
type serverToken struct {
	s   *Service
	id  string
	url string
}

func (s *Service) tokenSource(m store.MCPServer) mcp.TokenSource {
	return &serverToken{s: s, id: m.ID, url: m.URL}
}

func (t *serverToken) Token(ctx context.Context) (string, error) {
	r := t.s.loadAuth(t.id)
	if !r.connected(t.url) {
		return "", nil
	}
	if r.Token.Expiry.IsZero() || time.Until(r.Token.Expiry) > refreshEarly || r.Token.Refresh == "" {
		return r.Token.Access, nil
	}
	tok, err := t.refresh(ctx, r.Token.Access)
	if errors.Is(err, mcp.ErrAuthRequired) {
		return "", nil // el servidor dirá que hace falta iniciar sesión
	}
	if err != nil && time.Now().Before(r.Token.Expiry) {
		return r.Token.Access, nil // aún vale: se intenta con él
	}
	return tok, err
}

func (t *serverToken) Refresh(ctx context.Context, rejected string) (string, error) {
	return t.refresh(ctx, rejected)
}

// refresh renueva el token si sigue siendo old (si otra petición ya lo
// renovó, devuelve el nuevo).
func (t *serverToken) refresh(ctx context.Context, old string) (string, error) {
	l := t.s.auth.lock(t.id)
	l.Lock()
	defer l.Unlock()
	r := t.s.loadAuth(t.id)
	if !r.connected(t.url) {
		return "", &mcp.AuthError{}
	}
	if r.Token.Access != old {
		return r.Token.Access, nil
	}
	name := t.s.serverName(t.id)
	if r.Token.Refresh == "" {
		t.s.expireAuth(t.id, r, name, "no refresh token")
		return "", &mcp.AuthError{}
	}
	tok, err := oauth.Refresh(ctx, mcp.HTTPClient, r.TokenEndpoint, r.Client, r.Token.Refresh, r.Resource, "")
	var te *oauth.TokenError
	if errors.As(err, &te) && te.NeedsLogin() {
		t.s.expireAuth(t.id, r, name, te.Code)
		return "", &mcp.AuthError{}
	}
	if err != nil {
		t.s.cfg.Logf("mcp %q: refresh failed: %q", name, err.Error())
		return "", fmt.Errorf("could not renew the sign-in: %w", err)
	}
	r.Token = tok
	if err := t.s.saveAuth(t.id, r); err != nil {
		t.s.cfg.Logf("mcp %q: save renewed sign-in: %q", name, err.Error())
		// El token nuevo vale igual en esta sesión del motor.
		t.s.auth.mu.Lock()
		c := *r
		t.s.auth.records[t.id] = &c
		t.s.auth.mu.Unlock()
	}
	return tok.Access, nil
}

// expireAuth marca que hay que volver a iniciar sesión (sin borrar el
// cliente registrado).
func (s *Service) expireAuth(id string, r *oauthRecord, name, why string) {
	s.cfg.Logf("mcp %q: sign-in expired (%q)", name, why)
	r.Token, r.NeedsLogin = oauth.Token{}, true
	if err := s.saveAuth(id, r); err != nil {
		s.cfg.Logf("mcp %q: save expired sign-in: %q", name, err.Error())
		c := *r
		s.auth.mu.Lock()
		s.auth.records[id] = &c
		s.auth.mu.Unlock()
	}
}

func (s *Service) serverName(id string) string {
	m, err := s.cfg.Store.GetMCPServer(context.Background(), id)
	if err != nil {
		return id
	}
	return m.Name
}

// authView es el estado de la sesión de un servidor remoto para la vista.
func (s *Service) authView(m store.MCPServer, st mcp.Status, out *api.MCPServer) {
	r := s.loadAuth(m.ID)
	a := s.auth
	a.mu.Lock()
	out.AuthPending, out.AuthError = a.flows[m.ID] != nil, a.errs[m.ID]
	needed := a.needed[m.ID]
	a.mu.Unlock()
	switch {
	case r.connected(m.URL):
		out.Auth = "connected"
		if u, err := url.Parse(r.Issuer); err == nil {
			out.AuthServer = u.Host
		}
	case r != nil && r.NeedsLogin && r.ServerURL == m.URL:
		out.Auth = "expired"
	case st.AuthRequired || needed:
		out.Auth = "required"
	}
}

func (s *Service) markAuthNeeded(id string) {
	s.auth.mu.Lock()
	s.auth.needed[id] = true
	s.auth.mu.Unlock()
}

func isRemote(m store.MCPServer) bool {
	return m.Transport == mcp.TransportHTTP || m.Transport == mcp.TransportSSE
}

// mcpConnect empieza el inicio de sesión: pregunta al servidor dónde se
// inicia, registra el motor si hace falta, abre el puerto local de la
// redirección y devuelve la página que el panel abre.
func (s *Service) mcpConnect(ctx context.Context, p api.MCPServerParams) (api.MCPConnectResult, error) {
	m, err := s.cfg.Store.GetMCPServer(ctx, p.ID)
	if err != nil {
		return api.MCPConnectResult{}, err
	}
	if !isRemote(m) {
		return api.MCPConnectResult{}, invalid("only remote connectors (by URL) sign in")
	}
	if _, err := s.keys.Get("probe"); errors.Is(err, keyring.ErrUnsupported) {
		return api.MCPConnectResult{}, invalid("this system has no supported keychain to keep the sign-in yet")
	}
	u, err := mcp.CheckURL(m.URL)
	if err != nil {
		return api.MCPConnectResult{}, invalid("server URL: %v", err)
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	res, err := s.startConnect(ctx, m, u)
	if err != nil {
		s.auth.mu.Lock()
		s.auth.errs[m.ID] = clip(err.Error(), maxViewMCPError, "…")
		s.auth.mu.Unlock()
		s.cfg.Logf("mcp %q: sign-in could not start: %q", m.Name, err.Error())
		return api.MCPConnectResult{}, err
	}
	return res, nil
}

func (s *Service) startConnect(ctx context.Context, m store.MCPServer, u *url.URL) (api.MCPConnectResult, error) {
	// Lo que dice el servidor al pedirle sin sesión (WWW-Authenticate).
	spec := s.mcpSpec(m, nil)
	spec.Auth = nil
	hint := &mcp.AuthError{}
	c, err := mcp.Start(ctx, spec, "agent-helper")
	switch {
	case errors.As(err, &hint):
	case err == nil:
		c.Close()
		return api.MCPConnectResult{}, invalid("this connector does not ask to sign in; it already works without it")
	default:
		return api.MCPConnectResult{}, err
	}
	d, err := oauth.Discover(ctx, mcp.HTTPClient, u, hint.ResourceMetadata, hint.Scope)
	if err != nil {
		return api.MCPConnectResult{}, err
	}
	// El puerto del cliente ya registrado en ese servidor, si está libre; si
	// no, otro puerto y un registro nuevo.
	var cb *oauth.Callback
	var client oauth.Client
	if prev := s.loadAuth(m.ID); prev != nil && prev.Issuer == d.Server.Issuer && prev.Client.ID != "" {
		if port := oauth.Port(prev.Client.RedirectURI); port > 0 {
			if cb, err = oauth.Listen(port); err == nil {
				client = prev.Client
			}
		}
	}
	if cb == nil {
		if cb, err = oauth.Listen(0); err != nil {
			return api.MCPConnectResult{}, fmt.Errorf("could not open a local port for the sign-in: %w", err)
		}
		if client, err = oauth.Register(ctx, mcp.HTTPClient, d.Server, cb.RedirectURI); err != nil {
			cb.Close()
			return api.MCPConnectResult{}, err
		}
	}
	state, verifier := oauth.Random(), oauth.Random()
	authURL := oauth.AuthURL(d, client, state, verifier)
	au, _ := url.Parse(d.Server.AuthorizationEndpoint)

	flow := &authFlow{cb: cb}
	a := s.auth
	a.mu.Lock()
	old := a.flows[m.ID]
	a.flows[m.ID] = flow
	delete(a.errs, m.ID)
	a.mu.Unlock()
	if old != nil {
		old.timer.Stop()
		old.cb.Close()
	}
	end := func(errMsg string) bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.flows[m.ID] != flow {
			return false
		}
		delete(a.flows, m.ID)
		if errMsg != "" {
			a.errs[m.ID] = errMsg
		} else {
			delete(a.errs, m.ID)
			delete(a.needed, m.ID)
		}
		return true
	}
	flow.timer = time.AfterFunc(authFlowTimeout, func() {
		if end("the sign-in was not finished in time") {
			cb.Close()
		}
	})
	// Las páginas de vuelta van en el idioma del panel (ADR-0048).
	lang, _ := s.cfg.Store.UILanguage(ctx)
	cb.Lang = lang
	cb.Serve(state, func(r oauth.Result) oauth.Page {
		fail := func(msg, page string) oauth.Page {
			flow.timer.Stop()
			end(msg)
			s.cfg.Logf("mcp %q: sign-in failed: %q", m.Name, msg)
			return oauth.Page{Lang: lang, Title: i18n.T(lang, "oauth_failed_title", map[string]string{"name": m.Name}),
				Message: page + " " + i18n.T(lang, "oauth_failed_retry", nil)}
		}
		if r.Error != "" {
			return fail(fmt.Sprintf("the sign-in server answered %q", r.Error), i18n.T(lang, "oauth_denied", map[string]string{"error": r.Error}))
		}
		ectx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		tok, err := oauth.Exchange(ectx, mcp.HTTPClient, d, client, r.Code, verifier)
		if err != nil {
			return fail(err.Error(), i18n.T(lang, "oauth_no_token", nil))
		}
		cur, err := s.cfg.Store.GetMCPServer(ectx, m.ID)
		if err != nil || cur.URL != m.URL {
			return fail("the connector was changed or removed during the sign-in", i18n.T(lang, "oauth_changed", nil))
		}
		rec := &oauthRecord{ServerURL: m.URL, Resource: d.Resource, Issuer: d.Server.Issuer, TokenEndpoint: d.Server.TokenEndpoint,
			RevocationEndpoint: d.Server.RevocationEndpoint, Scope: d.Scope, Client: client, Token: tok}
		if err := s.saveAuth(m.ID, rec); err != nil {
			s.cfg.Logf("mcp %q: save sign-in: %q", m.Name, err.Error())
			return fail("the sign-in could not be stored in the system keychain", i18n.T(lang, "oauth_keyring", nil))
		}
		flow.timer.Stop()
		end("")
		s.mcp.Stop(m.ID) // la próxima petición abre una sesión con el token
		s.cfg.Logf("mcp %q: signed in", m.Name)
		return oauth.Page{OK: true, Lang: lang, Title: i18n.T(lang, "oauth_ok_title", map[string]string{"name": m.Name}),
			Message: i18n.T(lang, "oauth_ok_message", nil)}
	})
	s.cfg.Logf("mcp %q: sign-in started", m.Name)
	return api.MCPConnectResult{AuthURL: authURL, AuthServer: au.Host}, nil
}

// mcpDisconnect cierra la sesión: pide al servidor que invalide el token de
// refresco (si sabe cómo) y lo borra del llavero. El cliente registrado se
// conserva para volver a conectar.
func (s *Service) mcpDisconnect(ctx context.Context, p api.MCPServerParams) (struct{}, error) {
	m, err := s.cfg.Store.GetMCPServer(ctx, p.ID)
	if err != nil {
		return struct{}{}, err
	}
	a := s.auth
	a.mu.Lock()
	f := a.flows[m.ID]
	delete(a.flows, m.ID)
	delete(a.errs, m.ID)
	a.mu.Unlock()
	if f != nil {
		f.timer.Stop()
		f.cb.Close()
	}
	r := s.loadAuth(m.ID)
	if r != nil {
		tok := r.Token.Refresh
		hint := "refresh_token"
		if tok == "" {
			tok, hint = r.Token.Access, "access_token"
		}
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		if err := oauth.Revoke(rctx, mcp.HTTPClient, r.RevocationEndpoint, r.Client, tok, hint); err != nil {
			s.cfg.Logf("mcp %q: revoke: %q", m.Name, err.Error())
		}
		cancel()
		r.Token, r.NeedsLogin = oauth.Token{}, false
		if err := s.saveAuth(m.ID, r); err != nil {
			s.mcp.Stop(m.ID)
			return struct{}{}, fmt.Errorf("could not remove the sign-in from the system keychain: %w", err)
		}
	}
	s.mcp.Stop(m.ID)
	s.markAuthNeeded(m.ID)
	s.cfg.Logf("mcp %q: signed out", m.Name)
	return struct{}{}, nil
}

// closeAuthFlows cierra los puertos de los inicios de sesión pendientes.
func (s *Service) closeAuthFlows() {
	s.auth.mu.Lock()
	flows := s.auth.flows
	s.auth.flows = map[string]*authFlow{}
	s.auth.mu.Unlock()
	for _, f := range flows {
		f.timer.Stop()
		f.cb.Close()
	}
}
