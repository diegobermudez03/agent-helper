package workspace

import (
	"fmt"
	"path"
	"strings"
)

// DefaultSecretPatterns es la lista de secretos que nunca entran al contexto
// automático. Sintaxis en Denylist.
var DefaultSecretPatterns = []string{
	// Variables de entorno, salvo las plantillas habituales.
	".env", ".env.*", "*.env",
	"!.env.example", "!.env.sample", "!.env.template", "!.env.dist",
	// Llaves y almacenes de certificados.
	"*.pem", "*.key", "*.p12", "*.pfx", "*.jks", "*.keystore", "*.kdbx",
	"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519",
	// Carpetas de credenciales.
	".ssh", ".aws", ".gnupg", ".azure", ".kube",
	// Archivos de credenciales de herramientas.
	".netrc", ".npmrc", ".pypirc", ".pgpass", ".htpasswd", ".git-credentials",
	"credentials.json", "*.tfstate", "*.tfstate.backup",
}

type secretRule struct {
	pattern string
	negate  bool
	full    bool // el patrón tiene "/": se compara con la ruta completa
}

// Denylist decide qué rutas son secretas. Sintaxis, inspirada en .gitignore:
//
//   - Un patrón sin "/" se compara con cada componente de la ruta, así que
//     ".ssh" excluye también todo lo que hay dentro.
//   - Un patrón con "/" se compara con la ruta (y con cada prefijo) desde la
//     raíz, por ejemplo "config/prod/*".
//   - "!" al inicio crea una excepción. Gana la última regla que coincide.
//   - Comodines de path.Match. La comparación ignora mayúsculas, porque macOS
//     y Windows las ignoran al abrir archivos.
type Denylist struct {
	rules []secretRule
}

// NewDenylist valida y compila los patrones.
func NewDenylist(patterns []string) (*Denylist, error) {
	d := &Denylist{}
	for _, p := range patterns {
		r := secretRule{pattern: strings.ToLower(strings.TrimSpace(p))}
		if s, ok := strings.CutPrefix(r.pattern, "!"); ok {
			r.negate, r.pattern = true, s
		}
		r.pattern = strings.Trim(r.pattern, "/")
		if r.pattern == "" {
			return nil, fmt.Errorf("workspace: empty secret pattern %q", p)
		}
		if _, err := path.Match(r.pattern, ""); err != nil {
			return nil, fmt.Errorf("workspace: bad secret pattern %q: %w", p, err)
		}
		r.full = strings.Contains(r.pattern, "/")
		d.rules = append(d.rules, r)
	}
	return d, nil
}

// Match indica si rel (relativa a la raíz, con "/") es secreta o está dentro
// de una carpeta secreta.
func (d *Denylist) Match(rel string) bool {
	rel = strings.ToLower(strings.Trim(rel, "/"))
	if rel == "" || rel == "." {
		return false
	}
	parts := strings.Split(rel, "/")
	for i := range parts {
		if d.matchOne(strings.Join(parts[:i+1], "/"), parts[i]) {
			return true
		}
	}
	return false
}

func (d *Denylist) matchOne(prefix, base string) bool {
	denied := false
	for _, r := range d.rules {
		subject := base
		if r.full {
			subject = prefix
		}
		if ok, _ := path.Match(r.pattern, subject); ok {
			denied = !r.negate
		}
	}
	return denied
}
