package run

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// HelpTool devuelve el catálogo de herramientas bajo demanda (TASK-050): la
// tarjeta del protocolo que lleva cada mensaje del motor solo nombra las
// herramientas, y el primer mensaje de la conversación, con el catálogo
// completo, puede haber quedado fuera del contexto del chat.
const HelpTool = "help"

type helpArgs struct {
	Tool string `json:"tool"`
}

// helpDef es help sobre el registro de la ejecución (incluidas las
// herramientas que se registren después, como read_output).
func helpDef(reg *tools.Registry) tools.Definition {
	return tools.Definition{
		Name:        HelpTool,
		Description: "Show the tools: without arguments, every tool with its arguments; with tool, that tool's full description and arguments.",
		Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
			"tool": {Type: "string", Description: "Name of one tool. Default: list them all.", MaxLength: tools.Ptr(64)},
		}},
		Run: tools.Typed(func(_ context.Context, a helpArgs) (tools.Output, error) {
			return tools.Output{Text: helpText(reg, strings.TrimSpace(a.Tool))}, nil
		}),
	}
}

func helpText(reg *tools.Registry, name string) string {
	defs := reg.Definitions()
	var b strings.Builder
	if name == "" {
		b.WriteString("Tools (args; * = required). help {\"tool\":\"<name>\"} explains one.\n")
		for _, d := range defs {
			fmt.Fprintf(&b, "- %s %s: %s\n", d.Name, d.Params.Signature(), firstSentence(d.Description))
		}
		return b.String()
	}
	d, ok := reg.Get(name)
	if !ok {
		names := make([]string, len(defs))
		for i, x := range defs {
			names[i] = x.Name
		}
		return fmt.Sprintf("There is no tool %q. Tools: %s.\n", name, strings.Join(names, ", "))
	}
	fmt.Fprintf(&b, "%s %s\n%s\nArguments:\n", d.Name, d.Params.Signature(), d.Description)
	writeParams(&b, d.Params, "")
	return b.String()
}

// writeParams describe cada argumento (y los de los objetos anidados).
func writeParams(b *strings.Builder, s *tools.Schema, indent string) {
	if s == nil || len(s.Properties) == 0 {
		if indent == "" {
			b.WriteString("(none)\n")
		}
		return
	}
	names := make([]string, 0, len(s.Properties))
	for n := range s.Properties {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		p := s.Properties[n]
		req := ""
		if slices.Contains(s.Required, n) {
			req = ", required"
		}
		fmt.Fprintf(b, "%s- %s (%s%s)", indent, n, p.Signature(), req)
		if p.Description != "" {
			b.WriteString(": " + p.Description)
		}
		b.WriteString("\n")
		switch {
		case p.Type == "object":
			writeParams(b, p, indent+"  ")
		case p.Type == "array" && p.Items != nil && p.Items.Type == "object":
			writeParams(b, p.Items, indent+"  ")
		}
	}
}

// firstSentence es la primera frase de una descripción.
func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i >= 0 {
		return s[:i+1]
	}
	return s
}
