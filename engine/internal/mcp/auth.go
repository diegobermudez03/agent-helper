package mcp

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// TokenSource da el token de acceso de OAuth de un servidor remoto (TASK-035,
// ADR-0036). El motor lo guarda en el llavero; el transporte solo lo pide.
type TokenSource interface {
	// Token es el token vigente ("" = sin sesión: la petición va sin él y el
	// servidor dirá si hace falta iniciarla). Refresca el token si está por
	// vencer.
	Token(ctx context.Context) (string, error)
	// Refresh pide otro token después de que el servidor rechazó rejected.
	// Devuelve un error que cumple errors.Is(err, ErrAuthRequired) si hay que
	// volver a iniciar sesión.
	Refresh(ctx context.Context, rejected string) (string, error)
}

// ErrAuthRequired: el servidor pide iniciar sesión (o la sesión venció y no
// se pudo renovar).
var ErrAuthRequired = errors.New("the MCP server needs the user to sign in")

// AuthError es un 401 (o un 403 por permisos insuficientes) del servidor,
// con lo que dijo en WWW-Authenticate para iniciar sesión.
type AuthError struct {
	// ResourceMetadata es la URL de los metadatos del recurso protegido
	// (RFC 9728), si el servidor la dio.
	ResourceMetadata string
	// Scope son los permisos que pide, si los dijo.
	Scope string
}

func (e *AuthError) Error() string {
	return "the server needs the user to sign in; they can do it in the agent-helper panel (Connectors, Connect)"
}

// Is hace que errors.Is(err, ErrAuthRequired) sea cierto.
func (e *AuthError) Is(target error) bool { return target == ErrAuthRequired }

func authErrorFrom(resp *http.Response) *AuthError {
	ae := &AuthError{}
	for _, h := range resp.Header.Values("WWW-Authenticate") {
		scheme, params := ParseChallenge(h)
		if !strings.EqualFold(scheme, "Bearer") {
			continue
		}
		ae.ResourceMetadata, ae.Scope = params["resource_metadata"], params["scope"]
	}
	return ae
}

func insufficientScope(resp *http.Response) bool {
	for _, h := range resp.Header.Values("WWW-Authenticate") {
		if _, p := ParseChallenge(h); p["error"] == "insufficient_scope" {
			return true
		}
	}
	return false
}

// ParseChallenge lee un desafío de WWW-Authenticate: el esquema y sus
// parámetros (clave=valor o clave="valor").
func ParseChallenge(h string) (string, map[string]string) {
	h = strings.TrimSpace(h)
	scheme, rest, _ := strings.Cut(h, " ")
	params := map[string]string{}
	for rest = strings.TrimSpace(rest); rest != ""; rest = strings.TrimLeft(strings.TrimSpace(rest), ",") {
		rest = strings.TrimSpace(rest)
		eq := strings.IndexByte(rest, '=')
		if eq <= 0 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(rest[:eq]))
		rest = strings.TrimSpace(rest[eq+1:])
		var val string
		if strings.HasPrefix(rest, `"`) {
			var b strings.Builder
			i := 1
			for ; i < len(rest); i++ {
				if rest[i] == '\\' && i+1 < len(rest) {
					i++
					b.WriteByte(rest[i])
					continue
				}
				if rest[i] == '"' {
					break
				}
				b.WriteByte(rest[i])
			}
			val = b.String()
			if i < len(rest) {
				i++
			}
			rest = rest[i:]
		} else {
			end := strings.IndexByte(rest, ',')
			if end < 0 {
				end = len(rest)
			}
			val, rest = strings.TrimSpace(rest[:end]), rest[end:]
		}
		params[key] = val
	}
	return scheme, params
}
