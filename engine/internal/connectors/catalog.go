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
}

//go:embed catalog.json
var catalogJSON []byte

var (
	builtinOnce sync.Once
	builtin     []Entry
)

// Builtin es el catálogo revisado que trae el motor. Ninguno viene
// activado: el usuario lo añade desde el panel o aprueba la propuesta de la
// IA.
func Builtin() []Entry {
	builtinOnce.Do(func() {
		if err := json.Unmarshal(catalogJSON, &builtin); err != nil {
			panic("connectors: catalog.json: " + err.Error())
		}
	})
	return append([]Entry(nil), builtin...)
}

// fold pasa a minúsculas y quita tildes, para comparar búsquedas.
func fold(s string) string {
	return accents.Replace(strings.ToLower(s))
}

var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n", "à", "a", "è", "e", "ò", "o", "ç", "c")

// matchScore puntúa una entrada del catálogo para la búsqueda: el nombre o
// el título valen más que la descripción. 0 = no coincide.
func matchScore(e Entry, query string) int {
	words := strings.Fields(fold(query))
	if len(words) == 0 {
		return 0
	}
	name, title := fold(e.Name), fold(e.Title)
	text := fold(e.Publisher + " " + e.Summary + " " + e.Keywords)
	score := 0
	for _, w := range words {
		switch {
		case name == w || title == w:
			score += 10
		case strings.Contains(name, w) || strings.Contains(title, w):
			score += 5
		case strings.Contains(text, w):
			score++
		}
	}
	return score
}
