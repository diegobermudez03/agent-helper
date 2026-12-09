package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/doctext"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// SearchArgs son los argumentos de search_files.
type SearchArgs struct {
	Query         string `json:"query"`
	Path          string `json:"path"`
	Mode          string `json:"mode"` // "literal" (por defecto) o "regex" (sintaxis RE2)
	CaseSensitive bool   `json:"case_sensitive"`
	Glob          string `json:"glob"` // filtra archivos por nombre, o por ruta si tiene "/"
	MaxResults    int    `json:"max_results"`
	// Context son las líneas que se muestran antes y después de cada
	// coincidencia (buscar y leer en una llamada).
	Context int `json:"context"`
	// IncludeIgnored busca también en lo ignorado (ignore.go).
	IncludeIgnored bool `json:"include_ignored"`
}

// MaxSearchContext es el máximo de líneas de contexto por coincidencia.
const MaxSearchContext = 10

// SearchFiles busca texto línea a línea bajo una ruta. No sigue symlinks,
// omite binarios, secretos, archivos grandes y lo ignorado. Se detiene al
// llegar a max_results, MaxSearchFiles, MaxSearchDirs, MaxSearchDuration o
// MaxSearchOutputBytes.
func (w *Workspace) SearchFiles(ctx context.Context, a SearchArgs) (tools.Output, error) {
	if a.Query == "" {
		return tools.Output{}, errf(KindInvalid, "", "query must not be empty")
	}
	if utf8.RuneCountInString(a.Query) > MaxQueryChars {
		return tools.Output{}, errf(KindInvalid, "", "query is longer than %d characters", MaxQueryChars)
	}
	expr := a.Query
	if a.Mode != "regex" {
		expr = regexp.QuoteMeta(expr)
	}
	if !a.CaseSensitive {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return tools.Output{}, errf(KindInvalid, "", "invalid regex: %v", err)
	}
	glob := strings.ToLower(strings.Trim(a.Glob, "/"))
	if glob != "" {
		if _, err := path.Match(glob, ""); err != nil {
			return tools.Output{}, errf(KindInvalid, "", "invalid glob %q", a.Glob)
		}
	}
	budget := tools.BudgetFrom(ctx)
	limit := a.MaxResults
	if limit <= 0 {
		limit = tools.Cap(DefaultSearchResults, budget.SearchResults)
	}
	limit = min(limit, tools.Cap(MaxSearchResults, budget.SearchResults))
	if a.Context < 0 || a.Context > MaxSearchContext {
		return tools.Output{}, errf(KindInvalid, "", "context must be between 0 and %d", MaxSearchContext)
	}

	s := &searcher{w: w, ctx: ctx, re: re, glob: glob, limit: limit, context: a.Context, deadline: time.Now().Add(w.searchTime), maxOut: tools.Cap(MaxSearchOutputBytes, budget.OutputBytes)}
	r, rel, err := w.locate(a.Path)
	if err != nil {
		return tools.Output{}, err
	}
	roots := w.roots
	if r != nil {
		roots = []*root{r}
	}
	for _, root := range roots {
		start := rel
		if r == nil {
			start = "."
		}
		t, err := w.resolve(root, start)
		if err != nil {
			return tools.Output{}, err
		}
		if t.info.IsDir() {
			s.ig = w.ignorer(root, a.IncludeIgnored)
			err = s.walk(root, t.rel)
			s.ignoredDirs += s.ig.dirs
			s.ignoredFiles += s.ig.files
			s.ignoredNames = append(s.ignoredNames, s.ig.names...)
		} else {
			err = s.file(root, t.rel, t.info)
		}
		if errors.Is(err, errStop) {
			break
		}
		if err != nil {
			return tools.Output{}, err
		}
	}
	return s.output(), nil
}

var errStop = errors.New("search stopped")

type searcher struct {
	w       *Workspace
	ctx     context.Context
	re      *regexp.Regexp
	glob    string
	limit   int
	context int
	// maxOut es MaxSearchOutputBytes o el presupuesto de la ejecución.
	maxOut int
	// deadline acota el tiempo de la búsqueda: desde la carpeta personal, un
	// árbol enorme no debe bloquear el turno.
	deadline time.Time

	// ig es el de la raíz que se recorre; lo saltado se suma en ignored*.
	ig           *ignorer
	ignoredDirs  int
	ignoredFiles int
	ignoredNames []string

	dirs         int
	out          strings.Builder
	matches      int
	filesMatched int
	scanned      int
	skipBinary   int
	docsScanned  int // PDF, Word y Excel con texto extraído (ADR-0025)
	docsBad      int // documentos sin texto, dañados o demasiado grandes
	docsUnseen   int // documentos sin revisar por el presupuesto
	skipLarge    int
	stopReason   string
	// external: archivos descargados con coincidencias (ADR-0029).
	external []string
}

func (s *searcher) walk(r *root, dir string) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if s.dirs == MaxSearchDirs {
		s.stopReason = fmt.Sprintf("visiting %d folders", MaxSearchDirs)
		return errStop
	}
	if time.Now().After(s.deadline) {
		s.stopReason = fmt.Sprintf("searching for %s", s.w.searchTime)
		return errStop
	}
	s.dirs++
	d, err := r.r.Open(osPath(dir))
	if err != nil {
		return nil // carpeta ilegible: se omite sin abortar la búsqueda
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return nil
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, e := range entries {
		rel := path.Join(dir, e.Name())
		if s.w.secret(r, rel) || e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		if s.ig.ignored(rel, e.IsDir()) {
			continue
		}
		if e.IsDir() {
			if err := s.walk(r, rel); err != nil {
				return err
			}
			continue
		}
		if !e.Type().IsRegular() || !s.globMatch(rel) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if err := s.file(r, rel, info); err != nil {
			return err
		}
	}
	return nil
}

func (s *searcher) globMatch(rel string) bool {
	if s.glob == "" {
		return true
	}
	subject := strings.ToLower(path.Base(rel))
	if strings.Contains(s.glob, "/") {
		subject = strings.ToLower(rel)
	}
	ok, _ := path.Match(s.glob, subject)
	return ok
}

// file busca en un archivo. Binarios y archivos grandes se cuentan en el
// resumen en lugar de fallar.
func (s *searcher) file(r *root, rel string, info fs.FileInfo) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errf(KindNotRegular, s.w.display(r, rel), "is not a regular file")
	}
	if s.scanned == MaxSearchFiles {
		s.stopReason = fmt.Sprintf("examined %d files", MaxSearchFiles)
		return errStop
	}
	if kind, ok := doctext.Detect(rel, nil); ok {
		return s.document(r, rel, info, kind)
	}
	if info.Size() > MaxSearchFileBytes {
		s.skipLarge++
		return nil
	}
	s.scanned++
	f, err := r.r.Open(osPath(rel))
	if err != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxSearchFileBytes))
	f.Close()
	if err != nil {
		return nil
	}
	if kind, ok := doctext.Detect(rel, data); ok {
		return s.document(r, rel, info, kind)
	}
	if bytes.IndexByte(data[:min(len(data), sniffBytes)], 0) >= 0 {
		s.skipBinary++
		return nil
	}
	lines := bytes.Split(data, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return s.lines(r, rel, lines)
}

// document busca en el texto extraído de un PDF, DOCX o XLSX. Los números de
// línea son los de read_file. Lo que no alcanza el presupuesto se cuenta como
// no revisado.
func (s *searcher) document(r *root, rel string, info fs.FileInfo, kind doctext.Kind) error {
	if info.Size() > doctext.MaxInputBytes {
		s.docsBad++
		return nil
	}
	remaining := time.Until(s.deadline)
	if remaining <= 0 {
		s.docsUnseen++
		s.stopReason = fmt.Sprintf("searching for %s", s.w.searchTime)
		return errStop
	}
	f, err := r.r.Open(osPath(rel))
	if err != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(f, doctext.MaxInputBytes+1))
	f.Close()
	if err != nil || len(data) > doctext.MaxInputBytes {
		s.docsBad++
		return nil
	}
	shown := s.w.display(r, rel)
	doc, err := s.w.loadDoc(s.ctx, shown, kind, data, min(remaining, s.w.extractTime))
	if err != nil {
		if s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		if time.Now().After(s.deadline) {
			// Se acabó el tiempo de la búsqueda, no es un documento dañado.
			s.docsUnseen++
			s.stopReason = fmt.Sprintf("searching for %s", s.w.searchTime)
			return errStop
		}
		s.docsBad++
		return nil
	}
	s.docsScanned++
	text := strings.Split(strings.TrimSuffix(doc.Text, "\n"), "\n")
	lines := make([][]byte, len(text))
	for i, l := range text {
		lines[i] = []byte(l)
	}
	return s.lines(r, rel, lines)
}

// lines busca en las líneas de un archivo y escribe las coincidencias.
func (s *searcher) lines(r *root, rel string, lines [][]byte) error {
	shown := s.w.display(r, rel)
	matched := false
	printed := -1 // último índice de línea escrito en este archivo
	after := -1   // hasta qué índice se escribe contexto posterior
	emit := func(i int, sep string, at int) error {
		if printed >= 0 && i > printed+1 && s.context > 0 {
			if err := s.write("--\n"); err != nil {
				return err
			}
		}
		line := bytes.TrimSuffix(lines[i], []byte("\r"))
		if err := s.write(fmt.Sprintf("%s%s%d%s %s\n", shown, sep, i+1, sep, snippet(line, at))); err != nil {
			return err
		}
		printed = i
		return nil
	}
	for i, line := range lines {
		loc := s.re.FindIndex(line)
		if loc == nil {
			if i <= after {
				if err := emit(i, "-", 0); err != nil {
					return err
				}
			}
			continue
		}
		if s.matches == s.limit {
			s.stopReason = fmt.Sprintf("reached max_results=%d", s.limit)
			return errStop
		}
		for j := max(printed+1, i-s.context); j < i; j++ {
			if err := emit(j, "-", 0); err != nil {
				return err
			}
		}
		if err := emit(i, ":", loc[0]); err != nil {
			return err
		}
		after = i + s.context
		s.matches++
		if !matched {
			matched = true
			s.filesMatched++
			if s.w.downloadedFile(r, rel) {
				s.external = append(s.external, shown)
			}
		}
	}
	return nil
}

// write añade una entrada a la salida si cabe en maxOut.
func (s *searcher) write(entry string) error {
	if s.out.Len()+len(entry) > s.maxOut {
		s.stopReason = fmt.Sprintf("output reached %d bytes", s.maxOut)
		return errStop
	}
	s.out.WriteString(entry)
	return nil
}

// snippet recorta la línea a MaxSnippetBytes alrededor de la coincidencia,
// sin partir runas.
func snippet(line []byte, at int) string {
	trimmed := bytes.TrimLeft(line, " \t")
	at = max(0, at-(len(line)-len(trimmed)))
	line = trimmed
	if len(line) <= MaxSnippetBytes {
		return string(line)
	}
	start := max(0, min(at-MaxSnippetBytes/3, len(line)-MaxSnippetBytes))
	for start > 0 && !utf8.RuneStart(line[start]) {
		start--
	}
	end := min(len(line), start+MaxSnippetBytes)
	for end < len(line) && !utf8.RuneStart(line[end]) {
		end--
	}
	var b strings.Builder
	if start > 0 {
		b.WriteString("…")
	}
	b.Write(line[start:end])
	if end < len(line) {
		b.WriteString("…")
	}
	return b.String()
}

func (s *searcher) output() tools.Output {
	var b strings.Builder
	b.WriteString(s.out.String())
	if s.matches == 0 {
		b.WriteString("no matches\n")
	}
	fmt.Fprintf(&b, "[%d matches in %d files; examined %d files", s.matches, s.filesMatched, s.scanned)
	if s.skipBinary > 0 {
		fmt.Fprintf(&b, "; skipped %d binary", s.skipBinary)
	}
	if s.skipLarge > 0 {
		fmt.Fprintf(&b, "; skipped %d over %d bytes", s.skipLarge, MaxSearchFileBytes)
	}
	if s.docsScanned > 0 {
		fmt.Fprintf(&b, "; searched the text of %d PDF/Word/Excel/PowerPoint documents", s.docsScanned)
	}
	if s.docsBad > 0 {
		fmt.Fprintf(&b, "; skipped %d unreadable PDF/Word/Excel/PowerPoint documents (empty, scanned, damaged or too large)", s.docsBad)
	}
	if s.docsUnseen > 0 {
		fmt.Fprintf(&b, "; %d PDF/Word/Excel/PowerPoint documents not checked (search out of time: search again with a narrower path or glob)", s.docsUnseen)
	}
	b.WriteString("]\n")
	ig := ignorer{dirs: s.ignoredDirs, files: s.ignoredFiles, names: compactNames(s.ignoredNames)}
	b.WriteString(ig.summary("search them"))
	if s.stopReason != "" {
		fmt.Fprintf(&b, "[truncated: stopped after %s; narrow the query, path or glob]\n", s.stopReason)
	}
	return tools.Output{Text: b.String(), Truncated: s.stopReason != "", External: joinExternal(s.external)}
}
