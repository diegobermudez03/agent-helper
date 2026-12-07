package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/memsec"
)

// RunState es el estado de una ejecución.
type RunState string

const (
	RunCreated          RunState = "created"
	RunRunning          RunState = "running"
	RunAwaitingApproval RunState = "awaiting_approval"
	// RunAwaitingReply: el texto de PendingPrompt espera a que el usuario lo
	// envíe en el chat del proveedor y la respuesta llegue (sesión asistida).
	RunAwaitingReply RunState = "awaiting_reply"
	RunPaused        RunState = "paused"
	// RunIndeterminate: el resultado de una acción con efectos es desconocido
	// y el usuario debe revisarlo antes de seguir. Nunca se repite sola.
	RunIndeterminate RunState = "indeterminate"
	RunCompleted     RunState = "completed"
	RunCancelled     RunState = "cancelled"
	RunFailed        RunState = "failed"
)

// Terminal indica si la ejecución ya no puede avanzar.
func (s RunState) Terminal() bool {
	return s == RunCompleted || s == RunCancelled || s == RunFailed
}

var runTransitions = map[RunState][]RunState{
	RunCreated:          {RunRunning, RunCancelled, RunFailed},
	RunRunning:          {RunAwaitingApproval, RunAwaitingReply, RunPaused, RunIndeterminate, RunCompleted, RunCancelled, RunFailed},
	RunAwaitingApproval: {RunRunning, RunCancelled},
	RunAwaitingReply:    {RunRunning, RunCancelled},
	RunPaused:           {RunRunning, RunCancelled},
	RunIndeterminate:    {RunRunning, RunCancelled},
}

// CanTransition indica si la máquina de estados permite pasar de from a to.
func CanTransition(from, to RunState) bool {
	return slices.Contains(runTransitions[from], to)
}

// PermissionMode es el modo de permisos de un chat o el global (ADR-0021).
type PermissionMode string

const (
	// PermissionAsk: cambios de archivos, comandos, red y MCP se aprueban.
	PermissionAsk PermissionMode = "ask"
	// PermissionAcceptEdits: los cambios de archivos se aplican solos.
	PermissionAcceptEdits PermissionMode = "accept_edits"
	// PermissionNoAsk: todo se ejecuta sin preguntar.
	PermissionNoAsk PermissionMode = "no_ask"
)

// Valid indica si m es un modo conocido.
func (m PermissionMode) Valid() bool {
	return m == PermissionAsk || m == PermissionAcceptEdits || m == PermissionNoAsk
}

// Chat es la única unidad del producto (ADR-0043): una conversación del
// usuario con su memoria, su carpeta, sus adjuntos, sus reglas y su modo de
// permisos. En un chat web puede ocupar varias conversaciones del proveedor
// seguidas (ADR-0023): Conversation es el número de la actual y
// ConversationBytes el texto enviado y recibido en ella.
type Chat struct {
	ID          string
	Title       string
	TitleSource TitleSource
	Transport   string
	// Workdir es la carpeta de trabajo: "" = aún no tiene (el motor crea
	// la suya al empezar la primera tarea, ChatFolder), WorkdirHome = la
	// carpeta personal, o una ruta absoluta.
	Workdir string
	// OwnWorkdir es la carpeta propia que el motor creó para el chat ("" si
	// aún no la creó). Store.ResetChatWorkdir vuelve a ella.
	OwnWorkdir string
	// Memory es texto libre que mantiene la IA y que el usuario puede
	// editar. MemoryRev sube en cada cambio (0 = nunca se escribió).
	Memory          string
	MemoryRev       int64
	MemoryUpdatedAt time.Time // cero si nunca se escribió
	// MemorySectionTimes es cuándo cambió cada sección de la memoria
	// (memsec.Names); falta la de una sección que no cambió desde
	// TASK-058.
	MemorySectionTimes map[string]time.Time
	// PermissionMode es el modo propio del chat (ADR-0021); vacío = el
	// global (Store.GlobalPermissionMode). Se lee en cada propuesta.
	PermissionMode    PermissionMode
	Conversation      int
	ConversationBytes int
	// Origin dice dónde nació el chat (ADR-0044): OriginPanel u OriginSite.
	Origin    Origin
	CreatedAt time.Time
}

// Origin es dónde nació un chat (ADR-0044).
type Origin string

const (
	// OriginPanel: el chat nació en una conversación vacía del sitio.
	OriginPanel Origin = "panel"
	// OriginSite: el chat nació en una conversación que ya tenía mensajes
	// sin marcas; no sale en "Chats recientes" ni recibe el recordatorio
	// de memoria.
	OriginSite Origin = "site"
)

// WorkdirHome es el valor de Chat.Workdir para la carpeta personal.
const WorkdirHome = "~"

// TitleSource dice quién puso el nombre de un chat.
type TitleSource string

const (
	TitleUser         TitleSource = "user"
	TitleAI           TitleSource = "ai"
	TitleFirstMessage TitleSource = "first_message"
)

// Run es una ejecución. ChatID, Goal, Limits, Context y Workdir no cambian
// después de crearla (la base lo impone con un trigger).
type Run struct {
	ID     string
	ChatID string
	Goal   string
	Limits string // JSON, lo interpreta el paquete run
	// Context es el resumen del trabajo anterior en el chat que acompaña
	// al objetivo en el primer mensaje (vacío si no se pidió).
	Context string
	// Workdir es la ruta absoluta del directorio de trabajo, fijada al crear
	// la ejecución a partir del chat.
	Workdir   string
	State     RunState
	Reason    string
	StepCount int
	Retries   int
	ActiveMs  int64
	FinalText string
	// PendingPrompt es el texto a enviar al chat mientras State es
	// awaiting_reply.
	PendingPrompt string
	// Reply es la respuesta del chat entregada y aún no procesada; el paso
	// que la consume la borra en la misma transacción.
	Reply string
	// Intro es IntroFull si el primer mensaje lleva las instrucciones
	// completas del protocolo, o IntroShort si el chat ya las recibió.
	Intro string
	// OutsideMessages son los mensajes del usuario sin marca en la
	// conversación desde el último con marca al empezar el ciclo (ADR-0044).
	OutsideMessages int
	// Resent: el ciclo siguió en la misma conversación del proveedor pero
	// reenvió las instrucciones completas (Intro es IntroFull) por los
	// mensajes de fuera. Ver SameConversation.
	Resent bool
	// MaxMessageBytes es el tope de cada mensaje al chat web (0 = sin tope).
	MaxMessageBytes int
	// MemoryBaseRev es la revisión de la memoria del chat que vio el
	// ciclo; MemorySavedRev la que guardó (0 = ninguna); MemoryProposal la
	// memoria que propuso la IA y no se guardó porque cambió entretanto.
	MemoryBaseRev  int64
	MemorySavedRev int64
	MemoryProposal string
	// ConversationBudget es el tope de Chat.ConversationBytes con el que el
	// motor abre otra conversación del proveedor (0 = sin tope).
	ConversationBudget int
	// HandoffStep es el StepCount cuyo texto pendiente va a una conversación
	// nueva con el traspaso (-1 = ninguno); HandoffReason dice por qué.
	HandoffStep   int
	HandoffReason string
	// HandoffProvider es, con HandoffReason "switch" (TASK-040, ADR-0034),
	// el proveedor al que pasa el chat con el traspaso; el chat cambia de
	// proveedor cuando ese chat responde.
	HandoffProvider string
	// NotesStep es el StepCount cuyo texto pendiente pide a la IA notas para
	// la conversación siguiente, en la que se cierra (-1 = ninguno;
	// ADR-0026). HandoffNotes son las notas que escribió.
	NotesStep    int
	HandoffNotes string
	// UndoneAt es cuándo el usuario deshizo los cambios de archivos de la
	// tarea (cero = no se deshizo; ADR-0028). UndoResult resume lo revertido
	// (JSON).
	UndoneAt   time.Time
	UndoResult string
	// PaidPlan: el usuario dijo usar un plan de pago del sitio del chat
	// (ADR-0026); en un cambio de sitio, el del sitio nuevo. Solo cuenta para
	// las métricas (ADR-0040): los topes ya están en ConversationBudget.
	PaidPlan   bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
	FinishedAt time.Time // cero si no terminó
}

// SameConversation indica si el ciclo empezó en la conversación del
// proveedor del ciclo anterior del chat: con la intro corta o reenviando
// las instrucciones tras mensajes de fuera (ADR-0044). Lo que dura toda la
// conversación (la guarda de contenido externo) sigue de un ciclo al otro.
func (r Run) SameConversation() bool { return r.Intro == IntroShort || r.Resent }

// NewConversation indica si el texto pendiente del paso actual va a una
// conversación nueva del proveedor.
func (r Run) NewConversation() bool { return r.HandoffStep >= 0 && r.HandoffStep == r.StepCount }

// HandoffSwitch es el motivo de un traspaso que sigue la tarea en otro chat
// web (TASK-040, ADR-0034).
const HandoffSwitch = "switch"

// SwitchProvider es el proveedor al que pasa el chat con el texto pendiente
// del paso actual, o vacío si ese texto no cambia de proveedor.
func (r Run) SwitchProvider() string {
	if !r.NewConversation() || r.HandoffReason != HandoffSwitch {
		return ""
	}
	return r.HandoffProvider
}

// NotesRequest indica si el texto pendiente del paso actual pide a la IA
// notas para la conversación siguiente (ADR-0026).
func (r Run) NotesRequest() bool { return r.NotesStep >= 0 && r.NotesStep == r.StepCount }

// NotesForHandoff son las notas de la IA que lleva el traspaso del paso
// actual: las que escribió justo antes, en la conversación que se cierra.
// Vacío si el traspaso no las tiene.
func (r Run) NotesForHandoff() string {
	if !r.NewConversation() || r.NotesStep < 0 || r.NotesStep != r.HandoffStep-1 {
		return ""
	}
	return r.HandoffNotes
}

// RunEvent es una transición registrada.
type RunEvent struct {
	At     time.Time
	From   RunState
	To     RunState
	Reason string
}

// NewChat son los datos con los que se crea un chat. Workdir: ver
// Chat.Workdir; PermissionMode vacío = el global.
type NewChat struct {
	Title          string
	TitleSource    TitleSource
	Transport      string
	Workdir        string
	PermissionMode PermissionMode
	Origin         Origin // vacío = OriginPanel
}

// CreateChat crea un chat.
func (s *Store) CreateChat(ctx context.Context, n NewChat) (Chat, error) {
	if n.Title == "" {
		return Chat{}, errors.New("store: chat needs a title")
	}
	if n.TitleSource == "" {
		n.TitleSource = TitleUser
	}
	if n.PermissionMode != "" && !n.PermissionMode.Valid() {
		return Chat{}, fmt.Errorf("store: unknown permission mode %q", n.PermissionMode)
	}
	if n.Origin == "" {
		n.Origin = OriginPanel
	}
	if n.Origin != OriginPanel && n.Origin != OriginSite {
		return Chat{}, fmt.Errorf("store: unknown chat origin %q", n.Origin)
	}
	c := Chat{ID: NewID("chat"), Title: n.Title, TitleSource: n.TitleSource, Transport: n.Transport, Workdir: n.Workdir,
		PermissionMode: n.PermissionMode, Conversation: 1, Origin: n.Origin, CreatedAt: time.UnixMilli(s.ms())}
	_, err := s.db.ExecContext(ctx, `INSERT INTO chats (id, title, title_source, transport, workdir, permission_mode, origin, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Title, c.TitleSource, c.Transport, c.Workdir, c.PermissionMode, c.Origin, c.CreatedAt.UnixMilli())
	return c, err
}

// GetChat busca un chat por id.
func (s *Store) GetChat(ctx context.Context, id string) (Chat, error) {
	c, err := scanChat(s.db.QueryRowContext(ctx, `SELECT `+chatCols+` FROM chats WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Chat{}, fmt.Errorf("chat %s: %w", id, ErrNotFound)
	}
	return c, err
}

const chatCols = `id, title, title_source, transport, workdir, own_workdir, memory, memory_rev, memory_updated_at, memory_section_times,
	permission_mode, conversation, conversation_bytes, origin, created_at`

func scanChat(row interface{ Scan(...any) error }, extra ...any) (Chat, error) {
	var c Chat
	var created int64
	var memAt sql.NullInt64
	var times string
	dest := append([]any{&c.ID, &c.Title, &c.TitleSource, &c.Transport, &c.Workdir, &c.OwnWorkdir, &c.Memory, &c.MemoryRev, &memAt, &times,
		&c.PermissionMode, &c.Conversation, &c.ConversationBytes, &c.Origin, &created}, extra...)
	if err := row.Scan(dest...); err != nil {
		return Chat{}, err
	}
	c.CreatedAt = time.UnixMilli(created)
	c.MemorySectionTimes = decodeSectionTimes(times)
	if memAt.Valid {
		c.MemoryUpdatedAt = time.UnixMilli(memAt.Int64)
	}
	return c, nil
}

// RenameChat cambia el nombre de un chat y quién lo puso.
func (s *Store) RenameChat(ctx context.Context, id, title string, source TitleSource) error {
	if title == "" {
		return errors.New("store: chat needs a title")
	}
	return s.updateChat(ctx, id, `title = ?, title_source = ?`, title, source)
}

// SetAITitle pone el nombre que propuso la IA (TASK-069) solo si el chat aún
// lleva el de las primeras palabras del primer mensaje: ni el de la IA ni el
// del usuario se pisan. Devuelve si lo cambió.
func (s *Store) SetAITitle(ctx context.Context, id, title string) (bool, error) {
	if title == "" {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx, `UPDATE chats SET title = ?, title_source = ? WHERE id = ? AND title_source = ?`,
		title, TitleAI, id, TitleFirstMessage)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SetChatOrigin cambia el origen de un chat (ADR-0044): un chat creado antes
// de su primer mensaje (chats.create) es OriginSite si ese mensaje llega
// tras otros escritos a mano.
func (s *Store) SetChatOrigin(ctx context.Context, id string, origin Origin) error {
	if origin != OriginPanel && origin != OriginSite {
		return fmt.Errorf("store: unknown chat origin %q", origin)
	}
	return s.updateChat(ctx, id, `origin = ?`, origin)
}

// SetChatWorkdir cambia la carpeta de las tareas nuevas del chat (ver
// Chat.Workdir). Las tareas ya creadas conservan la suya.
func (s *Store) SetChatWorkdir(ctx context.Context, id, workdir string) error {
	return s.updateChat(ctx, id, `workdir = ?`, workdir)
}

// ResetChatWorkdir devuelve el chat a su carpeta propia (OwnWorkdir), o a
// ninguna si el motor aún no la creó: la crea la siguiente tarea.
func (s *Store) ResetChatWorkdir(ctx context.Context, id string) error {
	return s.updateChat(ctx, id, `workdir = own_workdir`)
}

// ClaimChatWorkdir fija la carpeta propia de un chat que aún no tiene
// carpeta. Devuelve false (sin error) si otro la fijó antes.
func (s *Store) ClaimChatWorkdir(ctx context.Context, id, workdir string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE chats SET workdir = ?, own_workdir = ? WHERE id = ? AND workdir = ''`, workdir, workdir, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// SetChatPermissionMode cambia el modo de permisos propio del chat (vacío =
// el global). Vale desde la siguiente acción que proponga cualquiera de sus
// ejecuciones; las que ya esperan aprobación siguen esperando.
func (s *Store) SetChatPermissionMode(ctx context.Context, id string, mode PermissionMode) error {
	if mode != "" && !mode.Valid() {
		return fmt.Errorf("store: unknown permission mode %q", mode)
	}
	return s.updateChat(ctx, id, `permission_mode = ?`, string(mode))
}

func (s *Store) updateChat(ctx context.Context, id, set string, vals ...any) error {
	res, err := s.db.ExecContext(ctx, `UPDATE chats SET `+set+` WHERE id = ?`, append(vals, id)...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("chat %s: %w", id, ErrNotFound)
	}
	return nil
}

// DeleteChat borra un chat con todas sus tareas, adjuntos y reglas (no toca
// su carpeta).
func (s *Store) DeleteChat(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM chats WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("chat %s: %w", id, ErrNotFound)
	}
	return nil
}

// EffectivePermissionMode es el modo con el que se deciden las acciones del
// chat: el suyo o, si no tiene, el global.
func (s *Store) EffectivePermissionMode(ctx context.Context, c Chat) (PermissionMode, error) {
	if c.PermissionMode != "" {
		return c.PermissionMode, nil
	}
	return s.GlobalPermissionMode(ctx)
}

// ErrMemoryChanged: la memoria cambió desde la revisión que leyó el llamador.
var ErrMemoryChanged = errors.New("chat memory changed since it was read")

// SetMemory reemplaza la memoria del chat si su revisión sigue siendo
// baseRev (compare-and-swap), y devuelve la revisión nueva. Si no, falla con
// ErrMemoryChanged y no escribe: quien edita a mano no pisa lo que la IA
// guardó entretanto, ni al revés.
func (s *Store) SetMemory(ctx context.Context, id, memory string, baseRev int64) (int64, error) {
	var rev int64
	err := s.Update(ctx, func(tx *Tx) error {
		var err error
		rev, err = tx.SetMemory(ctx, id, memory, baseRev)
		return err
	})
	return rev, err
}

// ChatMemory lee la memoria del chat y su revisión dentro de la
// transacción.
func (tx *Tx) ChatMemory(ctx context.Context, id string) (string, int64, error) {
	var mem string
	var rev int64
	err := tx.q.QueryRowContext(ctx, `SELECT memory, memory_rev FROM chats WHERE id = ?`, id).Scan(&mem, &rev)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, fmt.Errorf("chat %s: %w", id, ErrNotFound)
	}
	return mem, rev, err
}

// SetMemory es la versión transaccional de Store.SetMemory. Si devuelve
// ErrMemoryChanged no escribió nada.
func (tx *Tx) SetMemory(ctx context.Context, id, memory string, baseRev int64) (int64, error) {
	var rev int64
	err := tx.q.QueryRowContext(ctx, `SELECT memory_rev FROM chats WHERE id = ?`, id).Scan(&rev)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("chat %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return 0, err
	}
	if rev != baseRev {
		return 0, fmt.Errorf("%w (revision %d, expected %d)", ErrMemoryChanged, rev, baseRev)
	}
	var old, times string
	if err := tx.q.QueryRowContext(ctx, `SELECT memory, memory_section_times FROM chats WHERE id = ?`, id).Scan(&old, &times); err != nil {
		return 0, err
	}
	now := tx.s.ms()
	rev++
	_, err = tx.q.ExecContext(ctx, `UPDATE chats SET memory = ?, memory_rev = ?, memory_updated_at = ?, memory_section_times = ? WHERE id = ?`,
		memory, rev, now, touchSections(times, old, memory, now), id)
	return rev, err
}

// touchSections pone la hora now a las secciones que cambian de old a next
// en el JSON times (memory_section_times).
func touchSections(times, old, next string, now int64) string {
	m := map[string]int64{}
	_ = json.Unmarshal([]byte(times), &m)
	for _, name := range memsec.Diff(old, next) {
		m[name] = now
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func decodeSectionTimes(s string) map[string]time.Time {
	var m map[string]int64
	if json.Unmarshal([]byte(s), &m) != nil || len(m) == 0 {
		return nil
	}
	out := make(map[string]time.Time, len(m))
	for k, v := range m {
		out[k] = time.UnixMilli(v)
	}
	return out
}

func encodeSectionTimes(m map[string]time.Time) string {
	out := make(map[string]int64, len(m))
	for k, v := range m {
		out[k] = v.UnixMilli()
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// NewRun son los datos con los que se crea una ejecución.
type NewRun struct {
	ChatID  string
	Goal    string
	Limits  string
	Context string
	// Workdir es la ruta absoluta (ya resuelta) donde trabaja la ejecución.
	Workdir string
	// Intro: IntroFull (por defecto) o IntroShort.
	Intro string
	// OutsideMessages y Resent: ver Run.
	OutsideMessages int
	Resent          bool
	MaxMessageBytes int
	// MemoryBaseRev es la revisión de la memoria que se entregó con el
	// ciclo. nil = la revisión actual del chat.
	MemoryBaseRev *int64
	// ConversationBudget: ver Run.ConversationBudget.
	ConversationBudget int
	// HandoffReason no vacío: el primer mensaje del ciclo abre una
	// conversación nueva del proveedor (HandoffStep = 0). Con "switch",
	// HandoffProvider es el proveedor al que pasa el chat.
	HandoffReason   string
	HandoffProvider string
	// PaidPlan: ver Run.PaidPlan.
	PaidPlan bool
}

// Valores de Run.Intro.
const (
	IntroFull  = "full"
	IntroShort = "short"
)

// CreateRun crea una ejecución en estado created. Falla con ErrChatBusy si la
// conversación ya tiene una sin terminar, y con ErrNotFound si el chat no
// existe.
func (s *Store) CreateRun(ctx context.Context, n NewRun) (Run, error) {
	now := s.ms()
	r := Run{
		ID: NewID("run"), ChatID: n.ChatID, Goal: n.Goal, Limits: n.Limits, Context: n.Context,
		Workdir: n.Workdir, State: RunCreated, Intro: n.Intro, OutsideMessages: n.OutsideMessages, Resent: n.Resent, MaxMessageBytes: n.MaxMessageBytes,
		ConversationBudget: n.ConversationBudget, HandoffStep: -1, HandoffReason: n.HandoffReason, HandoffProvider: n.HandoffProvider, NotesStep: -1,
		PaidPlan: n.PaidPlan, CreatedAt: time.UnixMilli(now), UpdatedAt: time.UnixMilli(now),
	}
	if n.HandoffReason != "" {
		r.HandoffStep = 0
	}
	if n.Workdir == "" {
		return Run{}, errors.New("store: run needs a workdir")
	}
	if r.Intro == "" {
		r.Intro = IntroFull
	}
	if r.Resent && (r.Intro != IntroFull || r.HandoffReason != "") {
		return Run{}, errors.New("store: a resent intro is a full intro in the same conversation")
	}
	if r.MaxMessageBytes < 0 || r.ConversationBudget < 0 || r.OutsideMessages < 0 {
		return Run{}, errors.New("store: negative message or conversation limit")
	}
	err := s.Update(ctx, func(tx *Tx) error {
		var rev int64
		err := tx.q.QueryRowContext(ctx, `SELECT memory_rev FROM chats WHERE id = ?`, n.ChatID).Scan(&rev)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("chat %s: %w", n.ChatID, ErrNotFound)
		}
		if err != nil {
			return err
		}
		r.MemoryBaseRev = rev
		if n.MemoryBaseRev != nil {
			r.MemoryBaseRev = *n.MemoryBaseRev
		}
		_, err = tx.q.ExecContext(ctx, `INSERT INTO runs (id, chat_id, goal, limits, context, workdir, state, intro, outside_messages, resent,
			max_message_bytes, memory_base_rev, conversation_budget, handoff_step, handoff_reason, handoff_provider, paid_plan, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.ID, r.ChatID, r.Goal, r.Limits, r.Context, r.Workdir, r.State,
			r.Intro, r.OutsideMessages, r.Resent, r.MaxMessageBytes, r.MemoryBaseRev, r.ConversationBudget, r.HandoffStep, r.HandoffReason, r.HandoffProvider, r.PaidPlan, now, now)
		if isUniqueViolation(err) {
			active, _ := tx.activeRun(ctx, n.ChatID)
			return fmt.Errorf("%w (%s)", ErrChatBusy, active)
		}
		if err != nil {
			return err
		}
		return tx.addEvent(ctx, r.ID, "", RunCreated, "")
	})
	return r, err
}

func (tx *Tx) activeRun(ctx context.Context, chatID string) (string, error) {
	var id string
	err := tx.q.QueryRowContext(ctx, `SELECT id FROM runs WHERE chat_id = ? AND state NOT IN ('completed','cancelled','failed')`, chatID).Scan(&id)
	return id, err
}

// ActiveRun devuelve la ejecución sin terminar de la conversación, si hay.
func (s *Store) ActiveRun(ctx context.Context, chatID string) (string, error) {
	id, err := s.direct().activeRun(ctx, chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("active run for chat %s: %w", chatID, ErrNotFound)
	}
	return id, err
}

const runCols = `id, chat_id, goal, limits, context, workdir, state, reason, step_count, retries, active_ms, final_text, pending_prompt, reply,
	intro, outside_messages, resent, max_message_bytes, memory_base_rev, memory_saved_rev, memory_proposal, conversation_budget, handoff_step, handoff_reason,
	handoff_provider, notes_step, handoff_notes, undone_at, undo_result, paid_plan, created_at, updated_at, finished_at`

func scanRun(row interface{ Scan(...any) error }) (Run, error) {
	var r Run
	var created, updated int64
	var finished, undone sql.NullInt64
	err := row.Scan(&r.ID, &r.ChatID, &r.Goal, &r.Limits, &r.Context, &r.Workdir, &r.State, &r.Reason, &r.StepCount,
		&r.Retries, &r.ActiveMs, &r.FinalText, &r.PendingPrompt, &r.Reply,
		&r.Intro, &r.OutsideMessages, &r.Resent, &r.MaxMessageBytes, &r.MemoryBaseRev, &r.MemorySavedRev, &r.MemoryProposal,
		&r.ConversationBudget, &r.HandoffStep, &r.HandoffReason, &r.HandoffProvider, &r.NotesStep, &r.HandoffNotes, &undone, &r.UndoResult, &r.PaidPlan, &created, &updated, &finished)
	if err != nil {
		return Run{}, err
	}
	r.CreatedAt, r.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
	if finished.Valid {
		r.FinishedAt = time.UnixMilli(finished.Int64)
	}
	if undone.Valid {
		r.UndoneAt = time.UnixMilli(undone.Int64)
	}
	return r, nil
}

// ErrAlreadyUndone: los cambios de la tarea ya se deshicieron.
var ErrAlreadyUndone = errors.New("the changes of this task were already undone")

// MarkUndone anota que el usuario deshizo los cambios de una tarea terminada,
// con el resumen result. Falla con ErrAlreadyUndone si ya estaba anotada.
func (s *Store) MarkUndone(ctx context.Context, runID, result string) (Run, error) {
	var out Run
	err := s.Update(ctx, func(tx *Tx) error {
		r, err := tx.GetRun(ctx, runID)
		if err != nil {
			return err
		}
		if !r.UndoneAt.IsZero() {
			return ErrAlreadyUndone
		}
		if !r.State.Terminal() {
			return fmt.Errorf("store: run %s is %s; only a finished task can be undone", runID, r.State)
		}
		now := tx.s.ms()
		if _, err := tx.q.ExecContext(ctx, `UPDATE runs SET undone_at = ?, undo_result = ?, updated_at = ? WHERE id = ? AND undone_at IS NULL`,
			now, result, now, runID); err != nil {
			return err
		}
		out, err = tx.GetRun(ctx, runID)
		return err
	})
	return out, err
}

// GetRun lee una ejecución.
func (s *Store) GetRun(ctx context.Context, id string) (Run, error) {
	return s.direct().GetRun(ctx, id)
}

// GetRun lee una ejecución dentro de la transacción.
func (tx *Tx) GetRun(ctx context.Context, id string) (Run, error) {
	r, err := scanRun(tx.q.QueryRowContext(ctx, `SELECT `+runCols+` FROM runs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, fmt.Errorf("run %s: %w", id, ErrNotFound)
	}
	return r, err
}

// ListRuns devuelve las ejecuciones de una conversación, de la más vieja a la
// más nueva.
func (s *Store) ListRuns(ctx context.Context, chatID string) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runCols+` FROM runs WHERE chat_id = ? ORDER BY created_at, rowid`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveRun guarda los campos mutables de r si el estado guardado sigue siendo
// expect. Si r.State difiere de expect, la transición debe estar permitida y
// se registra en run_events. Al pasar a un estado terminal fija FinishedAt.
func (s *Store) SaveRun(ctx context.Context, r *Run, expect RunState) error {
	return s.Update(ctx, func(tx *Tx) error { return tx.SaveRun(ctx, r, expect) })
}

// SaveRun es la versión transaccional de Store.SaveRun.
func (tx *Tx) SaveRun(ctx context.Context, r *Run, expect RunState) error {
	if r.State != expect && !CanTransition(expect, r.State) {
		return fmt.Errorf("store: run %s: transition %s → %s is not allowed", r.ID, expect, r.State)
	}
	now := tx.s.ms()
	var finished sql.NullInt64
	if r.State.Terminal() {
		if r.FinishedAt.IsZero() {
			r.FinishedAt = time.UnixMilli(now)
		}
		finished = sql.NullInt64{Int64: r.FinishedAt.UnixMilli(), Valid: true}
	}
	res, err := tx.q.ExecContext(ctx, `UPDATE runs SET state = ?, reason = ?, step_count = ?, retries = ?, active_ms = ?,
		final_text = ?, pending_prompt = ?, reply = ?, max_message_bytes = ?, memory_saved_rev = ?, memory_proposal = ?,
		conversation_budget = ?, handoff_step = ?, handoff_reason = ?, handoff_provider = ?, notes_step = ?, handoff_notes = ?, paid_plan = ?, updated_at = ?, finished_at = ? WHERE id = ? AND state = ?`,
		r.State, r.Reason, r.StepCount, r.Retries, r.ActiveMs, r.FinalText, r.PendingPrompt, r.Reply,
		r.MaxMessageBytes, r.MemorySavedRev, r.MemoryProposal, r.ConversationBudget, r.HandoffStep, r.HandoffReason, r.HandoffProvider, r.NotesStep, r.HandoffNotes,
		r.PaidPlan, now, finished, r.ID, expect)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		cur, err := tx.GetRun(ctx, r.ID)
		if err != nil {
			return err
		}
		return &StateChangedError{Entity: "run", ID: r.ID, Want: string(expect), Current: string(cur.State)}
	}
	r.UpdatedAt = time.UnixMilli(now)
	if r.State != expect {
		return tx.addEvent(ctx, r.ID, expect, r.State, r.Reason)
	}
	return nil
}

// ErrReplyRejected: la respuesta no corresponde al texto pendiente (la
// ejecución no espera respuesta, ya recibió una, o es de otro paso).
var ErrReplyRejected = errors.New("reply rejected")

// SetReply guarda la respuesta del chat a la ejecución runID solo si sigue en
// awaiting_reply, en el paso step y sin otra respuesta entregada. Así una
// respuesta repetida (por un reintento del cliente) no se toma como la del
// paso siguiente.
//
// En la misma transacción suma el texto pendiente y la respuesta al tamaño
// de la conversación del proveedor del chat. Si el texto era un traspaso
// (Run.NewConversation), la conversación nueva ya existe: el chat pasa a
// ella, su tamaño empieza en este intercambio y el traspaso queda
// registrado (con el tamaño de las notas de la IA, si las llevó).
func (s *Store) SetReply(ctx context.Context, runID string, step int, reply string) error {
	return s.Update(ctx, func(tx *Tx) error {
		res, err := tx.q.ExecContext(ctx, `UPDATE runs SET reply = ?, updated_at = ?
			WHERE id = ? AND state = ? AND step_count = ? AND reply = ''`,
			reply, tx.s.ms(), runID, RunAwaitingReply, step)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return tx.countExchange(ctx, runID, len(reply))
		}
		cur, err := tx.GetRun(ctx, runID)
		switch {
		case err != nil:
			return err
		case cur.State != RunAwaitingReply:
			return fmt.Errorf("%w: run %s is %s, not %s", ErrReplyRejected, runID, cur.State, RunAwaitingReply)
		case cur.StepCount != step:
			return fmt.Errorf("%w: the pending text is for step %d, not %d", ErrReplyRejected, cur.StepCount, step)
		}
		return fmt.Errorf("%w: run %s already has a reply for step %d", ErrReplyRejected, runID, step)
	})
}

// countExchange suma el texto pendiente de la ejecución y su respuesta
// (replyBytes) a la conversación actual del chat, o abre la siguiente si el
// texto era un traspaso, y registra el mensaje para las métricas (ADR-0040).
func (tx *Tx) countExchange(ctx context.Context, runID string, replyBytes int) error {
	r, err := tx.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	var conv, prev int
	var transport string
	if err := tx.q.QueryRowContext(ctx, `SELECT conversation, conversation_bytes, transport FROM chats WHERE id = ?`, r.ChatID).Scan(&conv, &prev, &transport); err != nil {
		return err
	}
	n := len(r.PendingPrompt) + replyBytes
	if !r.NewConversation() {
		if err := tx.addExchange(ctx, r, transport, replyBytes, ExchangeReply); err != nil {
			return err
		}
		_, err = tx.q.ExecContext(ctx, `UPDATE chats SET conversation_bytes = conversation_bytes + ? WHERE id = ?`, n, r.ChatID)
		return err
	}
	// Un cambio de proveedor (TASK-040): el chat sigue en el otro sitio.
	to, from := r.SwitchProvider(), ""
	if to == transport {
		to = "" // volvió al sitio de siempre antes de que el otro respondiera
	}
	if to != "" {
		from = transport
		transport = to
	}
	if err := tx.addExchange(ctx, r, transport, replyBytes, ExchangeReply); err != nil {
		return err
	}
	if _, err := tx.q.ExecContext(ctx, `UPDATE chats SET conversation = ?, conversation_bytes = ?, transport = ? WHERE id = ?`, conv+1, n, transport, r.ChatID); err != nil {
		return err
	}
	_, err = tx.q.ExecContext(ctx, `INSERT INTO handoffs (chat_id, run_id, step, conversation, reason, prev_bytes, notes_bytes, provider, from_provider, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.ChatID, r.ID, r.StepCount, conv+1, r.HandoffReason, prev, len(r.NotesForHandoff()), to, from, tx.s.ms())
	return err
}

// Handoff es un traspaso a una conversación nueva del proveedor que llegó a
// hacerse (el chat respondió al texto del traspaso).
type Handoff struct {
	Step         int // StepCount del texto del traspaso (0 = primer mensaje del ciclo)
	Conversation int // número de la conversación nueva
	Reason       string
	PrevBytes    int // tamaño de la conversación anterior
	NotesBytes   int // tamaño de las notas de la IA que llevó (0 = sin notas)
	// Provider y FromProvider: en un cambio de proveedor (TASK-040), a cuál
	// pasó el chat y de cuál venía (vacíos si siguió en el mismo sitio).
	Provider     string
	FromProvider string
	At           time.Time
}

// Handoffs devuelve los traspasos de una ejecución en orden.
func (s *Store) Handoffs(ctx context.Context, runID string) ([]Handoff, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT step, conversation, reason, prev_bytes, notes_bytes, provider, from_provider, created_at FROM handoffs WHERE run_id = ? ORDER BY id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Handoff
	for rows.Next() {
		var h Handoff
		var at int64
		if err := rows.Scan(&h.Step, &h.Conversation, &h.Reason, &h.PrevBytes, &h.NotesBytes, &h.Provider, &h.FromProvider, &at); err != nil {
			return nil, err
		}
		h.At = time.UnixMilli(at)
		out = append(out, h)
	}
	return out, rows.Err()
}

func (tx *Tx) addEvent(ctx context.Context, runID string, from, to RunState, reason string) error {
	_, err := tx.q.ExecContext(ctx, `INSERT INTO run_events (run_id, at, from_state, to_state, reason) VALUES (?, ?, ?, ?, ?)`,
		runID, tx.s.ms(), from, to, reason)
	return err
}

// Events devuelve las transiciones de una ejecución en orden.
func (s *Store) Events(ctx context.Context, runID string) ([]RunEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT at, from_state, to_state, reason FROM run_events WHERE run_id = ? ORDER BY id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunEvent
	for rows.Next() {
		var e RunEvent
		var at int64
		if err := rows.Scan(&at, &e.From, &e.To, &e.Reason); err != nil {
			return nil, err
		}
		e.At = time.UnixMilli(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ChatSummary es un chat con su ejecución sin terminar, si la tiene, y su
// última actividad (la última tarea creada o actualizada, o su creación).
type ChatSummary struct {
	Chat
	ActiveRunID    string
	ActiveRunState RunState
	LastActivity   time.Time
	Runs           int
}

// ListChats devuelve los chats, del de actividad más reciente al más viejo,
// cada uno con su ejecución sin terminar (si hay). limit <= 0 = todos. Sin
// includeSite, solo los de origen OriginPanel (ADR-0044).
func (s *Store) ListChats(ctx context.Context, limit int, includeSite bool) ([]ChatSummary, error) {
	if limit <= 0 {
		limit = -1
	}
	where := ` WHERE c.origin = 'panel'`
	if includeSite {
		where = ""
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+prefixCols("c.", chatCols)+`,
			coalesce((SELECT r.id FROM runs r WHERE r.chat_id = c.id AND r.state NOT IN ('completed','cancelled','failed')), ''),
			coalesce((SELECT r.state FROM runs r WHERE r.chat_id = c.id AND r.state NOT IN ('completed','cancelled','failed')), ''),
			max(c.created_at, coalesce((SELECT max(r.updated_at) FROM runs r WHERE r.chat_id = c.id), 0)) AS last,
			(SELECT count(*) FROM runs r WHERE r.chat_id = c.id)
		FROM chats c`+where+` ORDER BY last DESC, c.rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatSummary{}
	for rows.Next() {
		var c ChatSummary
		var last int64
		chat, err := scanChat(rows, &c.ActiveRunID, &c.ActiveRunState, &last, &c.Runs)
		if err != nil {
			return nil, err
		}
		c.Chat, c.LastActivity = chat, time.UnixMilli(last)
		out = append(out, c)
	}
	return out, rows.Err()
}

// prefixCols antepone p a cada columna de la lista cols.
func prefixCols(p, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = p + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}

// RunsInState devuelve las ejecuciones en alguno de los estados dados, de la
// más vieja a la más nueva.
func (s *Store) RunsInState(ctx context.Context, states ...RunState) ([]Run, error) {
	if len(states) == 0 {
		return nil, nil
	}
	args := make([]any, len(states))
	for i, st := range states {
		args[i] = st
	}
	q := `SELECT ` + runCols + ` FROM runs WHERE state IN (?` + strings.Repeat(",?", len(states)-1) + `) ORDER BY created_at, rowid`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Counts resume la base para el informe para soporte: cuántos chats hay y
// cuántas ejecuciones en cada estado.
func (s *Store) Counts(ctx context.Context) (chats int, runs map[RunState]int, err error) {
	if err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM chats`).Scan(&chats); err != nil {
		return 0, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT state, count(*) FROM runs GROUP BY state`)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	runs = map[RunState]int{}
	for rows.Next() {
		var st RunState
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return 0, nil, err
		}
		runs[st] = n
	}
	return chats, runs, rows.Err()
}

// RecentGoals devuelve los pedidos de las últimas n ejecuciones (para que el
// informe para soporte los quite si un error los copió).
func (s *Store) RecentGoals(ctx context.Context, n int) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT goal FROM runs ORDER BY created_at DESC, rowid DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// SetChatTransport cambia el proveedor de un chat que aún no tiene ciclos
// (TASK-040). Con ciclos, el cambio llega con el traspaso (Run.SwitchProvider).
// FreshConversation pasa el chat a una conversación nueva del proveedor que
// el usuario abrió él mismo (una tarea con fresh_conversation sin traspaso,
// p. ej. al volver a un chat desde "Chats recientes"): su tamaño empieza en
// cero, para que no herede el de la conversación anterior.
func (s *Store) FreshConversation(ctx context.Context, chatID string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE chats SET conversation = conversation + 1, conversation_bytes = 0 WHERE id = ?`, chatID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("chat %s: %w", chatID, ErrNotFound)
	}
	return nil
}

func (s *Store) SetChatTransport(ctx context.Context, chatID, transport string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE chats SET transport = ? WHERE id = ?`, transport, chatID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("chat %s: %w", chatID, ErrNotFound)
	}
	return nil
}
