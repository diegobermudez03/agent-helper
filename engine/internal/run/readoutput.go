package run

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// ReadMoreTool lee el resto de cualquier resultado recortado (TASK-051): la
// IA le pasa el campo "more" del resultado tal cual. Reemplaza a read_output
// y read_command_output, que quedan como alias ocultos.
const ReadMoreTool = "read_more"

// ReadOutputTool es el alias oculto de read_more para un resultado
// recortado para caber en un mensaje del chat web (protocolo v2).
const ReadOutputTool = "read_output"

// Topes de la lectura de un resultado guardado.
const (
	defaultReadOutputBytes = 32 << 10
	maxReadOutputBytes     = 64 << 10
)

type readMoreArgs struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	Offset    int    `json:"offset"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Length    int    `json:"length"`
	Formulas  bool   `json:"formulas"`
}

// readMoreDef es read_more para una ejecución: según lo que traiga "more",
// lee un resultado de sus acciones (id y offset), una salida guardada de un
// comando (id y start_line) o sigue un archivo (path y start_line) con
// read_files. Las dos últimas pasan por las herramientas del registro, con
// sus límites.
func (r *Runner) readMoreDef(runID string, reg *tools.Registry) tools.Definition {
	return tools.Definition{
		Name:        ReadMoreTool,
		Brief:       `Read the rest of a cut result: pass its "more" field as the arguments.`,
		Description: `Read the rest of a cut result: pass its "more" field as the arguments, e.g. {"id":"…","offset":12000}, {"id":"…","start_line":41} or {"path":"notes.md","start_line":251}.`,
		Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
			"id":         {Type: "string", Description: "id from the more field (a result or a command output).", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(64)},
			"path":       {Type: "string", Description: "path from the more field (a file read that stopped early).", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(4096)},
			"offset":     {Type: "integer", Description: "Byte offset to continue from.", Minimum: tools.Ptr(0.0)},
			"start_line": {Type: "integer", Description: "Line to continue from.", Minimum: tools.Ptr(1.0)},
			"end_line":   {Type: "integer", Description: "Last line to return, inclusive (with start_line).", Minimum: tools.Ptr(1.0)},
			"formulas":   {Type: "boolean", Description: "formulas from the more field (an Excel read that showed formulas)."},
			"length":     {Type: "integer", Description: "Bytes to return (with offset). Default: what fits in one message.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(maxReadOutputBytes))},
		}},
		Run: tools.Typed(func(ctx context.Context, a readMoreArgs) (tools.Output, error) {
			switch {
			case a.ID != "" && a.Path != "":
				return tools.Output{}, fmt.Errorf(`pass either id or path, as in the "more" field`)
			case a.Path != "":
				f := map[string]any{"path": a.Path}
				if a.StartLine > 0 {
					f["start_line"] = a.StartLine
				}
				if a.EndLine > 0 {
					f["end_line"] = a.EndLine
				}
				if a.Formulas {
					f["formulas"] = true
				}
				return reg.Execute(ctx, "read_files", rawJSON(map[string]any{"files": []any{f}}))
			case a.ID == "":
				return tools.Output{}, fmt.Errorf(`id or path is required: copy the "more" field of the cut result`)
			case command.IsOutputID(a.ID):
				if !reg.Has(command.ReadTool) {
					return tools.Output{}, fmt.Errorf("command outputs cannot be read in this task")
				}
				return reg.Execute(ctx, command.ReadTool, rawJSON(command.ReadOutputArgs{OutputID: a.ID, StartLine: a.StartLine, EndLine: a.EndLine}))
			}
			return r.readOutput(ctx, runID, readOutputArgs{ActionID: a.ID, Offset: a.Offset, Length: a.Length})
		}),
	}
}

func rawJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // solo tipos propios
	}
	return b
}

type readOutputArgs struct {
	ActionID string `json:"action_id"`
	Offset   int    `json:"offset"`
	Length   int    `json:"length"`
}

// readOutputDef es el alias oculto read_output: solo lee resultados de las
// acciones de la ejecución, ya guardados (no repite la herramienta).
func (r *Runner) readOutputDef(runID string) tools.Definition {
	return tools.Definition{
		Name:        ReadOutputTool,
		Hidden:      true,
		Description: "Read more of a tool result that was cut to fit the chat.",
		Params: &tools.Schema{Type: "object", Required: []string{"action_id"}, Properties: map[string]*tools.Schema{
			"action_id": {Type: "string", Description: "action_id of the cut result.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(64)},
			"offset":    {Type: "integer", Description: "Byte offset to start from. Default 0.", Minimum: tools.Ptr(0.0)},
			"length":    {Type: "integer", Description: "Bytes to return. Default: what fits in one message.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(maxReadOutputBytes))},
		}},
		Run: tools.Typed(func(ctx context.Context, a readOutputArgs) (tools.Output, error) {
			return r.readOutput(ctx, runID, a)
		}),
	}
}

// readOutput devuelve un trozo de un resultado guardado. Si queda más, More
// dice dónde seguir; en el último trozo, More es el del resultado original
// (p. ej. las líneas omitidas de la salida de un comando).
func (r *Runner) readOutput(ctx context.Context, runID string, a readOutputArgs) (tools.Output, error) {
	id := strings.TrimSpace(a.ActionID)
	act, err := r.cfg.Store.GetAction(ctx, id)
	if err != nil || act.RunID != runID {
		return tools.Output{}, fmt.Errorf("no result %q in this task", a.ActionID)
	}
	res := decodeResult(act)
	if res == nil {
		return tools.Output{}, fmt.Errorf("action %s has no result yet", id)
	}
	text := res.Output
	if text == "" {
		text = res.Error
	}
	if a.Offset > len(text) {
		return tools.Output{}, fmt.Errorf("offset %d is past the end of the result (%d bytes)", a.Offset, len(text))
	}
	start := a.Offset
	for start > 0 && start < len(text) && !utf8.RuneStart(text[start]) {
		start--
	}
	length := a.Length
	if length <= 0 {
		length = defaultReadOutputBytes
		// Con tope de mensaje, la parte pedida debe caber en uno (con margen
		// para el escape de JSON y el resto del mensaje).
		if run, err := r.cfg.Store.GetRun(ctx, runID); err == nil && run.MaxMessageBytes > 0 {
			length = min(length, run.MaxMessageBytes/2)
		}
	}
	end := min(len(text), start+min(length, maxReadOutputBytes))
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	out := tools.Output{Text: text[start:end], External: res.External}
	if end < len(text) {
		out.Truncated, out.More = true, &tools.More{ID: id, Offset: end}
		return out, nil
	}
	out.More = res.More
	out.Truncated = res.More != nil
	return out, nil
}
