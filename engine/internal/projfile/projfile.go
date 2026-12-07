// Package projfile define el archivo de un chat exportado (TASK-032,
// ADR-0038; desde TASK-068 y ADR-0043, un chat en vez de un proyecto): un .zip
// con manifest.json (formato, versión, recuentos) y project.json (los chats,
// cada uno con su memoria, y sus tareas terminadas con sus pasos, acciones,
// transiciones y traspasos). La versión 1 guardaba un proyecto con su memoria
// y sus chats: Decode la lee y copia la memoria del proyecto a cada chat.
//
// El archivo no lleva identificadores del motor (los chats y las tareas se
// enlazan con referencias propias del archivo y se importan con ids nuevos),
// ni la carpeta de trabajo, ni secretos, ni los archivos de la carpeta. Las
// rutas absolutas del equipo se reemplazan antes de escribirlo (Rewrite).
package projfile

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// Format es el valor de Manifest.Format.
const Format = "agent-helper-project"

// Version es la versión del formato que escribe y lee este motor. Un archivo
// de una versión mayor se rechaza (ErrNewer); las menores se leen. La 2
// (TASK-068) lleva la memoria en cada chat y no trae proyecto.
const Version = 2

// Nombres de las entradas del zip.
const (
	ManifestName = "manifest.json"
	ProjectName  = "project.json"
)

// Topes al leer un archivo: lo que ocupa el zip y lo que ocupa project.json
// descomprimido (un zip pequeño puede descomprimir a mucho).
const (
	MaxFileBytes    = 64 << 20
	MaxProjectBytes = 512 << 20
)

// Errores de Decode.
var (
	// ErrNotProject: no es un zip, le faltan entradas o no es de Agent Helper.
	ErrNotProject = errors.New("this file is not an exported Agent Helper chat")
	// ErrDamaged: es un archivo exportado pero su contenido no cuadra.
	ErrDamaged = errors.New("the exported chat file is damaged")
	// ErrNewer: lo escribió una versión más nueva de Agent Helper.
	ErrNewer = errors.New("the exported chat file was made by a newer version of Agent Helper")
	// ErrTooLarge: supera MaxFileBytes o MaxProjectBytes.
	ErrTooLarge = errors.New("the exported chat file is too large")
)

// Manifest describe el archivo sin tener que leer el proyecto.
type Manifest struct {
	Format     string `json:"format"`
	Version    int    `json:"version"`
	AppVersion string `json:"app_version"`
	ExportedAt int64  `json:"exported_at"` // milisegundos Unix
	Name       string `json:"name"`
	Chats      int    `json:"chats"`
	Runs       int    `json:"runs"`
	// Skipped son las tareas sin terminar que no se exportaron.
	Skipped int `json:"skipped,omitempty"`
}

// Archive es el contenido de un archivo. Project solo viene en los de la
// versión 1; Decode ya copió su memoria a cada chat.
type Archive struct {
	Manifest Manifest `json:"-"`
	Project  *Project `json:"project,omitempty"`
	Chats    []Chat   `json:"chats"`
	Runs     []Run    `json:"runs"`
}

// Project es el proyecto de un archivo de la versión 1, sin carpeta de
// trabajo.
type Project struct {
	Name            string `json:"name"`
	Memory          string `json:"memory"`
	MemoryRev       int64  `json:"memory_rev"`
	MemoryUpdatedAt int64  `json:"memory_updated_at,omitempty"`
	// MemorySectionTimes es cuándo cambió cada sección de la memoria, en ms
	// (TASK-058). Opcional: los archivos de antes no lo traen y los lectores
	// de antes lo ignoran, así que no sube Version.
	MemorySectionTimes map[string]int64 `json:"memory_section_times,omitempty"`
	PermissionMode     string           `json:"permission_mode"`
	CreatedAt          int64            `json:"created_at"`
}

// Chat es un chat con su memoria, sin carpeta de trabajo. Ref lo enlaza con
// sus tareas dentro del archivo. TitleSource y los campos de la memoria no
// vienen en la versión 1 (los de la memoria los copia Decode del proyecto).
type Chat struct {
	Ref                string           `json:"ref"`
	Title              string           `json:"title"`
	TitleSource        string           `json:"title_source,omitempty"`
	Provider           string           `json:"provider"`
	Memory             string           `json:"memory,omitempty"`
	MemoryRev          int64            `json:"memory_rev,omitempty"`
	MemoryUpdatedAt    int64            `json:"memory_updated_at,omitempty"`
	MemorySectionTimes map[string]int64 `json:"memory_section_times,omitempty"`
	PermissionMode     string           `json:"permission_mode,omitempty"`
	Conversation       int              `json:"conversation"`
	ConversationBytes  int              `json:"conversation_bytes"`
	CreatedAt          int64            `json:"created_at"`
}

// Run es una tarea terminada con todo lo que guardó el motor.
type Run struct {
	Ref       string `json:"ref"`
	Chat      string `json:"chat"` // Chat.Ref
	Goal      string `json:"goal"`
	Context   string `json:"context,omitempty"`
	Limits    string `json:"limits"`
	State     string `json:"state"`
	Reason    string `json:"reason,omitempty"`
	StepCount int    `json:"step_count"`
	Retries   int    `json:"retries,omitempty"`
	ActiveMs  int64  `json:"active_ms"`
	FinalText string `json:"final_text,omitempty"`
	Intro     string `json:"intro"`
	// OutsideMessages (TASK-071): opcional, los lectores de antes lo ignoran.
	OutsideMessages    int       `json:"outside_messages,omitempty"`
	Resent             bool      `json:"resent,omitempty"`
	MaxMessageBytes    int       `json:"max_message_bytes,omitempty"`
	MemoryBaseRev      int64     `json:"memory_base_rev,omitempty"`
	MemorySavedRev     int64     `json:"memory_saved_rev,omitempty"`
	MemoryProposal     string    `json:"memory_proposal,omitempty"`
	ConversationBudget int       `json:"conversation_budget,omitempty"`
	HandoffStep        int       `json:"handoff_step"`
	HandoffReason      string    `json:"handoff_reason,omitempty"`
	HandoffProvider    string    `json:"handoff_provider,omitempty"`
	NotesStep          int       `json:"notes_step"`
	HandoffNotes       string    `json:"handoff_notes,omitempty"`
	UndoneAt           int64     `json:"undone_at,omitempty"`
	UndoResult         string    `json:"undo_result,omitempty"`
	PaidPlan           bool      `json:"paid_plan,omitempty"`
	CreatedAt          int64     `json:"created_at"`
	UpdatedAt          int64     `json:"updated_at"`
	FinishedAt         int64     `json:"finished_at,omitempty"`
	Steps              []Step    `json:"steps"`
	Actions            []Action  `json:"actions"`
	Events             []Event   `json:"events"`
	Handoffs           []Handoff `json:"handoffs,omitempty"`
	// Exchanges son los mensajes a chats web, para las métricas (ADR-0040).
	Exchanges []Exchange `json:"exchanges,omitempty"`
}

// Exchange es un mensaje del motor a un chat web (solo números).
type Exchange struct {
	Step       int    `json:"step"`
	Provider   string `json:"provider"`
	Paid       bool   `json:"paid,omitempty"`
	SentBytes  int    `json:"sent_bytes"`
	ReplyBytes int    `json:"reply_bytes"`
	Outcome    string `json:"outcome"`
	CreatedAt  int64  `json:"created_at"`
}

// Step es una respuesta de la IA.
type Step struct {
	N         int    `json:"n"`
	Kind      string `json:"kind"`
	Raw       string `json:"raw"`
	Feedback  string `json:"feedback,omitempty"`
	Code      string `json:"code,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

// Action es una llamada a herramienta de un paso.
type Action struct {
	Step         int    `json:"step"`
	Idx          int    `json:"idx"`
	Tool         string `json:"tool"`
	Args         string `json:"args"`
	State        string `json:"state"`
	Proposal     string `json:"proposal,omitempty"`
	Result       string `json:"result,omitempty"`
	AutoApproved bool   `json:"auto_approved,omitempty"`
	Guard        string `json:"guard,omitempty"`
	Approval     string `json:"approval,omitempty"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
}

// Event es una transición de estado de la tarea.
type Event struct {
	At     int64  `json:"at"`
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason,omitempty"`
}

// Handoff es un traspaso a otra conversación del chat (ADR-0023).
type Handoff struct {
	Step         int    `json:"step"`
	Conversation int    `json:"conversation"`
	Reason       string `json:"reason"`
	PrevBytes    int    `json:"prev_bytes"`
	NotesBytes   int    `json:"notes_bytes,omitempty"`
	Provider     string `json:"provider,omitempty"`
	FromProvider string `json:"from_provider,omitempty"`
	CreatedAt    int64  `json:"created_at"`
}

// Encode escribe el archivo en w. Completa Format, Version y los recuentos
// del manifiesto.
func Encode(w io.Writer, a *Archive) error {
	a.Manifest.Format, a.Manifest.Version = Format, Version
	a.Project = nil
	if a.Manifest.Name == "" && len(a.Chats) > 0 {
		a.Manifest.Name = a.Chats[0].Title
	}
	a.Manifest.Chats, a.Manifest.Runs = len(a.Chats), len(a.Runs)
	if a.Chats == nil {
		a.Chats = []Chat{}
	}
	if a.Runs == nil {
		a.Runs = []Run{}
	}
	zw := zip.NewWriter(w)
	for _, e := range []struct {
		name string
		v    any
	}{{ManifestName, a.Manifest}, {ProjectName, a}} {
		f, err := zw.Create(e.name)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", " ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(e.v); err != nil {
			return err
		}
	}
	return zw.Close()
}

// Decode lee un archivo de proyecto y comprueba que su contenido cuadre (cada
// tarea en un chat del archivo, cada acción en un paso de su tarea, estados
// conocidos). Los errores envuelven ErrNotProject, ErrDamaged, ErrNewer o
// ErrTooLarge.
func Decode(data []byte) (*Archive, error) {
	if len(data) > MaxFileBytes {
		return nil, fmt.Errorf("%w (%d bytes; the limit is %d)", ErrTooLarge, len(data), MaxFileBytes)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrNotProject
	}
	var mf, pf *zip.File
	for _, f := range zr.File {
		switch f.Name {
		case ManifestName:
			mf = f
		case ProjectName:
			pf = f
		}
	}
	if mf == nil {
		return nil, ErrNotProject
	}
	var m Manifest
	if err := readJSON(mf, 1<<20, &m); err != nil {
		return nil, ErrNotProject
	}
	if m.Format != Format {
		return nil, ErrNotProject
	}
	if m.Version > Version {
		return nil, fmt.Errorf("%w (format version %d; this version reads up to %d)", ErrNewer, m.Version, Version)
	}
	if m.Version < 1 {
		return nil, fmt.Errorf("%w: unknown format version %d", ErrDamaged, m.Version)
	}
	if pf == nil {
		return nil, fmt.Errorf("%w: %s is missing", ErrDamaged, ProjectName)
	}
	a := &Archive{}
	if err := readJSON(pf, MaxProjectBytes, a); err != nil {
		if errors.Is(err, ErrTooLarge) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", ErrDamaged, err)
	}
	a.Manifest = m
	if err := a.check(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDamaged, err)
	}
	if m.Version == 1 {
		a.upgradeV1()
	}
	return a, nil
}

// upgradeV1 pasa un archivo de proyecto (versión 1) a la forma de la 2: cada
// chat recibe una copia de la memoria y del modo de permisos del proyecto,
// como hace la migración de la base (ADR-0043). Un proyecto sin chats no
// tiene nada que importar.
func (a *Archive) upgradeV1() {
	p := a.Project
	if a.Manifest.Name == "" {
		a.Manifest.Name = p.Name
	}
	for i := range a.Chats {
		c := &a.Chats[i]
		c.Memory, c.MemoryRev, c.MemoryUpdatedAt = p.Memory, p.MemoryRev, p.MemoryUpdatedAt
		if len(p.MemorySectionTimes) > 0 {
			c.MemorySectionTimes = maps.Clone(p.MemorySectionTimes)
		}
		if p.PermissionMode != "ask" {
			c.PermissionMode = p.PermissionMode
		}
		c.TitleSource = "user"
	}
}

func readJSON(f *zip.File, limit int64, v any) error {
	if f.UncompressedSize64 > uint64(limit) {
		return fmt.Errorf("%w (%s takes %d bytes)", ErrTooLarge, f.Name, f.UncompressedSize64)
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	// El tamaño del encabezado puede mentir: se corta igual al leer.
	body, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > limit {
		return fmt.Errorf("%w (%s takes more than %d bytes)", ErrTooLarge, f.Name, limit)
	}
	if !utf8.Valid(body) {
		return errors.New("not valid UTF-8")
	}
	return json.Unmarshal(body, v)
}

// Valores que Decode acepta (los mismos CHECK de la base).
var (
	runStates    = []string{"completed", "cancelled", "failed"}
	stepKinds    = []string{"turn", "final", "contract_error", "notes", "memory_reminder"}
	actionStates = []string{"pending", "awaiting_approval", "approved", "started", "done", "indeterminate"}
	permModes    = []string{"ask", "accept_edits", "no_ask"}
	intros       = []string{"full", "short"}
	approvals    = []string{"", "asked", "approved", "rejected"}
	outcomes     = []string{"reply", "too_long"}
	titleSources = []string{"user", "ai", "first_message"}
)

func (a *Archive) check() error {
	if a.Manifest.Version == 1 {
		if a.Project == nil || strings.TrimSpace(a.Project.Name) == "" {
			return errors.New("the project has no name")
		}
		if a.Project.PermissionMode != "" && !slices.Contains(permModes, a.Project.PermissionMode) {
			return fmt.Errorf("unknown permission mode %q", a.Project.PermissionMode)
		}
	} else if len(a.Chats) == 0 {
		return errors.New("the file has no chat")
	}
	chats := map[string]bool{}
	for _, c := range a.Chats {
		if c.Ref == "" || chats[c.Ref] {
			return fmt.Errorf("chat reference %q is empty or repeated", c.Ref)
		}
		if c.Provider == "" {
			return fmt.Errorf("chat %q has no provider", c.Ref)
		}
		if a.Manifest.Version > 1 && strings.TrimSpace(c.Title) == "" {
			return fmt.Errorf("chat %q has no title", c.Ref)
		}
		if c.PermissionMode != "" && !slices.Contains(permModes, c.PermissionMode) {
			return fmt.Errorf("chat %q has an unknown permission mode %q", c.Ref, c.PermissionMode)
		}
		if c.TitleSource != "" && !slices.Contains(titleSources, c.TitleSource) {
			return fmt.Errorf("chat %q has an unknown title source %q", c.Ref, c.TitleSource)
		}
		chats[c.Ref] = true
	}
	runs := map[string]bool{}
	for _, r := range a.Runs {
		if r.Ref == "" || runs[r.Ref] {
			return fmt.Errorf("task reference %q is empty or repeated", r.Ref)
		}
		runs[r.Ref] = true
		if !chats[r.Chat] {
			return fmt.Errorf("task %q is in an unknown chat %q", r.Ref, r.Chat)
		}
		if !slices.Contains(runStates, r.State) {
			return fmt.Errorf("task %q is %q; only finished tasks are exported", r.Ref, r.State)
		}
		if r.Intro != "" && !slices.Contains(intros, r.Intro) {
			return fmt.Errorf("task %q has an unknown intro %q", r.Ref, r.Intro)
		}
		if r.StepCount < 0 || r.MaxMessageBytes < 0 || r.ConversationBudget < 0 {
			return fmt.Errorf("task %q has negative counters", r.Ref)
		}
		steps := map[int]bool{}
		for _, st := range r.Steps {
			if st.N < 1 || steps[st.N] || !slices.Contains(stepKinds, st.Kind) {
				return fmt.Errorf("task %q has a bad step %d (%q)", r.Ref, st.N, st.Kind)
			}
			steps[st.N] = true
		}
		acts := map[[2]int]bool{}
		for _, ac := range r.Actions {
			k := [2]int{ac.Step, ac.Idx}
			if !steps[ac.Step] || acts[k] || ac.Tool == "" || !slices.Contains(actionStates, ac.State) || !slices.Contains(approvals, ac.Approval) {
				return fmt.Errorf("task %q has a bad action %d.%d", r.Ref, ac.Step, ac.Idx)
			}
			acts[k] = true
		}
		for _, e := range r.Exchanges {
			if e.Provider == "" || !slices.Contains(outcomes, e.Outcome) || e.SentBytes < 0 || e.ReplyBytes < 0 {
				return fmt.Errorf("task %q has a bad message to the chat (step %d)", r.Ref, e.Step)
			}
		}
	}
	return nil
}

// Rewrite pasa por fn cada texto libre del archivo que puede llevar rutas
// del equipo: memoria, nombres, mensajes, respuestas, argumentos, propuestas
// y resultados. No toca referencias, estados ni proveedores.
func (a *Archive) Rewrite(fn func(string) string) {
	if p := a.Project; p != nil {
		p.Name, p.Memory = fn(p.Name), fn(p.Memory)
	}
	a.Manifest.Name = fn(a.Manifest.Name)
	for i := range a.Chats {
		c := &a.Chats[i]
		c.Title, c.Memory = fn(c.Title), fn(c.Memory)
	}
	for i := range a.Runs {
		r := &a.Runs[i]
		for _, s := range []*string{&r.Goal, &r.Context, &r.Limits, &r.Reason, &r.FinalText, &r.MemoryProposal, &r.HandoffNotes, &r.UndoResult} {
			*s = fn(*s)
		}
		for j := range r.Steps {
			st := &r.Steps[j]
			st.Raw, st.Feedback = fn(st.Raw), fn(st.Feedback)
		}
		for j := range r.Actions {
			ac := &r.Actions[j]
			for _, s := range []*string{&ac.Args, &ac.Proposal, &ac.Result, &ac.Guard} {
				*s = fn(*s)
			}
		}
		for j := range r.Events {
			r.Events[j].Reason = fn(r.Events[j].Reason)
		}
	}
}

// Replacer cambia rutas absolutas por un texto neutro. Cada ruta se busca tal
// cual y como queda escrita dentro de un texto JSON (en Windows las barras
// invertidas van dobles), y solo donde termina la ruta: "/Users/ana" no toca
// "/Users/anabel". Las rutas más largas se reemplazan primero.
type Replacer struct {
	pairs [][2]string
}

// Add registra una ruta y su reemplazo (with no debe llevar '\\' ni '"',
// para que valga igual dentro de un texto JSON). Las rutas vacías o de un
// solo carácter (p. ej. "/") se ignoran.
func (r *Replacer) Add(path, with string) {
	if len(path) < 2 {
		return
	}
	r.pairs = append(r.pairs, [2]string{path, with})
	if esc := jsonEscaped(path); esc != path {
		r.pairs = append(r.pairs, [2]string{esc, with})
	}
	slices.SortStableFunc(r.pairs, func(a, b [2]string) int { return len(b[0]) - len(a[0]) })
}

func jsonEscaped(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

// Replace aplica los reemplazos a s.
func (r *Replacer) Replace(s string) string {
	for _, p := range r.pairs {
		s = replaceBounded(s, p[0], p[1])
	}
	return s
}

// replaceBounded reemplaza old por repl donde lo que sigue no continúa un
// nombre de archivo (letra, dígito, '_', '-', '.').
func replaceBounded(s, old, repl string) string {
	if !strings.Contains(s, old) {
		return s
	}
	var b strings.Builder
	for {
		i := strings.Index(s, old)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		end := i + len(old)
		if end < len(s) && continuesName(s[end]) {
			b.WriteString(s[:end])
			s = s[end:]
			continue
		}
		b.WriteString(s[:i])
		b.WriteString(repl)
		s = s[end:]
	}
}

func continuesName(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.' || c >= 0x80
}
