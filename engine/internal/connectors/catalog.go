// Package connectors deja que la IA busque y proponga conectores MCP
// (TASK-055, ADR-0041): mcp_search busca en el catálogo revisado (que vive
// aquí y el panel muestra, ADR-0037) y en el registro oficial de MCP;
// mcp_propose prepara la configuración y la deja esperando al usuario. Nada
// se instala sin su aprobación en el panel: guardar el conector, iniciar
// sesión y probarlo lo hace el servicio (Installer) al aprobarse.
package connectors

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

// Entry es un conector del catálogo revisado. Los nombres JSON son los que
// usaba la extensión (ADR-0037).
type Entry struct {
	// Name es el nombre del conector en el motor (el que ve la IA).
	Name      string `json:"name"`
	Title     string `json:"title"`
	Publisher string `json:"publisher"`
	Summary   string `json:"summary"`
	// Sees dice qué datos puede ver la IA con el conector.
	Sees string `json:"sees"`
	Docs string `json:"docs,omitempty"`
	// Kind: remote o local.
	Kind      string   `json:"kind"`
	Transport string   `json:"transport,omitempty"`
	URL       string   `json:"url,omitempty"`
	Command   string   `json:"command,omitempty"`
	Args      []string `json:"args,omitempty"`
	// Needs: login (OAuth), none, token (una cabecera secreta: TokenHeader y
	// TokenHint), uv (Python incluido) o node (Node incluido).
	Needs       string `json:"needs"`
	TokenHeader string `json:"tokenHeader,omitempty"`
	TokenHint   string `json:"tokenHint,omitempty"`
	// Keywords ayudan a mcp_search (en inglés y español); no se muestran.
	Keywords string `json:"keywords,omitempty"`
	// I18n trae Summary, Sees y TokenHint en otros idiomas de la interfaz
	// (en, pt_BR, fr; ADR-0048). Los campos de arriba están en español.
	I18n map[string]Texts `json:"i18n,omitempty"`
}

// Texts son los textos de una entrada que ve la persona, en un idioma.
type Texts struct {
	Title     string `json:"title,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Sees      string `json:"sees,omitempty"`
	TokenHint string `json:"tokenHint,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// textsFor elige la traducción de lang: vacío es inglés (el respaldo de la
// interfaz) y es, el texto base.
func textsFor(m map[string]Texts, lang string) (Texts, bool) {
	if lang == "" {
		lang = "en"
	}
	t, ok := m[lang]
	return t, ok
}

func pick(base, tr string) string {
	if tr != "" {
		return tr
	}
	return base
}

// In devuelve la entrada con los textos para la persona en lang.
func (e Entry) In(lang string) Entry {
	if t, ok := textsFor(e.I18n, lang); ok {
		e.Title, e.Summary, e.Sees, e.TokenHint = pick(e.Title, t.Title), pick(e.Summary, t.Summary), pick(e.Sees, t.Sees), pick(e.TokenHint, t.TokenHint)
	}
	return e
}

// Unavailable es un servicio muy pedido que aún no se puede conectar desde
// Agent Helper (TASK-057): no tiene servidor oficial o su inicio de sesión
// exige algo que el motor no hace (crear una app, una licencia de empresa).
// Está en la lista para que mcp_search lo diga y la IA no lo prometa, y el
// panel lo muestre con el motivo.
type Unavailable struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	Publisher string `json:"publisher"`
	// Reason es el motivo para el panel (en español; I18n, en los demás
	// idiomas de la interfaz).
	Reason string `json:"reason"`
	// Note es el motivo para la IA (en inglés, como el resto del protocolo).
	Note     string           `json:"note"`
	Docs     string           `json:"docs,omitempty"`
	Keywords string           `json:"keywords,omitempty"`
	I18n     map[string]Texts `json:"i18n,omitempty"`
}

// In devuelve el servicio con el motivo para la persona en lang.
func (u Unavailable) In(lang string) Unavailable {
	if t, ok := textsFor(u.I18n, lang); ok {
		u.Reason = pick(u.Reason, t.Reason)
	}
	return u
}

//go:embed catalog.json
var catalogJSON []byte

//go:embed unavailable.json
var unavailableJSON []byte

var (
	builtinOnce sync.Once
	builtin     []Entry
	missing     []Unavailable
)

// Builtin es el catálogo revisado que trae el motor. Ninguno viene
// activado: el usuario lo añade desde el panel o aprueba la propuesta de la
// IA.
func Builtin() []Entry {
	builtinOnce.Do(func() {
		if err := json.Unmarshal(catalogJSON, &builtin); err != nil {
			panic("connectors: catalog.json: " + err.Error())
		}
		if err := json.Unmarshal(unavailableJSON, &missing); err != nil {
			panic("connectors: unavailable.json: " + err.Error())
		}
	})
	return append([]Entry(nil), builtin...)
}

// BuiltinUnavailable es la lista de servicios que aún no se pueden conectar.
func BuiltinUnavailable() []Unavailable {
	Builtin()
	return append([]Unavailable(nil), missing...)
}

// fold pasa a minúsculas y quita tildes, para comparar búsquedas.
func fold(s string) string {
	return accents.Replace(strings.ToLower(s))
}

var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n", "à", "a", "è", "e", "ò", "o", "ç", "c")

// matchScore puntúa una entrada del catálogo para la búsqueda: el nombre o
// el título valen más que la descripción. Las palabras de menos de tres
// letras no cuentan. 0 = no coincide.
func matchScore(e Entry, query string) int {
	return score(e.Name, e.Title, e.Publisher+" "+e.Summary+" "+e.Keywords, query)
}

// missingScore puntúa un servicio no disponible, como matchScore.
func missingScore(u Unavailable, query string) int {
	return score(u.Name, u.Title, u.Publisher+" "+u.Keywords, query)
}

func score(name, title, text, query string) int {
	words := strings.Fields(fold(query))
	if len(words) == 0 {
		return 0
	}
	name, title, text = fold(name), fold(title), fold(text)
	n := 0
	for _, w := range words {
		if len([]rune(w)) < 3 {
			continue // "de", "an", "la": coinciden con casi todo
		}
		switch {
		case name == w || title == w:
			n += 10
		case strings.Contains(name, w) || strings.Contains(title, w):
			n += 5
		case strings.Contains(text, w):
			n++
		}
	}
	return n
}
