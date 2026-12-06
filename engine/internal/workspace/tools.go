package workspace

import (
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Register añade list_dir, read_file, read_files, search_files, apply_patch,
// delete_path y move_path al registro. Las descripciones están en inglés
// porque las leen los modelos.
func (w *Workspace) Register(reg *tools.Registry) error {
	pathSchema := func(desc string) *tools.Schema {
		return &tools.Schema{Type: "string", Description: desc, MaxLength: tools.Ptr(MaxPathChars)}
	}
	defs := []tools.Definition{
		{
			Name:        "list_dir",
			Description: "List a directory. Directories end with '/', symlinks with '@'. With depth > 1 it also lists subdirectories (paths relative to the listed one); with glob it shows only matching files.",
			Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
				"path":  pathSchema("Directory to list. Default: project root."),
				"depth": {Type: "integer", Description: "Levels to list. Default 1.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxListDepth))},
				"glob":  {Type: "string", Description: "Only files whose name matches, e.g. *.go. With '/', matches the path from the listed directory.", MaxLength: tools.Ptr(256)},
			}},
			Run: tools.Typed(w.ListDir),
		},
		{
			Name: "read_file",
			Description: "Read a text file as numbered lines. The header shows the file version needed by apply_patch. Returns up to 400 lines per call (fewer in chats with little context); when output is truncated it says which start_line to use next. " +
				"PDF, Word (.docx) and Excel (.xlsx) files return their extracted text the same way (pages, headings, tables and sheet rows marked); they are read-only and have no version.",
			Params: &tools.Schema{Type: "object", Required: []string{"path"}, Properties: map[string]*tools.Schema{
				"path":       pathSchema("File to read, relative to the project root."),
				"start_line": {Type: "integer", Description: "First line to return (1-based). Default 1.", Minimum: tools.Ptr(1.0)},
				"end_line":   {Type: "integer", Description: "Last line to return, inclusive. Default: as many as the limits allow.", Minimum: tools.Ptr(1.0)},
			}},
			Run: tools.Typed(w.ReadFile),
		},
		{
			Name:        "read_files",
			Description: "Read several whole text files (or PDF, Word, Excel documents) in one call, each as read_file would (numbered lines, version header). Use it instead of many read_file calls.",
			Params: &tools.Schema{Type: "object", Required: []string{"paths"}, Properties: map[string]*tools.Schema{
				"paths": {Type: "array", Description: "Files to read, relative to the project root.", MaxItems: tools.Ptr(MaxReadFilesPaths), Items: pathSchema("File path.")},
			}},
			Run: tools.Typed(w.ReadFiles),
		},
		{
			Name:        "search_files",
			Description: "Search file contents line by line under a path. Also searches the extracted text of PDF, Word and Excel documents (line numbers match read_file, so continue with start_line). Skips other binary files, secrets, .git and node_modules. Returns path:line: snippet; with context, also the lines around each match (path-line- text), so you may not need to read the file.",
			Params: &tools.Schema{Type: "object", Required: []string{"query"}, Properties: map[string]*tools.Schema{
				"query":          {Type: "string", Description: "Text to find.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(MaxQueryChars)},
				"path":           pathSchema("Directory or file to search. Default: project root."),
				"mode":           {Type: "string", Description: "literal (default) or regex (RE2 syntax).", Enum: []string{"literal", "regex"}},
				"case_sensitive": {Type: "boolean", Description: "Default false."},
				"glob":           {Type: "string", Description: "Only files whose name matches, e.g. *.go. With '/', matches the path from the root.", MaxLength: tools.Ptr(256)},
				"max_results":    {Type: "integer", Description: "Default 50 (fewer in chats with little context).", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxSearchResults))},
				"context":        {Type: "integer", Description: "Lines to show before and after each match. Default 0.", Minimum: tools.Ptr(0.0), Maximum: tools.Ptr(float64(MaxSearchContext))},
			}},
			Run: tools.Typed(w.SearchFiles),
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
			Run:         tools.Typed(w.patchTool),
			SideEffects: true,
			Class:       tools.ClassFileChange,
		},
		{
			Name: "delete_path",
			Description: "Delete a file, a symbolic link (not its target) or a folder. The user sees what will be deleted before it happens; it goes to the system trash when possible. " +
				"A folder with content needs recursive true. Secrets and git's own data (.git) cannot be deleted.",
			Params: &tools.Schema{Type: "object", Required: []string{"path"}, Properties: map[string]*tools.Schema{
				"path":      pathSchema("File or folder to delete, relative to the project root."),
				"recursive": {Type: "boolean", Description: "Delete a folder and everything inside it. Default false."},
			}},
			Effect: tools.TypedEffect(w.ProposeDelete, w.Delete, w.DeleteStatus),
			Class:  tools.ClassFileChange,
			// Borrar se aprueba a mano tras leer contenido externo (ADR-0029).
			Guard: true,
		},
		{
			Name: "move_path",
			Description: "Move or rename a file, symbolic link or folder inside the project. \"to\" is the full new path, including the name; it must not exist (missing folders are created). " +
				"The user sees the move before it happens. File contents and versions do not change.",
			Params: &tools.Schema{Type: "object", Required: []string{"from", "to"}, Properties: map[string]*tools.Schema{
				"from": pathSchema("Current path, relative to the project root."),
				"to":   pathSchema("New path, relative to the project root."),
			}},
			Effect: tools.TypedEffect(w.ProposeMove, w.Move, w.MoveStatus),
			Class:  tools.ClassFileChange,
		},
	}
	for _, d := range defs {
		if err := reg.Register(d); err != nil {
			return err
		}
	}
	return nil
}
