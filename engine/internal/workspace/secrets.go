package workspace

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// DefaultSecretPatterns es la lista de secretos que nunca entran al contexto
// automático. Sintaxis en Denylist.
var DefaultSecretPatterns = []string{
	// Variables de entorno, salvo las plantillas habituales.
	".env", ".env.*", "*.env",
	"!.env.example", "!.env.sample", "!.env.template", "!.env.dist",
	// Llaves y almacenes de certificados.
	"*.pem", "*.key", "*.p12", "*.pfx", "*.jks", "*.keystore", "*.ppk",
	"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519", "id_ecdsa_sk", "id_ed25519_sk",
	// Gestores de contraseñas, llaveros y carteras (revisado en TASK-039).
	"*.kdbx", "*.kdb", "*.1pux", "*.opvault", "*.keychain", "*.keychain-db", "wallet.dat",
	// Perfiles de VPN (suelen llevar la llave dentro).
	"*.ovpn",
	// Carpetas de credenciales.
	".ssh", ".aws", ".gnupg", ".azure", ".kube", ".docker", ".password-store",
	// Archivos de credenciales de herramientas.
	".netrc", ".npmrc", ".pypirc", ".pgpass", ".htpasswd", ".git-credentials",
	"credentials.json", "*.tfstate", "*.tfstate.backup",
}

// HomeSecretPatterns se suman a la lista de secretos cuando la raíz es la
// carpeta personal del usuario (ADR-0016). Van anclados a la raíz: excluyen
// las carpetas y archivos ocultos de primer nivel (configuración y
// credenciales de casi todas las herramientas: ~/.ssh, ~/.config, ~/.aws,
// historiales de la terminal, perfiles de Firefox en Linux…), ~/Library en
// macOS (llaveros, perfiles y cookies de los navegadores, correo, mensajes) y
// ~/AppData en Windows y el registro del usuario de Windows (NTUSER.DAT y
// sus registros, en la raíz de la carpeta personal). Más abajo, los
// proyectos del usuario siguen visibles.
var HomeSecretPatterns = []string{"/.*", "/Library", "/AppData", "/NTUSER.DAT*", "/ntuser.ini"}

// forbiddenRootPatterns son las zonas de la carpeta personal que no pueden ser
// la raíz de trabajo ni aunque el usuario las elija: guardan llaves y
// credenciales enteras.
var forbiddenRootPatterns = append([]string{"/Library", "/AppData", "/.config", "/.local"}, DefaultSecretPatterns...)

// CheckRoot decide si dir (absoluta y ya resuelta) puede ser un directorio de
// trabajo, dada la carpeta personal home. Rechaza la raíz del disco, las
// carpetas que contienen la personal (p. ej. /Users, que expone las de otros
// usuarios) y las zonas de credenciales de la personal (~/.ssh, ~/Library…).
// La personal misma sí se permite: entonces se aplica HomeSecretPatterns.
func CheckRoot(dir, home string) error {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("%s is not an absolute path", dir)
	}
	if dir == filepath.Dir(dir) {
		return fmt.Errorf("the whole disk cannot be the working folder")
	}
	if home == "" {
		return nil
	}
	home = realPath(home)
	rel, err := filepath.Rel(dir, home)
	if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%s contains the home folder of every user; choose your home folder or a folder inside it", dir)
	}
	rel, err = filepath.Rel(home, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil // es la personal, o está fuera de ella
	}
	d, err := NewDenylist(forbiddenRootPatterns)
	if err != nil {
		return err
	}
	if d.Match(filepath.ToSlash(rel)) {
		return fmt.Errorf("%s holds keys, passwords or app settings and cannot be the working folder", dir)
	}
	return nil
}

// realPath resuelve symlinks (en macOS /var es /private/var); si falla,
// devuelve la ruta limpia.
func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

type secretRule struct {
	pattern string
	negate  bool
	full    bool // el patrón tiene "/" o empieza por "/": se compara con la ruta desde la raíz
}

// Denylist decide qué rutas son secretas. Sintaxis, inspirada en .gitignore:
//
//   - Un patrón sin "/" se compara con cada componente de la ruta, así que
//     ".ssh" excluye también todo lo que hay dentro.
//   - Un patrón con "/" se compara con la ruta (y con cada prefijo) desde la
//     raíz, por ejemplo "config/prod/*". Un "/" inicial ancla un patrón de un
//     solo componente a la raíz: "/.*" excluye ".ssh" pero no "src/.env.example".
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
		anchored := strings.HasPrefix(r.pattern, "/")
		r.pattern = strings.Trim(r.pattern, "/")
		if r.pattern == "" {
			return nil, fmt.Errorf("workspace: empty secret pattern %q", p)
		}
		if _, err := path.Match(r.pattern, ""); err != nil {
			return nil, fmt.Errorf("workspace: bad secret pattern %q: %w", p, err)
		}
		r.full = anchored || strings.Contains(r.pattern, "/")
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
