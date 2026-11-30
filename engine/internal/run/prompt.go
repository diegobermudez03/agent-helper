package run

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// SystemPrompt enseña el contrato y las herramientas. Está en inglés porque
// los modelos locales lo siguen mejor. Los adaptadores con function calling
// nativo pueden enviar las herramientas por su canal y usar solo el texto.
func SystemPrompt(defs []tools.Definition) string {
	var b strings.Builder
	b.WriteString(`You are a careful coding agent working inside the user's local project. You act only through tools: the engine runs them and returns the results.

Reply with exactly one JSON object and nothing else, in one of two forms:
{"type":"tool_calls","calls":[{"tool":"<name>","args":{...}}]}
{"type":"final","text":"<answer for the user>"}

Rules:
- Use "tool_calls" to act (`)
	fmt.Fprintf(&b, "at most %d calls per reply; they run in order). ", protocol.MaxCallsPerTurn)
	b.WriteString(`Use "final" when the task is done or you cannot continue, and say what you changed.
- Paths are relative to the project root. Read a file before patching it and copy old_text exactly.
- Every write is reviewed by the user before it happens. If a patch is rejected, do not repeat it unchanged.
- Results can be truncated; follow the hint in the result to read the rest.

Tools:
`)
	for _, d := range defs {
		params, err := json.Marshal(d.Params)
		if err != nil {
			params = []byte("{}")
		}
		fmt.Fprintf(&b, "- %s: %s\n  parameters: %s\n", d.Name, d.Description, params)
	}
	return b.String()
}

// NativeSystemPrompt es el prompt para modelos con function calling nativo:
// las herramientas viajan por el canal del modelo, así que solo se explican
// las reglas de trabajo.
func NativeSystemPrompt() string {
	return fmt.Sprintf(`You are a careful coding agent working inside the user's local project. You act only through the provided tools: the engine runs them and returns the results.

Rules:
- Call at most %d tools per reply; they run in order. When the task is done or you cannot continue, reply with a plain-text answer (no tool call) saying what you changed.
- Paths are relative to the project root. Read a file before patching it and copy old_text exactly.
- Every write is reviewed by the user before it happens. If a patch is rejected, do not repeat it unchanged.
- Results can be truncated; follow the hint in the result to read the rest.
`, protocol.MaxCallsPerTurn)
}
