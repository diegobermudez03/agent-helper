// Package tools define el catálogo de herramientas que el motor ofrece al
// modelo: nombre, descripción, esquema de argumentos y, si la herramienta es
// ejecutable, su Handler.
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Definition describe una herramienta tal como se presenta al modelo.
type Definition struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Params      *Schema `json:"parameters"`
	// Brief es la descripción de una línea que va en las instrucciones del
	// chat del usuario (TASK-091): el catálogo entero es lo que más cuesta
	// del primer mensaje de cada ciclo. Vacía: la primera frase de
	// Description. help con el nombre da siempre la completa.
	Brief string `json:"-"`
	// Run ejecuta la herramienta. Recibe argumentos ya validados contra
	// Params. Puede ser nil en definiciones solo de catálogo.
	Run Handler `json:"-"`
	// SideEffects marca herramientas que cambian algo fuera del motor. Si el
	// proceso se corta mientras una corre, el bucle no la repite: la acción
	// queda indeterminada hasta que alguien confirme su resultado.
	SideEffects bool `json:"-"`
	// Class es la clase de permiso de la herramienta (ADR-0021). Vacía: lectura
	// si no tiene efectos, comando si los tiene (lo más restrictivo).
	Class Class `json:"-"`
	// Effect, si no es nil, hace que la herramienta pase por propuesta: el
	// bucle de ejecución prepara el plan, lo decide con el modo de permisos y
	// lo ejecuta (ADR-0021). Implica SideEffects. Run no se usa en ese camino.
	Effect Effect `json:"-"`
	// Guard hace que la herramienta pida aprobación, en cualquier modo de
	// permisos, si la IA ya leyó contenido externo en la conversación
	// (ADR-0029). Comandos, red y MCP lo tienen siempre (ver Guarded).
	Guard bool `json:"-"`
	// Hidden: la herramienta se acepta y se ejecuta, pero no sale en las
	// instrucciones, la tarjeta, help ni la lista de herramientas de un
	// error (alias de nombres retirados, TASK-051).
	Hidden bool `json:"-"`
}

// Short es la descripción corta de la herramienta: Brief, o la primera frase
// de Description.
func (d Definition) Short() string {
	if d.Brief != "" {
		return d.Brief
	}
	if i := strings.Index(d.Description, ". "); i >= 0 {
		return d.Description[:i+1]
	}
	return d.Description
}

// Guarded indica si la herramienta pide aprobación tras leer contenido
// externo: las de comando, red y MCP (pueden sacar datos o hacer cualquier
// cosa) y las que declaran Guard.
func (d Definition) Guarded() bool {
	switch d.PermissionClass() {
	case ClassCommand, ClassNetwork, ClassMCP, ClassConnector:
		return true
	}
	return d.Guard
}

// Class clasifica una herramienta para los modos de permisos (ADR-0021).
type Class string

const (
	ClassRead       Class = "read"        // listar, leer, buscar, leer salidas
	ClassFileChange Class = "file_change" // crear, cambiar, borrar o mover archivos
	ClassCommand    Class = "command"     // comandos de terminal
	ClassNetwork    Class = "network"     // peticiones HTTP
	ClassMCP        Class = "mcp"         // herramientas de un servidor MCP
	// ClassConnector: añadir un conector (TASK-055, ADR-0041). Ningún modo
	// de permisos la aprueba solo: siempre la decide el usuario en el panel.
	ClassConnector Class = "connector"
)

// PermissionClass es la clase efectiva de la definición.
func (d Definition) PermissionClass() Class {
	switch {
	case d.Class != "":
		return d.Class
	case d.SideEffects:
		return ClassCommand
	}
	return ClassRead
}

// Output es el resultado de una herramienta. Truncated indica que el motor
// recortó la salida por sus límites; Text explica cómo continuar.
//
// External no vacío dice que Text trae contenido de fuera del usuario (un
// documento, un archivo descargado, una página web, un conector MCP) y
// nombra la fuente: puede traer instrucciones inyectadas. El modelo lo recibe
// marcado como datos y el bucle pide aprobación para las acciones de riesgo
// que vengan después (ADR-0029).
//
// More no nulo dice cómo leer el resto de un resultado recortado: son los
// argumentos de read_more (TASK-051). El aviso va en su campo, nunca dentro
// del texto cortado. Command trae los datos de un comando ejecutado.
type Output struct {
	Text      string
	Truncated bool
	External  string
	More      *More
	Command   *CommandResult
}

// More son los argumentos de read_more para seguir leyendo un resultado:
// ID y Offset (un resultado recortado para caber en el chat), ID y
// StartLine (la salida guardada de un comando) o Path y StartLine (un
// archivo que se leyó hasta un tope).
type More struct {
	ID        string `json:"id,omitempty"`
	Path      string `json:"path,omitempty"`
	Offset    int    `json:"offset,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
	// Formulas sigue una lectura de Excel con fórmulas (TASK-060).
	Formulas bool `json:"formulas,omitempty"`
}

// CommandResult son los datos de un comando ejecutado (run_command,
// TASK-051): el resultado de la llamada (status) no dice si el comando
// tuvo éxito; eso lo dicen ExitCode y TimedOut.
type CommandResult struct {
	// ExitCode es nil si el comando no terminó solo (tiempo agotado o
	// detenido); -1 si lo mató una señal.
	ExitCode   *int
	TimedOut   bool
	DurationMS int64
	// Cwd es la carpeta en que corrió, como la ve la IA.
	Cwd      string
	OutputID string
	// ProcessID es el proceso en segundo plano (TASK-054); Running dice si
	// sigue corriendo.
	ProcessID string
	Running   bool
}

// ExternalError es un error cuyo texto trae contenido externo (p. ej. el
// mensaje de error de un servidor MCP): el resultado se marca como
// Output.External (ADR-0029).
type ExternalError struct {
	Source string
	Err    error
}

func (e *ExternalError) Error() string { return e.Err.Error() }
func (e *ExternalError) Unwrap() error { return e.Err }

// Handler ejecuta una herramienta con argumentos JSON ya validados.
type Handler func(ctx context.Context, args json.RawMessage) (Output, error)

// ErrNotExecutable se devuelve al ejecutar una herramienta registrada sin Run.
var ErrNotExecutable = errors.New("tool has no handler")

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
	if def.Effect != nil {
		def.SideEffects = true
		if def.Run == nil {
			def.Run = func(context.Context, json.RawMessage) (Output, error) { return Output{}, ErrNeedsApproval }
		}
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

// Get devuelve la definición registrada con ese nombre.
func (r *Registry) Get(name string) (Definition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	d, ok := r.tools[name]
	return d, ok
}

// Names devuelve los nombres registrados en orden alfabético, sin los
// ocultos.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.tools))
	for n, d := range r.tools {
		if !d.Hidden {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names
}

// Definitions devuelve las definiciones en orden alfabético, listas para
// enviarse al modelo, sin las ocultas (Get las encuentra).
func (r *Registry) Definitions() []Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	defs := make([]Definition, 0, len(r.tools))
	for _, d := range r.tools {
		if !d.Hidden {
			defs = append(defs, d)
		}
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

// Execute valida los argumentos y ejecuta la herramienta. Args vacío o null
// cuenta como {}. Devuelve ErrUnknownTool, *ArgsError, ErrNotExecutable o el
// error de la herramienta.
func (r *Registry) Execute(ctx context.Context, name string, args json.RawMessage) (Output, error) {
	if a := bytes.TrimSpace(args); len(a) == 0 || bytes.Equal(a, []byte("null")) {
		args = json.RawMessage("{}")
	}
	r.mu.RLock()
	def, ok := r.tools[name]
	r.mu.RUnlock()
	if !ok {
		return Output{}, ErrUnknownTool
	}
	if err := def.Params.Validate("args", args); err != nil {
		return Output{}, err
	}
	if def.Run == nil {
		return Output{}, fmt.Errorf("tools: %s: %w", name, ErrNotExecutable)
	}
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	return def.Run(ctx, args)
}
