// Package tools define el catálogo de herramientas que el motor ofrece al
// modelo: nombre, descripción y esquema de argumentos. La ejecución de cada
// herramienta llega en tareas posteriores.
package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"
)

// Definition describe una herramienta tal como se presenta al modelo.
type Definition struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Params      *Schema `json:"parameters"`
}

// ErrUnknownTool se devuelve al validar argumentos de una herramienta no registrada.
var ErrUnknownTool = errors.New("unknown tool")

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Registry guarda las definiciones registradas. Es seguro para uso concurrente.
type Registry struct {
	mu    sync.RWMutex
	tools map[string]Definition
}

// NewRegistry crea un registro vacío.
func NewRegistry() *Registry {
	return &Registry{tools: map[string]Definition{}}
}

// Register añade una herramienta. Falla si el nombre es inválido o está
// repetido, o si el esquema de argumentos no es un objeto bien formado.
func (r *Registry) Register(def Definition) error {
	if !namePattern.MatchString(def.Name) {
		return fmt.Errorf("tools: invalid name %q", def.Name)
	}
	if def.Params == nil || def.Params.Type != "object" {
		return fmt.Errorf("tools: %s: parameters must be an object schema", def.Name)
	}
	if err := def.Params.check("args"); err != nil {
		return fmt.Errorf("tools: %s: %w", def.Name, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tools[def.Name]; ok {
		return fmt.Errorf("tools: %s already registered", def.Name)
	}
	r.tools[def.Name] = def
	return nil
}

// Has indica si la herramienta está registrada.
func (r *Registry) Has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.tools[name]
	return ok
}

// Names devuelve los nombres registrados en orden alfabético.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.tools))
	for n := range r.tools {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// Definitions devuelve las definiciones en orden alfabético, listas para
// enviarse al modelo.
func (r *Registry) Definitions() []Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	defs := make([]Definition, 0, len(r.tools))
	for _, d := range r.tools {
		defs = append(defs, d)
	}
	slices.SortFunc(defs, func(a, b Definition) int {
		switch {
		case a.Name < b.Name:
			return -1
		case a.Name > b.Name:
			return 1
		}
		return 0
	})
	return defs
}

// ValidateArgs comprueba los argumentos de una llamada contra el esquema de la
// herramienta. Devuelve ErrUnknownTool o un *ArgsError.
func (r *Registry) ValidateArgs(name string, args json.RawMessage) error {
	r.mu.RLock()
	def, ok := r.tools[name]
	r.mu.RUnlock()
	if !ok {
		return ErrUnknownTool
	}
	return def.Params.Validate("args", args)
}
