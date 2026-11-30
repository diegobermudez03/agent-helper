package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"math"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Register añade list_dir, search_files, read_file y apply_patch al registro. Las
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
			Description: "Read a text file as numbered lines. The header shows the file version needed by apply_patch. Returns at most 400 lines per call; when output is truncated it says which start_line to use next.",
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
		{
			Name: "apply_patch",
			Description: "Change a text file by replacing exact blocks of text, or create a new file. The user reviews the diff before anything is written. " +
				"To edit: base_version is the version shown by read_file, and each edits[].old_text must be copied exactly from the file (without line numbers) and match only once; include nearby lines if needed. " +
				`To create a file: base_version "new" and "content". If the file changed since you read it, the patch is refused: read it again.`,
			Params: &tools.Schema{Type: "object", Required: []string{"path", "base_version"}, Properties: map[string]*tools.Schema{
				"path":         pathSchema("File to change or create, relative to the project root."),
				"base_version": {Type: "string", Description: `Version from the read_file header, or "new" to create a file.`, MinLength: tools.Ptr(1), MaxLength: tools.Ptr(64)},
				"edits": {Type: "array", Description: "Replacements, applied to the current file.", MaxItems: tools.Ptr(MaxPatchEdits), Items: &tools.Schema{
					Type: "object", Required: []string{"old_text", "new_text"}, Properties: map[string]*tools.Schema{
						"old_text": {Type: "string", Description: "Exact text to replace; must appear once.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(MaxEditChars)},
						"new_text": {Type: "string", Description: "Replacement text (empty to delete).", MaxLength: tools.Ptr(MaxEditChars)},
					},
				}},
				"content": {Type: "string", Description: `Full content of a new file (only with base_version "new").`, MaxLength: tools.Ptr(MaxEditChars)},
			}},
			Run:         handler(w.patchTool),
			SideEffects: true,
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
