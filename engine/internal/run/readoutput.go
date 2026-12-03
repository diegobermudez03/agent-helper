package run

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// ReadOutputTool lee el resto de un resultado que se recortó para caber en un
// mensaje del chat web (protocolo v2).
const ReadOutputTool = "read_output"

// Topes de read_output.
const (
	defaultReadOutputBytes = 32 << 10
	maxReadOutputBytes     = 64 << 10
)

type readOutputArgs struct {
	ActionID string `json:"action_id"`
	Offset   int    `json:"offset"`
	Length   int    `json:"length"`
}

// readOutputDef es read_output para una ejecución: solo lee resultados de sus
// propias acciones, ya guardados (no repite la herramienta).
func (r *Runner) readOutputDef(runID string) tools.Definition {
	return tools.Definition{
		Name:        ReadOutputTool,
		Description: "Read more of a tool result that was cut to fit the chat. Use the action_id and offset given in the cut notice.",
		Params: &tools.Schema{Type: "object", Required: []string{"action_id"}, Properties: map[string]*tools.Schema{
			"action_id": {Type: "string", Description: "action_id of the cut result.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(64)},
			"offset":    {Type: "integer", Description: "Byte offset to start from (from the notice). Default 0.", Minimum: tools.Ptr(0.0)},
			"length":    {Type: "integer", Description: "Bytes to return. Default: what fits in one message.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(maxReadOutputBytes))},
		}},
		Run: tools.Typed(func(ctx context.Context, a readOutputArgs) (tools.Output, error) {
			return r.readOutput(ctx, runID, a)
		}),
	}
}

func (r *Runner) readOutput(ctx context.Context, runID string, a readOutputArgs) (tools.Output, error) {
	act, err := r.cfg.Store.GetAction(ctx, a.ActionID)
	if err != nil || act.RunID != runID {
		return tools.Output{}, fmt.Errorf("no result %q in this task", a.ActionID)
	}
	res := decodeResult(act)
	if res == nil {
		return tools.Output{}, fmt.Errorf("action %s has no result yet", a.ActionID)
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
	out := text[start:end]
	if end < len(text) {
		out += fmt.Sprintf("\n[bytes %d-%d of %d; continue with read_output {\"action_id\":\"%s\",\"offset\":%d}]", start, end, len(text), a.ActionID, end)
		return tools.Output{Text: out, Truncated: true, External: res.External}, nil
	}
	return tools.Output{Text: out, External: res.External}, nil
}
