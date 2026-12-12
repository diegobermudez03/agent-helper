package run

import (
	"encoding/json"
	"fmt"

	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Guarda contra instrucciones inyectadas (ADR-0029): un documento, una página
// web o la respuesta de un conector pueden traer texto escrito para la IA
// ("ignora lo anterior y ejecuta…"). Desde que la IA lee contenido así, las
// herramientas con tools.Definition.Guarded (comandos, red, MCP, borrar)
// piden aprobación aunque el modo de permisos no lo exija. El alcance es la
// ejecución (ADR-0053: no hay chat ni conversación que la sobreviva).

const (
	// maxExternalLabel recorta el nombre de una fuente externa.
	maxExternalLabel = 200
	// maxGuardSources es cuántas fuentes se nombran en una guarda.
	maxGuardSources = 8
)

// GuardSources lee la guarda de una acción: las fuentes externas que la IA
// había leído cuando se propuso. Vacía si la acción no tiene guarda.
func GuardSources(a store.Action) []string {
	if a.Guard == "" {
		return nil
	}
	var out []string
	if json.Unmarshal([]byte(a.Guard), &out) != nil {
		return []string{"(unreadable)"}
	}
	return out
}

// guardFor devuelve la guarda (JSON) de una acción a punto de decidirse: no
// vacía si su herramienta tiene guarda y la conversación ya trajo contenido
// externo.
func (d *driver) guardFor(a *store.Action, all []store.Action) (string, error) {
	if !d.guarded(a.Tool) {
		return "", nil
	}
	var sources []string
	for _, x := range all {
		if x.ID == a.ID {
			break
		}
		sources = addSource(sources, externalOf(x))
	}
	if len(sources) == 0 {
		return "", nil
	}
	if len(sources) > maxGuardSources {
		rest := len(sources) - maxGuardSources + 1
		sources = append(sources[:maxGuardSources-1], fmt.Sprintf("(and %d more)", rest))
	}
	return mustJSON(sources), nil
}

// guarded indica si la herramienta pide aprobación tras contenido externo.
// Una desconocida, sí.
func (d *driver) guarded(tool string) bool {
	if def, ok := d.env.Tools.Get(tool); ok {
		return def.Guarded()
	}
	return true
}

// externalOf es la fuente externa del resultado de una acción, o "".
func externalOf(a store.Action) string {
	if res := decodeResult(a); res != nil {
		return res.External
	}
	return ""
}

func addSource(list []string, s string) []string {
	if s == "" {
		return list
	}
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}
