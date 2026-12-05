// Package oauth es el inicio de sesión de los servidores MCP remotos
// (TASK-035, ADR-0036), según la especificación de autorización de MCP:
// OAuth 2.1 con PKCE (S256), metadatos del recurso protegido (RFC 9728) y del
// servidor de autorización (RFC 8414, o OpenID Connect), registro dinámico de
// cliente (RFC 7591), indicador de recurso (RFC 8707) y revocación
// (RFC 7009). La redirección vuelve a un puerto local del motor (RFC 8252,
// callback.go).
//
// El motor es un cliente público: no tiene secreto propio y PKCE protege el
// código. Los tokens los guarda quien llama (en el llavero); este paquete no
// guarda nada.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
)

// Límites de las peticiones de este paquete.
const (
	fetchTimeout = 15 * time.Second
	maxBody      = 1 << 20
	// ClientName es el nombre con el que el motor se registra.
	ClientName = "Agent Helper"
)

// ServerMetadata son los metadatos del servidor de autorización (RFC 8414).
type ServerMetadata struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint,omitempty"`
	RevocationEndpoint    string   `json:"revocation_endpoint,omitempty"`
	CodeChallengeMethods  []string `json:"code_challenge_methods_supported,omitempty"`
	ScopesSupported       []string `json:"scopes_supported,omitempty"`
}

// Discovery es lo que hace falta para iniciar sesión en un servidor MCP.
type Discovery struct {
	// Resource es el valor del parámetro resource (RFC 8707): el
	// identificador del servidor MCP para el que valen los tokens.
	Resource string
	// Scope son los permisos que se piden ("" = los que dé el servidor).
	Scope  string
	Server ServerMetadata
}

// Errores.
var (
	// ErrNoRegistration: el servidor no ofrece registro dinámico de cliente
	// y el motor no tiene uno registrado para él.
	ErrNoRegistration = errors.New("the sign-in server does not let new apps register on their own (dynamic client registration)")
	// ErrNoOAuth: el servidor no publica cómo iniciar sesión.
	ErrNoOAuth = errors.New("the server does not say how to sign in (no OAuth metadata)")
)

// TokenError es un error del endpoint de tokens (RFC 6749 §5.2).
type TokenError struct {
	Status      int
	Code        string
	Description string
}

func (e *TokenError) Error() string {
	msg := fmt.Sprintf("the sign-in server answered %s", e.Code)
	if e.Code == "" {
		msg = fmt.Sprintf("the sign-in server answered HTTP %d", e.Status)
	}
	if e.Description != "" {
		msg += fmt.Sprintf(" (%q)", e.Description)
	}
	return msg
}

// NeedsLogin dice si el error significa que el refresco ya no vale y hay
// que volver a iniciar sesión.
func (e *TokenError) NeedsLogin() bool {
	switch e.Code {
	case "invalid_grant", "invalid_client", "unauthorized_client", "invalid_target":
		return true
	}
	return e.Status == http.StatusUnauthorized
}

// Client es el cliente registrado en un servidor de autorización.
type Client struct {
	ID          string `json:"id"`
	Secret      string `json:"secret,omitempty"`
	AuthMethod  string `json:"auth_method,omitempty"` // none, client_secret_post, client_secret_basic
	RedirectURI string `json:"redirect_uri"`
}

// Token es la respuesta del endpoint de tokens.
type Token struct {
	Access  string    `json:"access"`
	Refresh string    `json:"refresh,omitempty"`
	Scope   string    `json:"scope,omitempty"`
	Expiry  time.Time `json:"expiry,omitzero"`
}

// checkEndpoint: https, o http en esta máquina solo si el servidor MCP
// también está en ella (un servidor remoto no puede mandar al motor a hablar
// con servicios locales).
func checkEndpoint(raw string, mcpURL *url.URL) (*url.URL, error) {
	u, err := mcp.CheckURL(raw)
	if err != nil {
		return nil, err
	}
	if mcp.IsLoopback(u.Hostname()) && !mcp.IsLoopback(mcpURL.Hostname()) {
		return nil, errors.New("a remote server cannot send the sign-in to this computer")
	}
	return u, nil
}

// Discover averigua dónde y cómo iniciar sesión en el servidor MCP de
// mcpURL. resourceMetadata y scopeHint son los del WWW-Authenticate del 401
// (pueden estar vacíos).
func Discover(ctx context.Context, hc *http.Client, mcpURL *url.URL, resourceMetadata, scopeHint string) (*Discovery, error) {
	origin := &url.URL{Scheme: mcpURL.Scheme, Host: mcpURL.Host}
	path := strings.TrimSuffix(mcpURL.EscapedPath(), "/")
	// 1. Metadatos del recurso protegido (RFC 9728).
	var prmURLs []string
	if resourceMetadata != "" {
		if u, err := checkEndpoint(resourceMetadata, mcpURL); err == nil {
			prmURLs = append(prmURLs, u.String())
		}
	}
	if path != "" {
		prmURLs = append(prmURLs, origin.String()+"/.well-known/oauth-protected-resource"+path)
	}
	prmURLs = append(prmURLs, origin.String()+"/.well-known/oauth-protected-resource")
	var prm struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
		ScopesSupported      []string `json:"scopes_supported"`
	}
	found := false
	for _, u := range prmURLs {
		ok, err := getJSON(ctx, hc, u, &prm)
		if err != nil {
			return nil, fmt.Errorf("protected resource metadata: %w", err)
		}
		if ok {
			found = true
			break
		}
	}
	d := &Discovery{Resource: canonical(mcpURL)}
	var issuer string
	if found {
		if prm.Resource != "" {
			ru, err := url.Parse(prm.Resource)
			if err != nil || !mcp.SameOrigin(ru, mcpURL) {
				return nil, errors.New("the server's metadata names another site as the resource")
			}
			d.Resource = prm.Resource
		}
		if len(prm.AuthorizationServers) == 0 {
			return nil, errors.New("the server's metadata names no sign-in server")
		}
		issuer = prm.AuthorizationServers[0]
		d.Scope = strings.Join(prm.ScopesSupported, " ")
	} else {
		// Servidores de MCP 2025-03-26: el propio origen es el servidor de
		// autorización.
		issuer = origin.String()
	}
	if scopeHint != "" {
		d.Scope = scopeHint
	}
	iu, err := checkEndpoint(issuer, mcpURL)
	if err != nil {
		return nil, fmt.Errorf("sign-in server: %w", err)
	}
	// 2. Metadatos del servidor de autorización (RFC 8414 u OpenID Connect).
	iorig := &url.URL{Scheme: iu.Scheme, Host: iu.Host}
	ipath := strings.TrimSuffix(iu.EscapedPath(), "/")
	var asURLs []string
	if ipath != "" {
		asURLs = []string{iorig.String() + "/.well-known/oauth-authorization-server" + ipath,
			iorig.String() + "/.well-known/openid-configuration" + ipath,
			iorig.String() + ipath + "/.well-known/openid-configuration"}
	} else {
		asURLs = []string{iorig.String() + "/.well-known/oauth-authorization-server", iorig.String() + "/.well-known/openid-configuration"}
	}
	var md ServerMetadata
	mdFound := false
	for _, u := range asURLs {
		ok, err := getJSON(ctx, hc, u, &md)
		if err != nil {
			return nil, fmt.Errorf("sign-in server metadata: %w", err)
		}
		if ok {
			mdFound = true
			break
		}
	}
	switch {
	case mdFound:
		if md.Issuer != "" && strings.TrimSuffix(md.Issuer, "/") != strings.TrimSuffix(iu.String(), "/") {
			return nil, errors.New("the sign-in server's metadata names another issuer")
		}
	case !found:
		// Sin metadatos de ningún tipo: las rutas por defecto de MCP
		// 2025-03-26, solo si el servidor parece pedir OAuth.
		md = ServerMetadata{Issuer: iorig.String(), AuthorizationEndpoint: iorig.String() + "/authorize", TokenEndpoint: iorig.String() + "/token", RegistrationEndpoint: iorig.String() + "/register"}
	default:
		return nil, ErrNoOAuth
	}
	if md.AuthorizationEndpoint == "" || md.TokenEndpoint == "" {
		return nil, ErrNoOAuth
	}
	for _, e := range []*string{&md.AuthorizationEndpoint, &md.TokenEndpoint, &md.RegistrationEndpoint, &md.RevocationEndpoint} {
		if *e == "" {
			continue
		}
		if _, err := checkEndpoint(*e, mcpURL); err != nil {
			return nil, fmt.Errorf("sign-in server endpoint: %w", err)
		}
	}
	if len(md.CodeChallengeMethods) > 0 && !slices.Contains(md.CodeChallengeMethods, "S256") {
		return nil, errors.New("the sign-in server does not support PKCE (S256), which is required")
	}
	d.Server = md
	return d, nil
}

// canonical es la URL del servidor sin fragmento ni barra final.
func canonical(u *url.URL) string {
	c := *u
	c.Fragment, c.RawFragment = "", ""
	c.Scheme, c.Host = strings.ToLower(c.Scheme), strings.ToLower(c.Host)
	s := c.String()
	if c.RawQuery == "" {
		s = strings.TrimSuffix(s, "/")
	}
	return s
}

// getJSON pide un documento JSON. Devuelve false (sin error) si no existe
// (404 u otro 4xx).
func getJSON(ctx context.Context, hc *http.Client, u string, v any) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("MCP-Protocol-Version", mcp.ProtocolVersion)
	resp, err := hc.Do(req)
	if err != nil {
		return false, netErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 4 {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("HTTP %d from %s", resp.StatusCode, req.URL.Host)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return false, netErr(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("invalid JSON from %s", req.URL.Host)
	}
	return true, nil
}

func netErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		u, _ := url.Parse(ue.URL)
		host := ""
		if u != nil {
			host = u.Host
		}
		return fmt.Errorf("could not reach %s: %w", host, ue.Err)
	}
	return err
}

// Register registra el motor como cliente público con esa redirección.
func Register(ctx context.Context, hc *http.Client, md ServerMetadata, redirectURI string) (Client, error) {
	if md.RegistrationEndpoint == "" {
		return Client{}, ErrNoRegistration
	}
	body, _ := json.Marshal(map[string]any{
		"client_name":                ClientName,
		"redirect_uris":              []string{redirectURI},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, md.RegistrationEndpoint, strings.NewReader(string(body)))
	if err != nil {
		return Client{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return Client{}, netErr(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if resp.StatusCode/100 != 2 {
		return Client{}, fmt.Errorf("registering with the sign-in server failed: %w", tokenError(resp.StatusCode, b))
	}
	var r struct {
		ClientID   string `json:"client_id"`
		Secret     string `json:"client_secret"`
		AuthMethod string `json:"token_endpoint_auth_method"`
	}
	if json.Unmarshal(b, &r) != nil || r.ClientID == "" {
		return Client{}, errors.New("the sign-in server's registration answer has no client_id")
	}
	return Client{ID: r.ClientID, Secret: r.Secret, AuthMethod: r.AuthMethod, RedirectURI: redirectURI}, nil
}

// Random da un valor aleatorio en base64url (state, verificador de PKCE).
func Random() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Challenge es el code_challenge S256 del verificador.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthURL es la página de inicio de sesión que se abre en el navegador.
func AuthURL(d *Discovery, c Client, state, verifier string) string {
	u, _ := url.Parse(d.Server.AuthorizationEndpoint)
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", c.ID)
	q.Set("redirect_uri", c.RedirectURI)
	q.Set("code_challenge", Challenge(verifier))
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	q.Set("resource", d.Resource)
	if d.Scope != "" {
		q.Set("scope", d.Scope)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// Exchange cambia el código de la redirección por los tokens.
func Exchange(ctx context.Context, hc *http.Client, d *Discovery, c Client, code, verifier string) (Token, error) {
	f := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.RedirectURI},
		"code_verifier": {verifier}, "resource": {d.Resource}}
	return tokenRequest(ctx, hc, d.Server.TokenEndpoint, c, f, "")
}

// Refresh pide un token nuevo con el de refresco. Si el servidor no da otro
// de refresco, se conserva el anterior.
func Refresh(ctx context.Context, hc *http.Client, tokenEndpoint string, c Client, refresh, resource, scope string) (Token, error) {
	f := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}
	if resource != "" {
		f.Set("resource", resource)
	}
	if scope != "" {
		f.Set("scope", scope)
	}
	return tokenRequest(ctx, hc, tokenEndpoint, c, f, refresh)
}

func tokenRequest(ctx context.Context, hc *http.Client, endpoint string, c Client, f url.Values, oldRefresh string) (Token, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	basic := c.AuthMethod == "client_secret_basic" && c.Secret != ""
	if !basic {
		f.Set("client_id", c.ID)
		if c.Secret != "" && c.AuthMethod != "none" {
			f.Set("client_secret", c.Secret)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(f.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if basic {
		req.SetBasicAuth(url.QueryEscape(c.ID), url.QueryEscape(c.Secret))
	}
	resp, err := hc.Do(req)
	if err != nil {
		return Token{}, netErr(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if resp.StatusCode != http.StatusOK {
		return Token{}, tokenError(resp.StatusCode, b)
	}
	var r struct {
		Access    string          `json:"access_token"`
		Type      string          `json:"token_type"`
		ExpiresIn json.RawMessage `json:"expires_in"`
		Refresh   string          `json:"refresh_token"`
		Scope     string          `json:"scope"`
	}
	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if ct == "application/x-www-form-urlencoded" {
		// Algunos servidores (GitHub sin Accept) responden en formulario.
		v, _ := url.ParseQuery(string(b))
		r.Access, r.Type, r.Refresh, r.Scope = v.Get("access_token"), v.Get("token_type"), v.Get("refresh_token"), v.Get("scope")
		r.ExpiresIn = json.RawMessage(v.Get("expires_in"))
	} else if json.Unmarshal(b, &r) != nil {
		return Token{}, errors.New("the sign-in server's token answer is not valid JSON")
	}
	if r.Access == "" {
		return Token{}, errors.New("the sign-in server's token answer has no access_token")
	}
	if r.Type != "" && !strings.EqualFold(r.Type, "bearer") {
		return Token{}, fmt.Errorf("the sign-in server gave a token of type %q; only Bearer is supported", r.Type)
	}
	t := Token{Access: r.Access, Refresh: r.Refresh, Scope: r.Scope}
	if t.Refresh == "" {
		t.Refresh = oldRefresh
	}
	var secs float64
	if s := strings.Trim(string(r.ExpiresIn), `" `); s != "" {
		if _, err := fmt.Sscanf(s, "%g", &secs); err == nil && secs > 0 {
			t.Expiry = time.Now().Add(time.Duration(secs) * time.Second)
		}
	}
	return t, nil
}

func tokenError(status int, body []byte) *TokenError {
	var e struct {
		Code string `json:"error"`
		Desc string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &e)
	return &TokenError{Status: status, Code: clip(e.Code, 60), Description: clip(e.Desc, 200)}
}

func clip(s string, n int) string {
	s = strings.ToValidUTF8(strings.Join(strings.Fields(s), " "), "")
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "…"
}

// Revoke pide al servidor que invalide un token (mejor esfuerzo).
func Revoke(ctx context.Context, hc *http.Client, endpoint string, c Client, token, hint string) error {
	if endpoint == "" || token == "" {
		return nil
	}
	f := url.Values{"token": {token}}
	if hint != "" {
		f.Set("token_type_hint", hint)
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	if c.AuthMethod != "client_secret_basic" {
		f.Set("client_id", c.ID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(f.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if c.AuthMethod == "client_secret_basic" && c.Secret != "" {
		req.SetBasicAuth(url.QueryEscape(c.ID), url.QueryEscape(c.Secret))
	}
	resp, err := hc.Do(req)
	if err != nil {
		return netErr(err)
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}
