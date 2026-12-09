// Package support arma lo que el motor aporta al informe para soporte
// (TASK-041, ADR-0030): las últimas líneas de error de sus registros, ya
// limpias de datos personales.
//
// La beta no tiene telemetría (ADR-0003): el informe lo copia la persona y lo
// manda ella. Por eso lo que sale de aquí no puede llevar texto de
// conversaciones, contenido de archivos, rutas personales ni secretos. Las
// reglas de Redactor son una lista de exclusión deliberadamente agresiva:
// prefiere borrar de más a dejar pasar un dato.
package support

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Marcas que reemplazan lo que se quita.
const (
	MarkSecret = "<secret>"
	MarkPath   = "<path>"
	MarkUser   = "<user>"
	MarkEmail  = "<email>"
	MarkText   = "<text>"
	MarkName   = "<connector>"
)

// Redactor quita de un texto lo que no puede salir en un informe.
type Redactor struct {
	// Home es la carpeta personal (y su ruta resuelta, si difiere).
	Home []string
	// User es el nombre de la cuenta del sistema.
	User string
	// Secrets son valores que nunca pueden aparecer (secretos de los
	// conectores, variables de entorno de los conectores).
	Secrets []string
	// Names son nombres que eligió el usuario (los de sus conectores).
	Names []string
	// Texts son textos del usuario que un error podría haber copiado tal
	// cual (los pedidos de sus tareas recientes).
	Texts []string
}

var (
	// Comillas: en los registros, lo citado con %q suele ser texto que vino
	// de fuera (rutas, nombres, salidas de comandos, respuestas de la IA).
	reQuoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'[^'\n]*'|«[^»\n]*»|“[^”\n]*”`)
	reEmail  = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	// Asignaciones con nombre de secreto (token=…, password: …) y
	// credenciales HTTP (Bearer …).
	reKeyed  = regexp.MustCompile(`(?i)\b(token|api[_-]?key|apikey|secret|password|passwd|pwd|authorization|auth|cookie|session|credential)s?(\s*[:=]\s*)[^\s,;)\]}]+`)
	reBearer = regexp.MustCompile(`(?i)\b(bearer|basic)(\s+)[^\s,;)\]}]+`)
	// Formatos conocidos de llaves y cadenas largas con aspecto aleatorio.
	reTokens = regexp.MustCompile(`\b(?:sk|pk|rk)-[A-Za-z0-9_-]{12,}|\bgh[pousr]_[A-Za-z0-9]{16,}|\bgithub_pat_[A-Za-z0-9_]{20,}|\bxox[abprs]-[A-Za-z0-9-]{10,}|\bAKIA[0-9A-Z]{16}\b|\bAIza[0-9A-Za-z_-]{20,}|\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9._-]+|[A-Za-z0-9+/_=-]{40,}`)
	// URL: se conserva el esquema y el servidor.
	reURL = regexp.MustCompile(`\b([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s"'<>]+)([^\s"'<>]*)`)
	// Rutas absolutas (Unix, ~ y Windows, incluidas las UNC). La carpeta
	// personal ya se cambió por "~": en Windows queda "~\…" (TASK-043).
	rePath = regexp.MustCompile(`(?:~|\B)/[^\s:;,'"()<>\[\]{}]*[^\s:;,.'"()<>\[\]{}]|~\\[^\s:;,'"()<>\[\]{}]*|\b[A-Za-z]:\\[^\s:;,'"()<>\[\]{}]*|\\\\[^\s\\]+\\[^\s:;,'"()<>\[\]{}]*`)
)

// Line limpia una línea del registro.
func (r Redactor) Line(s string) string {
	// Lo exacto primero: secretos conocidos, la carpeta personal y la cuenta.
	for _, v := range r.secrets() {
		s = strings.ReplaceAll(s, v, MarkSecret)
	}
	for _, v := range longFirst(r.Texts, 8) {
		s = strings.ReplaceAll(s, v, MarkText)
	}
	for _, v := range longFirst(r.Names, 3) {
		s = strings.ReplaceAll(s, v, MarkName)
	}
	for _, h := range r.Home {
		if len(h) > 1 {
			s = strings.ReplaceAll(s, h, "~")
		}
	}
	s = reQuoted.ReplaceAllStringFunc(s, func(q string) string {
		r := []rune(q)
		return string(r[0]) + MarkText + string(r[len(r)-1])
	})
	s = reBearer.ReplaceAllString(s, "${1}${2}"+MarkSecret)
	s = reKeyed.ReplaceAllString(s, "${1}${2}"+MarkSecret)
	// Las URL se apartan (solo esquema y servidor) para que las reglas de
	// rutas no las toquen, y se devuelven al final.
	var urls []string
	s = reURL.ReplaceAllStringFunc(s, func(u string) string {
		m := reURL.FindStringSubmatch(u)
		host := m[2]
		if at := strings.LastIndexByte(host, '@'); at >= 0 {
			host = host[at+1:] // usuario:clave@servidor
		}
		if m[3] != "" && m[3] != "/" {
			host += "/…"
		}
		urls = append(urls, m[1]+host)
		return "\x00" + string(rune('A'+len(urls)-1)) + "\x00"
	})
	s = reEmail.ReplaceAllString(s, MarkEmail)
	// Las rutas antes que las cadenas largas: una ruta larga parecería una
	// llave y dejaría el nombre del archivo a la vista.
	s = rePath.ReplaceAllString(s, MarkPath)
	s = reTokens.ReplaceAllString(s, MarkSecret)
	if u := r.User; len(u) >= 3 {
		s = replaceFold(s, u, MarkUser)
	}
	for i, u := range urls {
		s = strings.Replace(s, "\x00"+string(rune('A'+i))+"\x00", u, 1)
	}
	return s
}

func (r Redactor) secrets() []string { return longFirst(r.Secrets, 4) }

// longFirst devuelve los valores de al menos min bytes, los más largos
// primero (por si uno contiene a otro). Un valor muy corto (p. ej. "1")
// borraría letras sueltas del texto.
func longFirst(vals []string, min int) []string {
	var out []string
	for _, v := range vals {
		if len(strings.TrimSpace(v)) >= min {
			out = append(out, v)
		}
	}
	// Los más largos primero, por si uno contiene a otro.
	slices.SortFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// replaceFold reemplaza old sin distinguir mayúsculas.
func replaceFold(s, old, new string) string {
	lower, lold := strings.ToLower(s), strings.ToLower(old)
	if len(lower) != len(s) || !strings.Contains(lower, lold) {
		return s
	}
	var b strings.Builder
	for {
		i := strings.Index(lower, lold)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteString(new)
		s, lower = s[i+len(old):], lower[i+len(old):]
	}
}

// Límites de lo que se lee y se devuelve de cada registro.
const (
	tailBytes   = 256 << 10
	maxLines    = 20
	maxLineRune = 300
)

// reError reconoce las líneas que cuentan como error.
var reError = regexp.MustCompile(`(?i)error|fail|panic|fatal|refused|unavailable|denied|killed|timeout|timed out|cannot|can't|could not|unable|exited|stopped:|incompatible|invalid|lost`)

// Errors devuelve las últimas líneas de error del registro en path, limpias.
// Un registro que no existe no es un error: devuelve nil.
func Errors(path string, r Redactor) ([]string, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	start := max(info.Size()-tailBytes, 0)
	buf := make([]byte, info.Size()-start)
	if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
		return nil, err
	}
	if start > 0 {
		// La primera línea puede venir cortada.
		if i := bytes.IndexByte(buf, '\n'); i >= 0 {
			buf = buf[i+1:]
		}
	}
	var out []string
	for _, line := range strings.Split(string(buf), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !reError.MatchString(line) {
			continue
		}
		out = append(out, line)
	}
	if len(out) > maxLines {
		out = out[len(out)-maxLines:]
	}
	for i, line := range out {
		line = r.Line(line)
		if rs := []rune(line); len(rs) > maxLineRune {
			line = string(rs[:maxLineRune]) + "…"
		}
		out[i] = line
	}
	return out, nil
}

// HomeVariants devuelve las carpetas personales dadas y sus rutas resueltas
// (en macOS /Users/x suele ser la misma, pero /var → /private/var y
// similares no), sin repetir.
func HomeVariants(homes ...string) []string {
	var out []string
	add := func(p string) {
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	for _, home := range homes {
		if home == "" || home == "-" {
			continue
		}
		add(filepath.Clean(home))
		if real, err := filepath.EvalSymlinks(home); err == nil {
			add(real)
		}
	}
	// Las más largas primero: /private/Users/x antes que /Users/x.
	slices.SortFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}
