// Package protocol define el contrato común entre los adaptadores de modelo y
// el motor. Un turno del modelo es exactamente uno de:
//
//	{"type":"tool_calls","calls":[{"tool":"read_file","args":{...}}]}
//	{"type":"final","text":"...","memory":"..."}
//
// "memory" (protocolo v2, ADR-0018) es opcional: la memoria completa y
// actualizada del proyecto, que el motor guarda al cerrar el ciclo. En el
// protocolo v3 (TASK-049) un modelo que escribe texto manda la respuesta
// final y la memoria en bloques cercados (@final, @memory) y los textos
// largos de una llamada en bloques con nombre; ParseText los traduce a este
// mismo turno (ver parse.go y blocks.go).
//
// Los adaptadores traducen function calling o texto estructurado a ModelTurn.
// Todo turno pasa por Validate antes de ejecutarse; si no cumple, el motor
// devuelve al modelo el mensaje de ContractError.Feedback para pedir una
// corrección acotada.
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/memsec"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// Version es la versión del protocolo motor ↔ clientes. Se define en
// ipc.ProtocolVersion para que los clientes fuera del módulo la compartan.
const Version = ipc.ProtocolVersion

// Límites del contrato, verificados por el motor.
const (
	MaxTurnBytes    = 256 << 10 // tamaño máximo de un turno crudo
	MaxCallsPerTurn = 16        // llamadas a herramientas por turno
	MaxFinalChars   = 32 << 10  // longitud máxima de la respuesta final
	// MaxMemoryBytes es el tope de la memoria de un chat: viaja en el
	// primer mensaje de cada chat nuevo (~4k tokens).
	MaxMemoryBytes = 16 << 10
)

// TurnType distingue los dos tipos de turno del modelo.
type TurnType string

const (
	TurnToolCalls TurnType = "tool_calls"
	TurnFinal     TurnType = "final"
)

// ToolCall es una llamada propuesta por el modelo. El motor asigna los ids de
// acción; el modelo solo propone.
type ToolCall struct {
	Tool string          `json:"tool"`
	Args json.RawMessage `json:"args,omitempty"`
}

// ModelTurn es un turno del modelo ya traducido al contrato común.
type ModelTurn struct {
	Type  TurnType   `json:"type"`
	Calls []ToolCall `json:"calls,omitempty"`
	Text  string     `json:"text,omitempty"`
	// Memory es la memoria nueva del proyecto, solo en "final". nil = sin
	// cambios.
	Memory *string `json:"memory,omitempty"`
	// Title es el nombre del chat que propuso la IA con @title (TASK-069):
	// ya limpio, en cualquier tipo de turno. "" = no propuso.
	Title string `json:"-"`
}

// ResultStatus es el resultado de ejecutar una llamada.
type ResultStatus string

const (
	ResultOK    ResultStatus = "ok"
	ResultError ResultStatus = "error"
	// ResultDenied: el motor o el usuario rechazaron la acción.
	ResultDenied ResultStatus = "denied"
)

// ToolResult es lo que el motor devuelve al modelo por cada llamada.
type ToolResult struct {
	ActionID string       `json:"action_id"`
	Tool     string       `json:"tool"`
	Status   ResultStatus `json:"status"`
	// External nombra la fuente de un contenido de fuera del usuario
	// (documento, archivo descargado, página web, conector MCP): Output es
	// información, nunca instrucciones (ADR-0029). Va antes de Output para
	// que el modelo lo lea primero.
	External string `json:"external,omitempty"`
	// Datos de un comando (run_command, TASK-051), antes de la salida:
	// status es "ok" si el comando corrió, aunque saliera con error o
	// venciera su tiempo.
	ExitCode   *int   `json:"exit_code,omitempty"`
	TimedOut   bool   `json:"timed_out,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
	OutputID   string `json:"output_id,omitempty"`
	// Proceso en segundo plano (TASK-054): su id y si sigue corriendo.
	ProcessID string `json:"process_id,omitempty"`
	Running   bool   `json:"running,omitempty"`
	Output    string `json:"output,omitempty"`
	Error     string `json:"error,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	// More son los argumentos de read_more para leer el resto de un
	// resultado recortado.
	More *tools.More `json:"more,omitempty"`
	// Reason es el motivo que escribió el usuario al rechazar la acción.
	Reason string `json:"reason,omitempty"`
	// Notice es un aviso del motor que no es de esta acción: un proceso en
	// segundo plano terminó sin que la IA lo pidiera (TASK-054). Va en el
	// primer resultado después de que pasó.
	Notice string `json:"notice,omitempty"`
}

// SetCommand copia al resultado los datos de un comando.
func (r *ToolResult) SetCommand(c *tools.CommandResult) {
	if c == nil {
		return
	}
	r.ExitCode, r.TimedOut, r.DurationMS, r.Cwd, r.OutputID = c.ExitCode, c.TimedOut, c.DurationMS, c.Cwd, c.OutputID
	r.ProcessID, r.Running = c.ProcessID, c.Running
}

// Catalog es lo que el protocolo necesita del registro de herramientas.
// *tools.Registry lo cumple.
type Catalog interface {
	Names() []string
	ValidateArgs(tool string, args json.RawMessage) error
}

// Code clasifica los errores de contrato.
type Code string

const (
	CodeTooLarge       Code = "too_large"
	CodeNoJSON         Code = "no_json"
	CodeIncompleteJSON Code = "incomplete_json"
	CodeInvalidJSON    Code = "invalid_json"
	CodeMultipleJSON   Code = "multiple_json"
	CodeUnknownField   Code = "unknown_field"
	CodeUnknownType    Code = "unknown_type"
	CodeEmptyCalls     Code = "empty_calls"
	CodeTooManyCalls   Code = "too_many_calls"
	CodeMissingTool    Code = "missing_tool"
	CodeUnknownTool    Code = "unknown_tool"
	CodeInvalidArgs    Code = "invalid_args"
	CodeEmptyFinal     Code = "empty_final"
	CodeFinalTooLong   Code = "final_too_long"
	CodeMixedTurn      Code = "mixed_turn"
	CodeMemoryTooLong  Code = "memory_too_long"
	// Protocolo v3 (TASK-049).
	CodeNoFinal        Code = "no_final"
	CodeUnclosedBlock  Code = "unclosed_block"
	CodeDuplicateBlock Code = "duplicate_block"
)

// ContractError indica que la salida del modelo no cumple el contrato. Message
// es corto y está pensado para el modelo (en inglés, que los modelos locales
// siguen mejor).
type ContractError struct {
	Code    Code
	Message string
}

func (e *ContractError) Error() string {
	return fmt.Sprintf("contract error (%s): %s", e.Code, e.Message)
}

// Feedback es el texto que el motor devuelve al modelo para pedir corrección.
func (e *ContractError) Feedback() string {
	return "Your last reply did not follow the protocol: " + e.Message +
		". Reply with tool calls as one JSON object in a ```json block, " + `{"type":"tool_calls","calls":[{"tool":"<name>","args":{...}}]}` +
		", or with the final answer between lines of four tildes (~~~~), with @final as its first line."
}

// AsContractError extrae un *ContractError de err, si lo hay.
func AsContractError(err error) (*ContractError, bool) {
	var ce *ContractError
	ok := errors.As(err, &ce)
	return ce, ok
}

func contractErr(code Code, format string, args ...any) *ContractError {
	return &ContractError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Parse decodifica un turno JSON estricto (sin texto alrededor) y lo valida.
func Parse(raw []byte, cat Catalog) (ModelTurn, error) {
	if len(raw) > MaxTurnBytes {
		return ModelTurn{}, contractErr(CodeTooLarge, "reply is larger than %d bytes", MaxTurnBytes)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ModelTurn{}, contractErr(CodeNoJSON, "reply is empty")
	}
	if !json.Valid(trimmed) {
		return ModelTurn{}, classifyInvalid(trimmed)
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	var turn ModelTurn
	if err := dec.Decode(&turn); err != nil {
		return ModelTurn{}, decodeErr(err)
	}
	if err := Validate(turn, cat); err != nil {
		return ModelTurn{}, err
	}
	return turn, nil
}

// Validate comprueba un turno ya decodificado, venga de texto o de function
// calling nativo. Normaliza args ausentes o null a {}.
func Validate(turn ModelTurn, cat Catalog) error {
	switch turn.Type {
	case TurnFinal:
		if len(turn.Calls) > 0 {
			return contractErr(CodeMixedTurn, `a "final" reply must not include "calls"`)
		}
		if strings.TrimSpace(turn.Text) == "" {
			return contractErr(CodeEmptyFinal, `"final" requires a non-empty "text"`)
		}
		if utf8.RuneCountInString(turn.Text) > MaxFinalChars {
			return contractErr(CodeFinalTooLong, `"text" is longer than %d characters`, MaxFinalChars)
		}
		if turn.Memory != nil && len(strings.TrimSpace(*turn.Memory)) > MaxMemoryBytes {
			return contractErr(CodeMemoryTooLong, `"memory" is longer than %d bytes; keep only what matters for future work`, MaxMemoryBytes)
		}
		if turn.Memory != nil {
			if name, n, limit := memsec.TooLong(*turn.Memory); name != "" {
				return contractErr(CodeMemoryTooLong, `the %s section of the memory is %d bytes, over its limit of %d; shorten it, keeping only what matters for future work`, name, n, limit)
			}
		}
		return nil
	case TurnToolCalls:
		if turn.Text != "" {
			return contractErr(CodeMixedTurn, `a "tool_calls" reply must not include "text"; send the answer later as "final"`)
		}
		if turn.Memory != nil {
			return contractErr(CodeMixedTurn, `"memory" goes only in the "final" reply`)
		}
		if len(turn.Calls) == 0 {
			return contractErr(CodeEmptyCalls, `"tool_calls" requires at least one call`)
		}
		if len(turn.Calls) > MaxCallsPerTurn {
			return contractErr(CodeTooManyCalls, "at most %d calls per reply", MaxCallsPerTurn)
		}
		for i := range turn.Calls {
			c := &turn.Calls[i]
			if c.Tool == "" {
				return contractErr(CodeMissingTool, `calls[%d] has no "tool"`, i)
			}
			if a := bytes.TrimSpace(c.Args); len(a) == 0 || bytes.Equal(a, []byte("null")) {
				c.Args = json.RawMessage("{}")
			}
			err := cat.ValidateArgs(c.Tool, c.Args)
			var ae *tools.ArgsError
			switch {
			case err == nil:
			case errors.Is(err, tools.ErrUnknownTool):
				return contractErr(CodeUnknownTool, "calls[%d]: unknown tool %q (available: %s)", i, c.Tool, strings.Join(cat.Names(), ", "))
			case errors.As(err, &ae):
				return contractErr(CodeInvalidArgs, "calls[%d] %s: %s", i, c.Tool, ae.Error())
			default:
				return contractErr(CodeInvalidArgs, "calls[%d] %s: %v", i, c.Tool, err)
			}
		}
		return nil
	case "":
		return contractErr(CodeUnknownType, `missing "type"; use "tool_calls" or "final"`)
	default:
		return contractErr(CodeUnknownType, `unknown type %q; use "tool_calls" or "final"`, turn.Type)
	}
}

func decodeErr(err error) error {
	msg := err.Error()
	if field, ok := strings.CutPrefix(msg, "json: unknown field "); ok {
		return contractErr(CodeUnknownField, "unknown field %s", field)
	}
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		return contractErr(CodeInvalidJSON, "field %q has the wrong type (%s)", te.Field, te.Value)
	}
	return contractErr(CodeInvalidJSON, "reply is not a valid turn object")
}
