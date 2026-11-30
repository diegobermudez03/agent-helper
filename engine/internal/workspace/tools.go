package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"math"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Register añade list_dir, search_files y read_file al registro. Las
// descripciones están en inglés porque las leen los modelos.
func (w *Workspace) Register(reg *tools.Registry) error {
	pathSchema := func(desc string) *tools.Schema {
		return &tools.Schema{Type: "string", Description: desc, MaxLength: tools.Ptr(MaxPathChars)}
	}
	defs := []tools.Definition{
		{
			Name:        "list_dir",
			Description: "List one directory (not recursive). Directories end with '/', symlinks with '@'. Paths are relative to the project root.",
			Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
				"path": pathSchema("Directory to list. Default: project root."),
			}},
			Run: handler(w.ListDir),
		},
		{
			Name:        "read_file",
			Description: "Read a text file as numbered lines. Returns at most 400 lines per call; when output is truncated it says which start_line to use next.",
			Params: &tools.Schema{Type: "object", Required: []string{"path"}, Properties: map[string]*tools.Schema{
				"path":       pathSchema("File to read, relative to the project root."),
				"start_line": {Type: "integer", Description: "First line to return (1-based). Default 1.", Minimum: tools.Ptr(1.0)},
				"end_line":   {Type: "integer", Description: "Last line to return, inclusive. Default: as many as the limits allow.", Minimum: tools.Ptr(1.0)},
			}},
			Run: handler(w.ReadFile),
		},
		{
			Name:        "search_files",
			Description: "Search file contents line by line under a path. Skips binary files, secrets, .git and node_modules. Returns path:line: snippet.",
			Params: &tools.Schema{Type: "object", Required: []string{"query"}, Properties: map[string]*tools.Schema{
				"query":          {Type: "string", Description: "Text to find.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(MaxQueryChars)},
				"path":           pathSchema("Directory or file to search. Default: project root."),
				"mode":           {Type: "string", Description: "literal (default) or regex (RE2 syntax).", Enum: []string{"literal", "regex"}},
				"case_sensitive": {Type: "boolean", Description: "Default false."},
				"glob":           {Type: "string", Description: "Only files whose name matches, e.g. *.go. With '/', matches the path from the root.", MaxLength: tools.Ptr(256)},
				"max_results":    {Type: "integer", Description: "Default 50.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxSearchResults))},
			}},
			Run: handler(w.SearchFiles),
		},
	}
	for _, d := range defs {
		if err := reg.Register(d); err != nil {
			return err
		}
	}
	return nil
}

// handler adapta una función tipada a tools.Handler. Los argumentos ya
// llegan validados contra el esquema.
func handler[A any](fn func(context.Context, A) (tools.Output, error)) tools.Handler {
	return func(ctx context.Context, raw json.RawMessage) (tools.Output, error) {
		var a A
		if err := json.Unmarshal(integralNumbers(raw), &a); err != nil {
			return tools.Output{}, errf(KindInvalid, "", "invalid arguments: %v", err)
		}
		return fn(ctx, a)
	}
}

// integralNumbers reescribe números como 37.0 o 1e2 a enteros (el esquema los
// acepta como integer, pero encoding/json no los decodifica en un int).
func integralNumbers(raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if dec.Decode(&obj) != nil {
		return raw
	}
	for k, v := range obj {
		n, ok := v.(json.Number)
		if !ok {
			continue
		}
		if _, err := n.Int64(); err == nil {
			continue
		}
		if f, err := n.Float64(); err == nil && f == math.Trunc(f) && math.Abs(f) <= 1<<53 {
			obj[k] = int64(f)
		}
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return out
}
