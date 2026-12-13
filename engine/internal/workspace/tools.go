package workspace

import (
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Register añade list_dir, find_files, read_file, read_files, search_files, apply_patch,
// delete_path y move_path al registro. Las descripciones están en inglés
// porque las leen los modelos.
// ignoredNote explica qué se ignora (ignore.go).
const ignoredNote = "Skips ignored folders (.git, node_modules, dist, build, .venv, caches…) and the root .gitignore, and says what it skipped."

func (w *Workspace) Register(reg *tools.Registry) error {
	pathSchema := func(desc string) *tools.Schema {
		return &tools.Schema{Type: "string", Description: desc, MaxLength: tools.Ptr(MaxPathChars)}
	}
	editsSchema := &tools.Schema{Type: "array", Description: "Replacements, applied to the current file.", MaxItems: tools.Ptr(MaxPatchEdits), Items: &tools.Schema{
		Type: "object", Required: []string{"old_text", "new_text"}, Properties: map[string]*tools.Schema{
			"old_text": {Type: "string", Description: "Exact text to replace; must appear once.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(MaxEditChars)},
			"new_text": {Type: "string", Description: "Replacement text (empty to delete).", MaxLength: tools.Ptr(MaxEditChars)},
		},
	}}
	ignoredSchema := &tools.Schema{Type: "boolean", Description: "Include ignored folders and files."}
	contentSchema := &tools.Schema{Type: "string", Description: `Full content of a new file (only with base_version "new").`, MaxLength: tools.Ptr(MaxEditChars)}
	defs := []tools.Definition{
		{
			Name:        "list_dir",
			Brief:       "List a directory; depth for subfolders, glob to filter. Skips ignored folders.",
			Description: "List a directory. Directories end with '/', symlinks with '@'. With depth > 1 it also lists subdirectories (paths relative to the listed one); with glob it shows only matching files. " + ignoredNote,
			Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
				"path":            pathSchema("Directory to list. Default: project root."),
				"depth":           {Type: "integer", Description: "Levels to list. Default 1.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxListDepth))},
				"glob":            {Type: "string", Description: "Only files whose name matches, e.g. *.go. With '/', matches the path from the listed directory.", MaxLength: tools.Ptr(256)},
				"include_ignored": ignoredSchema,
			}},
			Run: tools.Typed(w.ListDir),
		},
		{
			Name:        "find_files",
			Brief:       "Find files and folders by name or glob at any depth.",
			Description: "Find files and folders by name at any depth. Returns paths with sizes. Skips ignored folders like list_dir.",
			Params: &tools.Schema{Type: "object", Required: []string{"pattern"}, Properties: map[string]*tools.Schema{
				"pattern":         {Type: "string", Description: "Name or glob, e.g. *.pdf. With '/', matches the path; ** spans folders.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(256)},
				"path":            pathSchema("Folder to search. Default: project root."),
				"include_ignored": ignoredSchema,
			}},
			Run: tools.Typed(w.FindFiles),
		},
		{
			// Alias de read_files para un archivo: se acepta, pero no sale en
			// las instrucciones (TASK-051).
			Name:   "read_file",
			Hidden: true,
			Description: "Read a text file as numbered lines. The header shows the file version needed by apply_patch. " +
				"PDF, Word (.docx), Excel (.xlsx) and PowerPoint (.pptx) files return their extracted text the same way.",
			Params: &tools.Schema{Type: "object", Required: []string{"path"}, Properties: map[string]*tools.Schema{
				"path":       pathSchema("File to read, relative to the project root."),
				"start_line": {Type: "integer", Description: "First line to return (1-based). Default 1.", Minimum: tools.Ptr(1.0)},
				"end_line":   {Type: "integer", Description: "Last line to return, inclusive. Default: as many as the limits allow.", Minimum: tools.Ptr(1.0)},
			}},
			Run: tools.Typed(w.ReadFile),
		},
		{
			Name:  "read_files",
			Brief: "Read several files at once as numbered lines, each with its own line range; the header gives the version apply_patch needs. Also reads PDF, Word, Excel and PowerPoint as text.",
			Description: "Read one or more files as numbered lines, each with its own line range. The header of each file shows its version (needed by apply_patch) and, if the limits stopped the read early, the start_line to continue from. Up to 400 lines per file (fewer in chats with little context). " +
				"PDF, Word (.docx), Excel (.xlsx) and PowerPoint (.pptx) files return their extracted text the same way (pages, slides with notes, headings, tables and sheet rows marked); they are read-only and have no version. A PDF page with no text is reported as a scanned image. For Excel, formulas:true shows each formula cell as \"C2: =SUM(A2:B2) → 5\".",
			Params: &tools.Schema{Type: "object", Required: []string{"files"}, Properties: map[string]*tools.Schema{
				"files": {Type: "array", Description: "Files to read.", MaxItems: tools.Ptr(MaxReadFilesPaths), Items: &tools.Schema{
					Type: "object", Required: []string{"path"}, Properties: map[string]*tools.Schema{
						"path":       pathSchema("File, relative to the project root."),
						"start_line": {Type: "integer", Description: "First line (1-based). Default 1.", Minimum: tools.Ptr(1.0)},
						"end_line":   {Type: "integer", Description: "Last line, inclusive. Default: as many as the limits allow.", Minimum: tools.Ptr(1.0)},
						"formulas":   {Type: "boolean", Description: "Excel only: show the formula of each cell that has one, with its stored value."},
					},
				}},
			}},
			Run: tools.Typed(w.ReadFiles),
		},
		{
			Name:        "search_files",
			Brief:       "Search file contents under a path (literal or regex, with context lines); also the text of PDF, Word, Excel and PowerPoint.",
			Description: "Search file contents line by line under a path. Also searches the extracted text of PDF, Word, Excel and PowerPoint documents (line numbers match read_files, so continue with start_line). Skips other binary files, secrets and ignored folders like list_dir. Returns path:line: snippet; with context, also the lines around each match (path-line- text), so you may not need to read the file.",
			Params: &tools.Schema{Type: "object", Required: []string{"query"}, Properties: map[string]*tools.Schema{
				"query":           {Type: "string", Description: "Text to find.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(MaxQueryChars)},
				"path":            pathSchema("Directory or file to search. Default: project root."),
				"mode":            {Type: "string", Description: "literal (default) or regex (RE2 syntax).", Enum: []string{"literal", "regex"}},
				"case_sensitive":  {Type: "boolean", Description: "Default false."},
				"glob":            {Type: "string", Description: "Only files whose name matches, e.g. *.go. With '/', matches the path from the root.", MaxLength: tools.Ptr(256)},
				"max_results":     {Type: "integer", Description: "Default 50 (fewer in chats with little context).", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxSearchResults))},
				"context":         {Type: "integer", Description: "Lines to show before and after each match. Default 0.", Minimum: tools.Ptr(0.0), Maximum: tools.Ptr(float64(MaxSearchContext))},
				"include_ignored": ignoredSchema,
			}},
			Run: tools.Typed(w.SearchFiles),
		},
		{
			Name:  "apply_patch",
			Brief: "Create files, or change them by replacing exact blocks of text (old_text copied from read_files, with its base_version). Use files for several at once.",
			Description: "Change text files by replacing exact blocks of text, or create new files. The user reviews the diff before anything is written. " +
				"To edit: base_version is the version shown by read_files, and each edits[].old_text must be copied exactly from the file (without line numbers) and match only once; include nearby lines if needed. " +
				`To create a file: base_version "new" and "content". If a file changed since you read it, the patch is refused: read it again. ` +
				`Several files in one review: send "files" (each entry with path, base_version and edits or content) instead of path; if one fails, none is written.`,
			Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
				"path":         pathSchema("File to change or create, relative to the project root."),
				"base_version": {Type: "string", Description: `Version from the read_files header, or "new" to create a file.`, MinLength: tools.Ptr(1), MaxLength: tools.Ptr(64)},
				"edits":        editsSchema,
				"content":      contentSchema,
				"files": {Type: "array", Description: "Several files in one review.", MaxItems: tools.Ptr(MaxPatchFiles), Items: &tools.Schema{
					Type: "object", Required: []string{"path", "base_version"}, Properties: map[string]*tools.Schema{
						"path":         pathSchema("File to change or create."),
						"base_version": {Type: "string", Description: `Version from read_files, or "new".`, MinLength: tools.Ptr(1), MaxLength: tools.Ptr(64)},
						"edits":        editsSchema,
						"content":      contentSchema,
					},
				}},
			}},
			Run:         tools.Typed(w.patchTool),
			SideEffects: true,
			Class:       tools.ClassFileChange,
		},
		{
			Name:  "delete_path",
			Brief: "Delete a file, link or folder (recursive for a folder with content); goes to the trash.",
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
			Name:  "move_path",
			Brief: "Move or rename a file, link or folder inside the project.",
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
