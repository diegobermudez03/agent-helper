// Package run es el bucle de ejecución del agente: pide un turno al modelo,
// lo valida contra el contrato, ejecuta las herramientas y persiste cada
// transición en el store.
//
// Estados de una ejecución (store.RunState):
//
//	created → running → completed
//	             │  ↘ failed (límites)
//	             ├─→ awaiting_approval → running   (decisión sobre un parche o un comando)
//	             ├─→ awaiting_reply → running      (respuesta del chat web, sesión asistida)
//	             ├─→ paused → running              (contrato o error del modelo)
//	             └─→ indeterminate → running       (el usuario confirma un resultado)
//	cualquiera no terminal → cancelled
//
// Garantías ante cortes (cancelación, Ctrl-C, kill -9):
//
//   - Cada respuesta del modelo se guarda con sus acciones antes de ejecutar
//     ninguna, así que al reanudar no se vuelve a pedir el mismo turno.
//   - Cada acción pasa a started antes de ejecutarse (write-ahead) y a done con
//     su resultado después. Una acción done nunca se repite: el modelo recibe
//     el resultado guardado.
//   - Una acción encontrada en started se resuelve así: las herramientas de
//     solo lectura se vuelven a ejecutar; apply_patch se reconcilia con el
//     disco (contenido nuevo = aplicado, versión base = se aplica entonces,
//     otra cosa = indeterminado); las herramientas con tools.Effect
//     (delete_path, move_path, http_request) preguntan a su Status lo mismo;
//     cualquier otra herramienta con efectos (run_command incluido) queda
//     indeterminada hasta que el usuario confirme qué pasó: nunca se repite
//     sola.
//   - Las aprobaciones se guardan: una propuesta aprobada o rechazada no se
//     vuelve a preguntar.
//   - Si el modo de permisos del proyecto aprueba una propuesta sola
//     (ADR-0021), queda guardada como approved, con su plan y AutoApproved,
//     antes de ejecutarse: igual que una aprobación del usuario.
package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/memsec"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// PatchTool y CommandTool pasan por propuesta y, según el modo de permisos del
// proyecto, por la aprobación del usuario (ADR-0021, NeedsApproval). Las
// herramientas con tools.Definition.Effect siguen el mismo camino.
const (
	PatchTool   = "apply_patch"
	CommandTool = command.Tool
)

// Motivos de parada (prefijo de store.Run.Reason).
const (
	ReasonLimitSteps = "limit_steps"
	ReasonLimitTime  = "limit_time"
	ReasonLimitSize  = "limit_size"
	ReasonContract   = "contract"
	ReasonModelError = "model_error"
	ReasonUnknown    = "unknown_outcome"
	ReasonApproval   = "approval"
	ReasonReply      = "awaiting_reply"
	ReasonCancelled  = "cancelled_by_user"
	// ReasonUserTookOver: la persona escribió en el chat a mano durante la
	// tarea y la extensión la detuvo (ADR-0044).
	ReasonUserTookOver = "user_took_over"
)

// maxStoredInvalidRaw recorta lo que se guarda (y se reenvía) de una
// respuesta que no cumplió el contrato.
const maxStoredInvalidRaw = 4 << 10

// Errores del runner.
var (
	// ErrBusy: la ejecución ya avanza en este proceso.
	ErrBusy = errors.New("run is already being driven")
	// ErrFinished: la ejecución terminó y no admite la operación.
	ErrFinished = errors.New("run is finished")
	// ErrWrongState: la operación no corresponde al estado actual.
	ErrWrongState = errors.New("wrong state")
)

// Patcher es lo que el bucle necesita para apply_patch. *workspace.Workspace
// lo cumple.
type Patcher interface {
	ProposePatch(ctx context.Context, a workspace.PatchArgs) (*workspace.Proposal, error)
	ApplyPatch(ctx context.Context, p *workspace.Proposal) (string, error)
	PatchStatus(ctx context.Context, p *workspace.Proposal) (workspace.PatchState, error)
}

// Commander es lo que el bucle necesita para run_command. *command.Runner
// lo cumple.
type Commander interface {
	Prepare(a command.Args) (*command.Plan, error)
	Run(ctx context.Context, p *command.Plan) (tools.Output, error)
}

// Env son las herramientas de un proyecto, abiertas para una ejecución.
type Env struct {
	Tools *tools.Registry
	// Patcher maneja apply_patch. Si es nil, apply_patch se ejecuta como una
	// herramienta más del registro.
	Patcher Patcher
	// Commander maneja run_command: cada comando espera la aprobación del
	// usuario (según el modo de permisos) y empieza en la carpeta del
	// proyecto o en su cwd. Si es nil,
	// run_command se ejecuta como una herramienta más del registro.
	Commander Commander
	// Notices devuelve, una sola vez, los avisos del motor para la IA que
	// no son de una acción (un proceso en segundo plano terminó solo o lo
	// detuvo el usuario, TASK-054). Van en el siguiente resultado. Puede
	// ser nil.
	Notices func() string
	// Background describe los procesos en segundo plano que siguen vivos de
	// la ejecución, uno por elemento, para el estado del traspaso
	// (TASK-058). Puede ser nil.
	Background func() []string
	Close      func() error
}

// Config configura el Runner.
type Config struct {
	Store *store.Store
	// Model atiende todas las ejecuciones, salvo que ModelFor esté definido.
	Model model.Model
	// ModelFor elige el modelo de cada ejecución (por ejemplo, el proveedor
	// de su chat). Se consulta en cada Resume.
	ModelFor func(ctx context.Context, r store.Run) (model.Model, error)
	// OpenEnv abre las herramientas en el directorio al que está fijada la
	// ejecución (run.Workdir, que sale de la base, no del llamador).
	OpenEnv func(ctx context.Context, run store.Run) (*Env, error)
	// Home es el directorio de las ejecuciones de un proyecto sin carpeta
	// elegida. Vacío = os.UserHomeDir().
	Home string
	// HandoffContext arma el contexto del proyecto (memoria y tareas
	// anteriores) que lleva el traspaso a una conversación nueva del chat
	// web (ADR-0023). nil = el contexto con que empezó la ejecución.
	HandoffContext func(ctx context.Context, r store.Run) (string, error)
	// HostEnv devuelve la descripción del equipo para las instrucciones del
	// chat web (TASK-042). nil o "" = sin descripción.
	HostEnv func() string
	// OnEvent recibe el progreso. Puede ser nil. Se llama de forma síncrona.
	OnEvent func(Event)
	Now     func() time.Time
}

// EventKind clasifica los eventos de progreso.
type EventKind string

const (
	EventState          EventKind = "state"
	EventModelTurn      EventKind = "model_turn"
	EventContractError  EventKind = "contract_error"
	EventActionStarted  EventKind = "action_started"
	EventActionDone     EventKind = "action_done"
	EventApprovalNeeded EventKind = "approval_needed"
	// EventAutoApproved: el modo de permisos del proyecto aprobó la acción.
	EventAutoApproved EventKind = "auto_approved"
	// EventMemoryReminder: la respuesta final no trajo "memory" tras cambiar
	// archivos y el motor se lo recordó a la IA (ADR-0026).
	EventMemoryReminder EventKind = "memory_reminder"
)

// NeedsApproval dice si una acción de la clase c espera la aprobación del
// usuario en el modo m (tabla de ADR-0021). La lectura nunca la necesita; un
// modo desconocido se trata como Preguntar.
func NeedsApproval(m store.PermissionMode, c tools.Class) bool {
	switch c {
	case tools.ClassRead:
		return false
	case tools.ClassConnector:
		return true // añadir un conector, en cualquier modo (ADR-0041)
	case tools.ClassFileChange:
		return m != store.PermissionAcceptEdits && m != store.PermissionNoAsk
	}
	return m != store.PermissionNoAsk // comando, red, MCP y clases desconocidas
}

// Event es una notificación de progreso.
type Event struct {
	Kind   EventKind
	Run    store.Run
	Action *store.Action
	Result *protocol.ToolResult
	Text   string
}

// Runner conduce ejecuciones. Una ejecución avanza en un solo lugar a la vez
// dentro del proceso.
type Runner struct {
	cfg  Config
	mu   sync.Mutex
	live map[string]context.CancelFunc
	// hook simula cortes en pruebas: si devuelve error, el driver se detiene
	// ahí sin persistir nada más, como si el proceso muriera.
	hook func(point string) error
}

// New crea un Runner.
func New(cfg Config) *Runner {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Runner{cfg: cfg, live: map[string]context.CancelFunc{}}
}

// StartRequest crea una ejecución.
type StartRequest struct {
	ChatID string
	Goal   string
	// Context acompaña al objetivo en el primer mensaje (p. ej. el resumen
	// del trabajo anterior en el chat). Opcional.
	Context string
	Limits  Limits // los campos en cero toman DefaultLimits
	// Workdir fija el directorio de trabajo. Vacío = el del chat (ver
	// Runner.ChatWorkdir).
	Workdir string
	// Intro: store.IntroFull (por defecto) o store.IntroShort, si el chat
	// web ya recibió las instrucciones del protocolo en un ciclo anterior.
	Intro string
	// OutsideMessages y Resent: ver store.Run (ADR-0044). Resent va con
	// Intro store.IntroFull: el ciclo sigue en la conversación de antes
	// pero con las instrucciones completas.
	OutsideMessages int
	Resent          bool
	// MaxMessageBytes es el tope de cada mensaje a un chat web (0 = sin tope).
	MaxMessageBytes int
	// MemoryBaseRev es la revisión de la memoria del chat entregada con
	// el ciclo (en Context). nil = la revisión actual.
	MemoryBaseRev *int64
	// ConversationBudget es el tamaño de la conversación del proveedor con
	// el que el motor pasa a una nueva con un traspaso (0 = nunca).
	ConversationBudget int
	// HandoffReason no vacío: el primer mensaje abre una conversación nueva
	// del proveedor (ver HandoffBudget y compañía). Con HandoffSwitch,
	// HandoffProvider es el proveedor al que pasa el chat.
	HandoffReason   string
	HandoffProvider string
	// PaidPlan: el usuario usa un plan de pago del sitio (solo métricas,
	// ADR-0040; los topes van en ConversationBudget).
	PaidPlan bool
}

// Motivos de un traspaso a una conversación nueva (ADR-0023).
const (
	// HandoffBudget: la conversación llegó al tamaño que admite el proveedor.
	HandoffBudget = "budget"
	// HandoffProvider: el chat avisó que la conversación llegó a su límite.
	HandoffProvider = "provider"
	// HandoffUser: el usuario pidió seguir en una conversación nueva.
	HandoffUser = "user"
	// HandoffSwitch: el usuario siguió la tarea en otro chat web (otro
	// proveedor), p. ej. porque el de antes llegó a su límite de uso
	// (TASK-040, ADR-0034).
	HandoffSwitch = store.HandoffSwitch
)

// ValidHandoffReason indica si r es un motivo conocido.
func ValidHandoffReason(r string) bool {
	return r == HandoffBudget || r == HandoffProvider || r == HandoffUser || r == HandoffSwitch
}

// MinMessageBytes es el tope más bajo al que se puede reducir el tamaño de
// los mensajes a un chat web.
const MinMessageBytes = 4000

// Create registra una ejecución nueva sin avanzarla. Falla con
// store.ErrChatBusy si el chat tiene otra sin terminar.
func (r *Runner) Create(ctx context.Context, req StartRequest) (store.Run, error) {
	if strings.TrimSpace(req.Goal) == "" {
		return store.Run{}, errors.New("run: empty goal")
	}
	l := req.Limits.withDefaults()
	if err := l.Validate(); err != nil {
		return store.Run{}, err
	}
	raw, _ := json.Marshal(l)
	workdir := req.Workdir
	if workdir == "" {
		c, err := r.cfg.Store.GetChat(ctx, req.ChatID)
		if err != nil {
			return store.Run{}, err
		}
		if workdir, err = r.ChatWorkdir(ctx, c); err != nil {
			return store.Run{}, err
		}
	}
	if req.HandoffReason != "" && !ValidHandoffReason(req.HandoffReason) {
		return store.Run{}, fmt.Errorf("run: unknown handoff reason %q", req.HandoffReason)
	}
	if (req.HandoffReason == HandoffSwitch) != (req.HandoffProvider != "") {
		return store.Run{}, errors.New("run: a provider switch needs the new provider, and only a switch takes one")
	}
	if req.MaxMessageBytes != 0 && req.MaxMessageBytes < MinMessageBytes {
		return store.Run{}, fmt.Errorf("run: max message size %d is below %d", req.MaxMessageBytes, MinMessageBytes)
	}
	run, err := r.cfg.Store.CreateRun(ctx, store.NewRun{ChatID: req.ChatID, Goal: req.Goal,
		Limits: string(raw), Context: strings.TrimSpace(req.Context), Workdir: workdir,
		Intro: req.Intro, OutsideMessages: req.OutsideMessages, Resent: req.Resent, MaxMessageBytes: req.MaxMessageBytes, MemoryBaseRev: req.MemoryBaseRev,
		ConversationBudget: req.ConversationBudget, HandoffReason: req.HandoffReason, HandoffProvider: req.HandoffProvider,
		PaidPlan: req.PaidPlan})
	if err == nil {
		r.emit(Event{Kind: EventState, Run: run})
	}
	return run, err
}

// Start crea la ejecución y la avanza (ver Resume).
func (r *Runner) Start(ctx context.Context, req StartRequest) (store.Run, error) {
	run, err := r.Create(ctx, req)
	if err != nil {
		return run, err
	}
	return r.Resume(ctx, run.ID)
}

// Resume avanza la ejecución hasta que termina o necesita al usuario, y
// devuelve su estado en ese punto: completed, failed, cancelled,
// awaiting_approval, paused o indeterminate. Sirve igual tras un reinicio del
// proceso. Si ctx se cancela, la ejecución queda en running (reanudable) y se
// devuelve el error del contexto.
func (r *Runner) Resume(ctx context.Context, runID string) (store.Run, error) {
	ctx, release, err := r.claim(ctx, runID)
	if err != nil {
		return store.Run{}, err
	}
	defer release()
	run, err := r.cfg.Store.GetRun(ctx, runID)
	if err != nil || run.State.Terminal() {
		return run, err
	}
	limits, err := parseLimits(run.Limits)
	if err != nil {
		return run, err
	}
	env, err := r.cfg.OpenEnv(ctx, run)
	if err != nil {
		return run, fmt.Errorf("run: open working folder of %s: %w", run.ID, err)
	}
	if env.Close != nil {
		defer env.Close()
	}
	if !env.Tools.Has(ReadMoreTool) {
		if err := env.Tools.Register(r.readMoreDef(run.ID, env.Tools)); err != nil {
			return run, err
		}
	}
	if !env.Tools.Has(ReadOutputTool) {
		if err := env.Tools.Register(r.readOutputDef(run.ID)); err != nil {
			return run, err
		}
	}
	if !env.Tools.Has(HelpTool) {
		if err := env.Tools.Register(helpDef(env.Tools)); err != nil {
			return run, err
		}
	}
	for _, h := range []struct {
		name   string
		hidden bool
	}{{HistoryTool, false}, {OldHistoryTool, true}} {
		if !env.Tools.Has(h.name) {
			if err := env.Tools.Register(r.historyDef(run, h.name, h.hidden)); err != nil {
				return run, err
			}
		}
	}
	m := r.cfg.Model
	if r.cfg.ModelFor != nil {
		if m, err = r.cfg.ModelFor(ctx, run); err != nil {
			return run, fmt.Errorf("run: model for %s: %w", run.ID, err)
		}
	}
	if m == nil {
		return run, errors.New("run: no model configured")
	}
	d := &driver{r: r, st: r.cfg.Store, run: run, env: env, model: m, limits: limits, bg: context.WithoutCancel(ctx)}
	return d.drive(ctx)
}

// Cancel cancela la ejecución (desde cualquier estado no terminal) y detiene
// el driver si está activo en este proceso. Una acción en curso termina de
// registrarse con su resultado real.
func (r *Runner) Cancel(ctx context.Context, runID string) (store.Run, error) {
	return r.CancelAs(ctx, runID, ReasonCancelled)
}

// CancelAs es Cancel con el motivo que queda en la ejecución
// (ReasonCancelled o ReasonUserTookOver).
func (r *Runner) CancelAs(ctx context.Context, runID, reason string) (store.Run, error) {
	if reason != ReasonCancelled && reason != ReasonUserTookOver {
		return store.Run{}, fmt.Errorf("run: unknown cancel reason %q", reason)
	}
	for range 10 {
		run, err := r.cfg.Store.GetRun(ctx, runID)
		if err != nil {
			return run, err
		}
		if run.State.Terminal() {
			return run, fmt.Errorf("%w (%s)", ErrFinished, run.State)
		}
		expect := run.State
		run.State, run.Reason = store.RunCancelled, reason
		run.PendingPrompt, run.Reply = "", ""
		err = r.cfg.Store.SaveRun(ctx, &run, expect)
		if _, changed := store.AsStateChanged(err); changed {
			continue // el driver cambió el estado entretanto; reintentar
		}
		if err != nil {
			return run, err
		}
		r.mu.Lock()
		if cancel, ok := r.live[runID]; ok {
			cancel()
		}
		r.mu.Unlock()
		r.emit(Event{Kind: EventState, Run: run})
		return run, nil
	}
	return store.Run{}, errors.New("run: cancel kept racing with state changes")
}

// Reply entrega la respuesta del chat al texto pendiente del paso step (el
// StepCount de la ejecución cuando quedó en awaiting_reply). La ejecución
// sigue en awaiting_reply hasta el siguiente Resume, que la procesa con el
// contrato como cualquier respuesta del modelo. Falla con ErrWrongState si
// la ejecución no espera respuesta, si ya recibió una o si step no coincide.
func (r *Runner) Reply(ctx context.Context, runID string, step int, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("run: empty reply")
	}
	err := r.cfg.Store.SetReply(ctx, runID, step, text)
	if errors.Is(err, store.ErrReplyRejected) {
		return fmt.Errorf("%w: %v", ErrWrongState, err)
	}
	return err
}

// MessageTooLong registra que el chat web rechazó por largo el texto
// pendiente del paso step: baja el tope de mensaje de la ejecución (a la
// mitad del menor entre el tope y el texto rechazado, sin bajar de
// MinMessageBytes) y la deja en running para que el siguiente Resume arme el
// texto otra vez, recortando los resultados. Devuelve el tope nuevo. El
// primer mensaje del ciclo no se puede partir: falla con ErrWrongState, como
// cuando el tope ya está en el mínimo. Si el texto rechazado pedía notas a la
// IA (ADR-0026), la conversación ya no admite más: el tope no cambia y el
// texto pasa a ser el traspaso, sin notas.
func (r *Runner) MessageTooLong(ctx context.Context, runID string, step int) (int, error) {
	run, err := r.cfg.Store.GetRun(ctx, runID)
	if err != nil {
		return 0, err
	}
	if run.State != store.RunAwaitingReply || run.StepCount != step || run.Reply != "" {
		return 0, fmt.Errorf("%w: run %s is not waiting for the reply to step %d", ErrWrongState, runID, step)
	}
	if run.StepCount == 0 {
		return 0, fmt.Errorf("%w: the first message of a cycle cannot be split; shorten the request", ErrWrongState)
	}
	if run.NotesRequest() {
		expect, rejected := run.State, run
		run.NotesStep, run.HandoffStep, run.HandoffReason, run.PendingPrompt = -1, step, HandoffBudget, ""
		run.State, run.Reason = store.RunRunning, fmt.Sprintf("new_conversation: step %d (the chat rejected the notes request; continuing without notes)", step+1)
		if err := r.saveTooLong(ctx, rejected, &run, expect); err != nil {
			if _, changed := store.AsStateChanged(err); changed {
				return 0, fmt.Errorf("%w: %v", ErrWrongState, err)
			}
			return 0, err
		}
		r.emit(Event{Kind: EventState, Run: run})
		return run.MaxMessageBytes, nil
	}
	cur := len(run.PendingPrompt)
	if run.MaxMessageBytes > 0 {
		cur = min(cur, run.MaxMessageBytes)
	}
	next := max(cur/2, MinMessageBytes)
	if run.MaxMessageBytes > 0 && next >= run.MaxMessageBytes {
		return 0, fmt.Errorf("%w: messages are already at the minimum size (%d bytes)", ErrWrongState, run.MaxMessageBytes)
	}
	expect, rejected := run.State, run
	run.MaxMessageBytes, run.PendingPrompt = next, ""
	run.State, run.Reason = store.RunRunning, fmt.Sprintf("message_too_long: step %d, new limit %d bytes", step+1, next)
	if err := r.saveTooLong(ctx, rejected, &run, expect); err != nil {
		if _, changed := store.AsStateChanged(err); changed {
			return 0, fmt.Errorf("%w: %v", ErrWrongState, err)
		}
		return 0, err
	}
	r.emit(Event{Kind: EventState, Run: run})
	return next, nil
}

// saveTooLong guarda run y registra, en la misma transacción, el mensaje que
// el sitio rechazó por largo (rejected, la ejecución con ese texto pendiente)
// para las métricas (ADR-0040).
func (r *Runner) saveTooLong(ctx context.Context, rejected store.Run, run *store.Run, expect store.RunState) error {
	return r.cfg.Store.Update(ctx, func(tx *store.Tx) error {
		if err := tx.AddTooLong(ctx, rejected); err != nil {
			return err
		}
		return tx.SaveRun(ctx, run, expect)
	})
}

// NewConversation pasa el texto pendiente del paso step a una conversación
// nueva del chat web, con un traspaso (ADR-0023): la extensión lo pide cuando
// el chat avisa que la conversación llegó a su límite o cuando el usuario
// quiere seguir en otra. Deja la ejecución en running para que el siguiente
// Resume arme el texto del traspaso. Si el texto pendiente pedía notas a la
// IA (ADR-0026), se deja de pedirlas: el traspaso sale sin ellas. Falla con
// ErrWrongState si la ejecución no espera la respuesta de ese paso, si ya la
// recibió o si ese texto ya iba a una conversación nueva.
func (r *Runner) NewConversation(ctx context.Context, runID string, step int, reason string) error {
	if !ValidHandoffReason(reason) || reason == HandoffSwitch {
		return fmt.Errorf("run: unknown handoff reason %q", reason)
	}
	return r.handoff(ctx, runID, step, reason, nil)
}

// Switch son los datos del chat web al que pasa una tarea (TASK-040).
type Switch struct {
	// Provider es el proveedor nuevo ("assisted:<sitio>").
	Provider string
	// MaxMessageBytes y ConversationBudget son los topes de ese sitio: los
	// del anterior (y lo que bajaron sus rechazos por largo) no valen ahí.
	MaxMessageBytes    int
	ConversationBudget int
	// PaidPlan: el usuario usa un plan de pago de ese sitio (métricas).
	PaidPlan bool
}

// SwitchProvider sigue la tarea en otro chat web (TASK-040, ADR-0034): el
// texto pendiente del paso step pasa a ser un traspaso a una conversación
// nueva de sw.Provider, con los topes de ese sitio. El chat cambia de
// proveedor cuando el chat nuevo responde al traspaso. A diferencia de
// NewConversation, vale aunque el texto ya fuera un traspaso (p. ej. el sitio
// llegó a su límite mientras se abría la conversación nueva). El motivo de
// un traspaso que se reemplaza se pierde: el texto nuevo explica el cambio de
// chat.
func (r *Runner) SwitchProvider(ctx context.Context, runID string, step int, sw Switch) error {
	if sw.Provider == "" {
		return errors.New("run: a provider switch needs the new provider")
	}
	if sw.MaxMessageBytes != 0 && sw.MaxMessageBytes < MinMessageBytes {
		return fmt.Errorf("run: max message size %d is below %d", sw.MaxMessageBytes, MinMessageBytes)
	}
	return r.handoff(ctx, runID, step, HandoffSwitch, &sw)
}

func (r *Runner) handoff(ctx context.Context, runID string, step int, reason string, sw *Switch) error {
	run, err := r.cfg.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run.State != store.RunAwaitingReply || run.StepCount != step || run.Reply != "" {
		return fmt.Errorf("%w: run %s is not waiting for the reply to step %d", ErrWrongState, runID, step)
	}
	if sw == nil && run.NewConversation() {
		return fmt.Errorf("%w: the pending text already opens a new conversation", ErrWrongState)
	}
	expect := run.State
	if run.NotesRequest() {
		run.NotesStep = -1
	}
	run.HandoffStep, run.HandoffReason, run.HandoffProvider, run.PendingPrompt = step, reason, "", ""
	run.State, run.Reason = store.RunRunning, fmt.Sprintf("new_conversation: step %d (%s)", step+1, reason)
	if sw != nil {
		run.HandoffProvider, run.MaxMessageBytes, run.ConversationBudget, run.PaidPlan = sw.Provider, sw.MaxMessageBytes, sw.ConversationBudget, sw.PaidPlan
		run.Reason = fmt.Sprintf("new_conversation: step %d (%s to %s)", step+1, reason, sw.Provider)
	}
	if err := r.cfg.Store.SaveRun(ctx, &run, expect); err != nil {
		if _, changed := store.AsStateChanged(err); changed {
			return fmt.Errorf("%w: %v", ErrWrongState, err)
		}
		return err
	}
	r.emit(Event{Kind: EventState, Run: run})
	return nil
}

// Awaiting devuelve las acciones que esperan aprobación.
func (r *Runner) Awaiting(ctx context.Context, runID string) ([]store.Action, error) {
	return r.actionsIn(ctx, runID, store.ActionAwaitingApproval)
}

// Indeterminate devuelve las acciones cuyo resultado hay que confirmar.
func (r *Runner) Indeterminate(ctx context.Context, runID string) ([]store.Action, error) {
	return r.actionsIn(ctx, runID, store.ActionIndeterminate)
}

func (r *Runner) actionsIn(ctx context.Context, runID string, s store.ActionState) ([]store.Action, error) {
	all, err := r.cfg.Store.Actions(ctx, runID)
	if err != nil {
		return nil, err
	}
	var out []store.Action
	for _, a := range all {
		if a.State == s {
			out = append(out, a)
		}
	}
	return out, nil
}

// ProposalOf decodifica la propuesta guardada de una acción apply_patch.
func ProposalOf(a store.Action) (*workspace.Proposal, error) {
	if a.Tool != PatchTool || a.Proposal == "" {
		return nil, fmt.Errorf("run: action %s has no proposal", a.ID)
	}
	var p workspace.Proposal
	if err := json.Unmarshal([]byte(a.Proposal), &p); err != nil {
		return nil, fmt.Errorf("run: action %s: proposal: %w", a.ID, err)
	}
	return &p, nil
}

// CommandPlanOf decodifica el plan guardado de una acción run_command.
func CommandPlanOf(a store.Action) (*command.Plan, error) {
	if a.Tool != CommandTool || a.Proposal == "" {
		return nil, fmt.Errorf("run: action %s has no command plan", a.ID)
	}
	var p command.Plan
	if err := json.Unmarshal([]byte(a.Proposal), &p); err != nil {
		return nil, fmt.Errorf("run: action %s: command plan: %w", a.ID, err)
	}
	return &p, nil
}

// commandRejected y actionRejected son lo que recibe el modelo cuando el
// usuario no aprueba un comando u otra acción con efectos. Si el usuario
// escribió un motivo, va en el campo reason del resultado.
const (
	commandRejected = "The user rejected this command, so it did not run. Do not run it again or a variant of it: take a clearly different way, or ask in your final answer how to go on."
	actionRejected  = "The user rejected this action, so it did not happen. Do not repeat it or a variant of it: take a clearly different way, or ask in your final answer how to go on."
)

// MaxReasonChars es el largo máximo del motivo de un rechazo.
const MaxReasonChars = 500

// Decide registra la decisión del usuario sobre una propuesta (parche,
// comando u otra acción con efectos). reason es el motivo opcional de un
// rechazo: le llega a la IA con el resultado (TASK-051). La ejecución sigue
// en awaiting_approval hasta el siguiente Resume.
func (r *Runner) Decide(ctx context.Context, runID, actionID string, approve bool, reason string) error {
	run, a, err := r.actionFor(ctx, runID, actionID, store.RunAwaitingApproval, store.ActionAwaitingApproval)
	if err != nil {
		return err
	}
	a.Approval = store.ApprovalRejected
	if approve {
		a.State, a.Approval = store.ActionApproved, store.ApprovalApproved
	} else if a.Tool != PatchTool {
		msg := actionRejected
		if a.Tool == CommandTool {
			msg = commandRejected
		}
		res := protocol.ToolResult{ActionID: a.ID, Tool: a.Tool, Status: protocol.ResultDenied, Error: msg, Reason: cleanReason(reason)}
		a.State, a.Result = store.ActionDone, mustJSON(res)
	} else {
		p, err := ProposalOf(a)
		if err != nil {
			return err
		}
		res := errorResult(a, workspace.RejectedError(p))
		res.Reason = cleanReason(reason)
		a.State, a.Result = store.ActionDone, mustJSON(res)
	}
	if err := r.cfg.Store.SaveAction(ctx, &a, store.ActionAwaitingApproval); err != nil {
		return err
	}
	r.emit(Event{Kind: EventActionDone, Run: run, Action: &a, Result: decodeResult(a)})
	return nil
}

// cleanReason deja el motivo de un rechazo en una línea y lo acota.
func cleanReason(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return clip(s, MaxReasonChars, "…")
}

// Resolve registra lo que el usuario comprobó sobre una acción
// indeterminada: si tuvo efecto o no. La acción no se vuelve a ejecutar; el
// modelo recibe la confirmación como resultado.
func (r *Runner) Resolve(ctx context.Context, runID, actionID string, applied bool) error {
	run, a, err := r.actionFor(ctx, runID, actionID, store.RunIndeterminate, store.ActionIndeterminate)
	if err != nil {
		return err
	}
	res := protocol.ToolResult{ActionID: a.ID, Tool: a.Tool}
	if applied {
		res.Status = protocol.ResultOK
		res.Output = "The engine lost track of this action, and the user confirmed it took effect. Re-read affected files before changing them again (their version may differ)."
	} else {
		res.Status = protocol.ResultError
		res.Error = "The engine lost track of this action, and the user confirmed it did NOT take effect. Check the current state (for example, read the file again) before retrying."
	}
	a.State, a.Result = store.ActionDone, mustJSON(res)
	if err := r.cfg.Store.SaveAction(ctx, &a, store.ActionIndeterminate); err != nil {
		return err
	}
	r.emit(Event{Kind: EventActionDone, Run: run, Action: &a, Result: &res})
	return nil
}

func (r *Runner) actionFor(ctx context.Context, runID, actionID string, rs store.RunState, as store.ActionState) (store.Run, store.Action, error) {
	run, err := r.cfg.Store.GetRun(ctx, runID)
	if err != nil {
		return run, store.Action{}, err
	}
	if run.State != rs {
		return run, store.Action{}, fmt.Errorf("%w: run %s is %s, not %s", ErrWrongState, runID, run.State, rs)
	}
	a, err := r.cfg.Store.GetAction(ctx, actionID)
	if err != nil {
		return run, a, err
	}
	if a.RunID != runID {
		return run, a, fmt.Errorf("action %s in run %s: %w", actionID, runID, store.ErrNotFound)
	}
	if a.State != as {
		return run, a, fmt.Errorf("%w: action %s is %s, not %s", ErrWrongState, actionID, a.State, as)
	}
	return run, a, nil
}

func (r *Runner) claim(parent context.Context, runID string) (context.Context, func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.live[runID]; ok {
		return nil, nil, fmt.Errorf("%w (%s)", ErrBusy, runID)
	}
	ctx, cancel := context.WithCancel(parent)
	r.live[runID] = cancel
	return ctx, func() {
		r.mu.Lock()
		delete(r.live, runID)
		r.mu.Unlock()
		cancel()
	}, nil
}

func (r *Runner) emit(e Event) {
	if r.cfg.OnEvent != nil {
		r.cfg.OnEvent(e)
	}
}

func (r *Runner) crashPoint(point string) error {
	if r.hook != nil {
		return r.hook(point)
	}
	return nil
}

// ---------------------------------------------------------------------------

// driver avanza una ejecución concreta.
type driver struct {
	r      *Runner
	st     *store.Store
	run    store.Run
	env    *Env
	model  model.Model
	limits Limits
	bg     context.Context // para persistir aunque ctx se cancele
	mark   time.Time       // inicio del tramo activo sin contabilizar
	// prior: fuentes externas de las ejecuciones anteriores de la misma
	// conversación (guard.go); nil hasta calcularlas.
	prior *[]string
}

// stop indica que el driver debe devolver d.run al llamador.
type stop struct{}

func (stop) Error() string { return "stop" }

var errStop error = stop{}

func (d *driver) drive(ctx context.Context) (store.Run, error) {
	if err := d.enter(); err != nil {
		return d.finishErr(ctx, err)
	}
	if d.run.State != store.RunRunning {
		return d.run, nil // sigue esperando al usuario
	}
	d.mark = d.r.cfg.Now()
	remaining := time.Duration(d.limits.MaxActiveMs-d.run.ActiveMs) * time.Millisecond
	if remaining <= 0 {
		return d.finishErr(ctx, d.fail(ReasonLimitTime, "the run used its active time limit"))
	}
	limited, cancel := context.WithTimeout(ctx, remaining)
	defer cancel()
	for {
		if err := d.loop(limited); err != nil {
			return d.finishErr(ctx, err)
		}
	}
}

// enter pasa la ejecución a running si puede avanzar.
func (d *driver) enter() error {
	switch d.run.State {
	case store.RunCreated:
		return d.transition(store.RunRunning, "")
	case store.RunPaused:
		d.run.Retries = 0
		return d.transition(store.RunRunning, "")
	case store.RunAwaitingReply:
		if d.run.Reply == "" {
			return nil // el texto sigue esperando en el chat
		}
		return d.transition(store.RunRunning, "")
	case store.RunAwaitingApproval, store.RunIndeterminate:
		want := store.ActionAwaitingApproval
		if d.run.State == store.RunIndeterminate {
			want = store.ActionIndeterminate
		}
		left, err := d.r.actionsIn(d.bg, d.run.ID, want)
		if err != nil || len(left) > 0 {
			return err
		}
		return d.transition(store.RunRunning, "")
	}
	return nil // running: se reanuda tras un corte
}

// finishErr traduce el error que detuvo el bucle en el valor de retorno.
func (d *driver) finishErr(ctx context.Context, err error) (store.Run, error) {
	if errors.Is(err, errStop) {
		return d.run, nil
	}
	// Un cambio de estado ajeno (cancelación) o el contexto cancelado: leer
	// el estado real.
	if _, changed := store.AsStateChanged(err); changed || ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
		cur, gerr := d.st.GetRun(d.bg, d.run.ID)
		if gerr != nil {
			return d.run, errors.Join(err, gerr)
		}
		d.run = cur
		if cur.State != store.RunRunning {
			return cur, nil // cancelada o detenida por otro actor
		}
		if ctx.Err() != nil {
			// Interrupción del llamador (Ctrl-C, cierre): queda en running.
			_ = d.save(store.RunRunning, d.run.Reason)
			return d.run, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			if ferr := d.fail(ReasonLimitTime, "the run used its active time limit"); !errors.Is(ferr, errStop) {
				return d.run, ferr
			}
			return d.run, nil
		}
	}
	return d.run, err
}

// loop hace una vuelta: ejecuta las acciones pendientes del último turno o
// pide el siguiente turno al modelo.
func (d *driver) loop(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := d.stillRunning(); err != nil {
		return err
	}
	acts, err := d.st.Actions(d.bg, d.run.ID)
	if err != nil {
		return err
	}
	for i := range acts {
		if acts[i].State == store.ActionDone {
			continue
		}
		// Otro proceso pudo cancelar: comprobar antes de cada acción.
		if err := d.stillRunning(); err != nil {
			return err
		}
		if err := d.exec(ctx, &acts[i], acts); err != nil {
			return err
		}
		if d.sideEffects(acts[i].Tool) && failedAction(acts[i]) {
			if err := d.skipAfter(i, acts); err != nil {
				return err
			}
		}
	}
	return d.modelStep(ctx, acts)
}

// stillRunning falla con *store.StateChangedError si alguien (otro proceso)
// sacó la ejecución de running.
func (d *driver) stillRunning() error {
	cur, err := d.st.GetRun(d.bg, d.run.ID)
	if err != nil {
		return err
	}
	if cur.State != store.RunRunning {
		return &store.StateChangedError{Entity: "run", ID: cur.ID, Want: string(store.RunRunning), Current: string(cur.State)}
	}
	return nil
}

func (d *driver) modelStep(ctx context.Context, acts []store.Action) error {
	if d.run.StepCount >= d.limits.MaxSteps {
		return d.fail(ReasonLimitSteps, fmt.Sprintf("reached %d model steps", d.limits.MaxSteps))
	}
	if err := d.checkConversation(); err != nil {
		return err
	}
	req, size, err := d.request(acts)
	if err != nil {
		return err
	}
	if size > d.limits.MaxTranscriptBytes {
		return d.fail(ReasonLimitSize, fmt.Sprintf("history is %d bytes, limit %d", size, d.limits.MaxTranscriptBytes))
	}
	var resp model.Response
	if d.run.Reply != "" {
		// Respuesta del chat entregada con runs.reply: se procesa como la
		// respuesta del modelo y se borra al guardar el paso.
		resp = model.Response{Text: d.run.Reply}
	} else if resp, err = d.model.Next(ctx, req); err != nil {
		if rp, ok := model.AsReplyPending(err); ok {
			return d.awaitReply(rp.Prompt)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return d.pause(ReasonModelError, err.Error())
	}
	if d.run.NotesRequest() {
		return d.takeNotes(resp)
	}

	var turn protocol.ModelTurn
	var raw string
	var perr error
	if resp.Turn != nil {
		turn = *resp.Turn
		turn.Calls = append([]protocol.ToolCall(nil), turn.Calls...)
		perr = protocol.Validate(turn, d.env.Tools)
		b, _ := json.Marshal(turn)
		raw = string(b)
	} else {
		raw = resp.Text
		turn, perr = protocol.ParseText(raw, d.env.Tools)
		if perr != nil {
			t, ok, err := d.memoryAnswer(raw)
			if err != nil {
				return err
			}
			if ok {
				turn, perr = t, protocol.Validate(t, d.env.Tools)
			}
		}
	}

	next := d.run
	next.StepCount++
	next.Reply, next.PendingPrompt = "", ""
	if perr != nil {
		ce, ok := protocol.AsContractError(perr)
		if !ok {
			ce = &protocol.ContractError{Code: protocol.CodeInvalidJSON, Message: perr.Error()}
		}
		next.Retries++
		pause := next.Retries > d.limits.MaxContractRetries
		if pause {
			next.State, next.Reason = store.RunPaused, fmt.Sprintf("%s: %d invalid replies in a row (%s)", ReasonContract, next.Retries, ce.Code)
		}
		feedback := ce.Feedback()
		if !pause {
			if feedback, err = d.contractFeedback(ce); err != nil {
				return err
			}
		}
		step := &store.Step{Kind: store.StepContractError, Raw: clip(raw, maxStoredInvalidRaw, "\n[reply truncated]"), Feedback: feedback, Code: string(ce.Code)}
		if err := d.appendStep(&next, step, nil); err != nil {
			return err
		}
		d.r.emit(Event{Kind: EventContractError, Run: d.run, Text: ce.Message})
		if pause {
			d.r.emit(Event{Kind: EventState, Run: d.run})
			return errStop
		}
		return nil
	}

	next.Retries = 0
	d.nameChat(turn.Title)
	d.r.emit(Event{Kind: EventModelTurn, Run: d.run, Text: raw})
	if turn.Type == protocol.TurnFinal {
		// "memory" vacío no borra la memoria: es "sin cambios" (ADR-0026).
		var memory *string
		if turn.Memory != nil {
			if m := strings.TrimSpace(*turn.Memory); m != "" {
				memory = &m
			}
		}
		if memory == nil {
			reminder, err := d.memoryReminder(acts)
			if err != nil {
				return err
			}
			if reminder != "" {
				if err := d.appendStep(&next, &store.Step{Kind: store.StepMemoryReminder, Raw: raw, Feedback: reminder}, nil); err != nil {
					return err
				}
				d.r.emit(Event{Kind: EventMemoryReminder, Run: d.run, Text: reminder})
				return nil
			}
		}
		next.State, next.FinalText, next.Reason = store.RunCompleted, turn.Text, ""
		if err := d.appendFinal(&next, &store.Step{Kind: store.StepFinal, Raw: raw}, memory); err != nil {
			return err
		}
		d.r.emit(Event{Kind: EventState, Run: d.run, Text: turn.Text})
		return errStop
	}
	actions := make([]*store.Action, len(turn.Calls))
	for i, c := range turn.Calls {
		actions[i] = &store.Action{Tool: c.Tool, Args: string(c.Args)}
	}
	return d.appendStep(&next, &store.Step{Kind: store.StepTurn, Raw: raw}, actions)
}

func (d *driver) appendStep(next *store.Run, st *store.Step, actions []*store.Action) error {
	d.tick(next)
	expect := d.run.State
	err := d.st.Update(d.bg, func(tx *store.Tx) error { return tx.AppendStep(d.bg, next, expect, st, actions) })
	if err != nil {
		return err
	}
	d.run = *next
	return nil
}

// appendFinal guarda el paso final y, en la misma transacción, la memoria
// que propuso la IA (TASK-058): solo las secciones que trae, sobre la
// memoria guardada (memsec.Merge). Una Decisions más corta queda como
// propuesta (MemoryProposal) y se guarda lo demás. Si el usuario cambió la
// memoria desde la revisión que vio el ciclo, no se guarda nada: la memoria
// fusionada queda como propuesta para que la persona decida.
func (d *driver) appendFinal(next *store.Run, st *store.Step, memory *string) error {
	d.tick(next)
	expect := d.run.State
	err := d.st.Update(d.bg, func(tx *store.Tx) error {
		if memory != nil {
			cur, rev, err := tx.ChatMemory(d.bg, next.ChatID)
			if err != nil {
				return err
			}
			u := memsec.Merge(cur, *memory)
			switch {
			case rev != next.MemoryBaseRev:
				next.MemoryProposal = u.Proposal
				if next.MemoryProposal == "" && u.Text != cur {
					next.MemoryProposal = u.Text
				}
			case u.Text != cur:
				saved, err := tx.SetMemory(d.bg, next.ChatID, u.Text, rev)
				if err != nil {
					return err
				}
				next.MemorySavedRev = saved
				next.MemoryProposal = u.Proposal
			default:
				next.MemoryProposal = u.Proposal
			}
		}
		return tx.AppendStep(d.bg, next, expect, st, nil)
	})
	if err != nil {
		return err
	}
	d.run = *next
	return nil
}

// request arma el historial: objetivo, y por cada paso la respuesta del
// modelo seguida de los resultados de sus acciones o de la corrección.
func (d *driver) request(acts []store.Action) (model.Request, int, error) {
	steps, err := d.st.Steps(d.bg, d.run.ID)
	if err != nil {
		return model.Request{}, 0, err
	}
	byStep := map[int][]protocol.ToolResult{}
	for _, a := range acts {
		res := decodeResult(a)
		if res == nil {
			return model.Request{}, 0, fmt.Errorf("run: action %s is %s while asking the model", a.ID, a.State)
		}
		byStep[a.Step] = append(byStep[a.Step], *res)
	}
	defs := d.env.Tools.Definitions()
	hostEnv := ""
	if d.r.cfg.HostEnv != nil {
		hostEnv = d.r.cfg.HostEnv()
	}
	askTitle, err := d.asksTitle()
	if err != nil {
		return model.Request{}, 0, err
	}
	web, short := webSystemPrompt(defs, hostEnv, askTitle), false
	if d.run.Intro == store.IntroShort && !d.run.NewConversation() {
		web, short = WebCycleIntro, true
	}
	req := model.Request{System: SystemPrompt(defs), NativeSystem: NativeSystemPrompt(), WebSystem: web, WebShort: short, WebCard: ProtocolCard(defs),
		Tools: defs, RunID: d.run.ID, Step: d.run.StepCount + 1, MaxMessageBytes: d.run.MaxMessageBytes}
	if d.run.NewConversation() && d.run.StepCount > 0 {
		if req.Handoff, err = d.handoffText(acts, steps); err != nil {
			return model.Request{}, 0, err
		}
	}
	if d.run.NotesRequest() {
		req.NotesRequest = notesRequestText()
	}
	first := d.run.Goal
	context := d.run.Context
	if d.run.NewConversation() && d.run.StepCount == 0 && d.run.SameConversation() && d.r.cfg.HandoffContext != nil {
		// El ciclo iba a seguir en la conversación de antes, que ya tenía el
		// contexto; la nueva no lo tiene.
		if context, err = d.r.cfg.HandoffContext(d.bg, d.run); err != nil {
			return model.Request{}, 0, err
		}
	}
	if context != "" {
		first += "\n\n" + context
	}
	req.Messages = append(req.Messages, model.Message{Role: model.RoleUser, Content: first})
	// Tras una petición de notas, lo que respondió el motor a la respuesta
	// anterior (resultados o corrección) va después de las notas: es lo nuevo
	// que lleva el traspaso.
	var deferred *model.Message
	for i, st := range steps {
		req.Messages = append(req.Messages, model.Message{Role: model.RoleAssistant, Content: st.Raw})
		var follow *model.Message
		switch st.Kind {
		case store.StepContractError, store.StepMemoryReminder:
			follow = &model.Message{Role: model.RoleUser, Content: st.Feedback}
		case store.StepTurn:
			results := byStep[st.N]
			follow = &model.Message{Role: model.RoleTool, Content: mustJSON(results), Results: results}
		case store.StepNotes:
			if deferred != nil {
				req.Messages = append(req.Messages, *deferred)
				deferred = nil
			}
		}
		if follow == nil {
			continue
		}
		if i+1 < len(steps) && steps[i+1].Kind == store.StepNotes {
			req.Messages = append(req.Messages, model.Message{Role: model.RoleUser, Content: notesRequestText()})
			deferred = follow
			continue
		}
		req.Messages = append(req.Messages, *follow)
	}
	size := len(req.System)
	for _, m := range req.Messages {
		size += len(m.Content)
	}
	return req, size, nil
}

// exec avanza una acción no terminada según su estado.
func (d *driver) exec(ctx context.Context, a *store.Action, all []store.Action) error {
	isPatch := a.Tool == PatchTool && d.env.Patcher != nil
	isCommand := a.Tool == CommandTool && d.env.Commander != nil
	effect := d.effectOf(a.Tool)
	switch a.State {
	case store.ActionIndeterminate:
		return d.stopAs(store.RunIndeterminate, fmt.Sprintf("%s: action %s (%s)", ReasonUnknown, a.ID, a.Tool))
	case store.ActionAwaitingApproval:
		d.r.emit(Event{Kind: EventApprovalNeeded, Run: d.run, Action: a})
		return d.stopAs(store.RunAwaitingApproval, fmt.Sprintf("%s: action %s", ReasonApproval, a.ID))
	case store.ActionPending:
		if isPatch || isCommand || effect != nil {
			return d.propose(ctx, a, all)
		}
		return d.runTool(ctx, a)
	case store.ActionApproved:
		// Aprobada por el usuario junto con otras del paso (TASK-053): si
		// desde entonces una anterior trajo contenido externo, la guarda
		// vuelve a preguntar (ADR-0029).
		if ask, err := d.guardSince(a, all); err != nil || ask {
			return err
		}
		switch {
		case isCommand:
			return d.runCommand(ctx, a)
		case effect != nil:
			if err := d.setAction(a, store.ActionStarted); err != nil {
				return err
			}
			return d.runEffect(ctx, a, effect)
		}
		p, err := ProposalOf(*a)
		if err != nil {
			return err
		}
		if err := d.setAction(a, store.ActionStarted); err != nil {
			return err
		}
		return d.apply(ctx, a, p)
	case store.ActionStarted:
		switch {
		case isPatch:
			return d.reconcile(ctx, a)
		case effect != nil:
			return d.reconcileEffect(ctx, a, effect)
		case d.sideEffects(a.Tool):
			return d.indeterminate(a)
		}
		return d.runTool(ctx, a) // solo lectura: repetir es seguro
	}
	return fmt.Errorf("run: action %s has unexpected state %s", a.ID, a.State)
}

func (d *driver) sideEffects(tool string) bool {
	if def, ok := d.env.Tools.Get(tool); ok {
		return def.SideEffects
	}
	return true // desconocida: asumir lo peor
}

// runTool ejecuta una herramienta del registro con write-ahead.
func (d *driver) runTool(ctx context.Context, a *store.Action) error {
	if a.State == store.ActionPending {
		if err := d.setAction(a, store.ActionStarted); err != nil {
			return err
		}
	}
	d.r.emit(Event{Kind: EventActionStarted, Run: d.run, Action: a})
	if err := d.r.crashPoint("tool_started"); err != nil {
		return err
	}
	out, err := d.env.Tools.Execute(tools.WithBudget(ctx, d.limits.budget()), a.Tool, json.RawMessage(a.Args))
	if err != nil && ctx.Err() != nil {
		if d.sideEffects(a.Tool) {
			return d.indeterminate(a)
		}
		return ctx.Err() // queda started; al reanudar se repite
	}
	if err := d.r.crashPoint("tool_executed"); err != nil {
		return err
	}
	if err != nil {
		return d.done(a, errorResult(*a, err))
	}
	return d.done(a, d.okResult(*a, out))
}

// proposable indica si la herramienta pasa por propuesta (apply_patch,
// run_command o una con Effect).
func (d *driver) proposable(tool string) bool {
	return (tool == PatchTool && d.env.Patcher != nil) || (tool == CommandTool && d.env.Commander != nil) || d.effectOf(tool) != nil
}

// plan prepara la propuesta de una acción con efectos y la deja en
// a.Proposal. Si la acción no puede hacerse, devuelve el resultado que verá
// la IA (y a.Proposal queda vacío); err es un error del motor o ctx.
func (d *driver) plan(ctx context.Context, a *store.Action, all []store.Action) (*protocol.ToolResult, error) {
	var plan any
	var err error
	switch {
	case a.Tool == PatchTool:
		if writes := countWrites(all, a.ID); writes >= d.limits.MaxWrites {
			return &protocol.ToolResult{ActionID: a.ID, Tool: a.Tool, Status: protocol.ResultDenied,
				Error: fmt.Sprintf("this run reached its limit of %d applied patches; finish with a final reply describing what is left", d.limits.MaxWrites)}, nil
		}
		var args workspace.PatchArgs
		if err := json.Unmarshal([]byte(a.Args), &args); err != nil {
			res := errorResult(*a, fmt.Errorf("invalid arguments: %v", err))
			return &res, nil
		}
		plan, err = d.env.Patcher.ProposePatch(ctx, args)
	case a.Tool == CommandTool:
		var args command.Args
		if err := json.Unmarshal([]byte(a.Args), &args); err != nil {
			res := errorResult(*a, fmt.Errorf("invalid arguments: %v", err))
			return &res, nil
		}
		plan, err = d.env.Commander.Prepare(args)
	default:
		plan, err = d.effectOf(a.Tool).Prepare(ctx, json.RawMessage(a.Args))
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		res := errorResult(*a, err)
		return &res, nil
	}
	a.Proposal = mustJSON(plan)
	return nil, nil
}

// propose prepara una acción con efectos y la deja esperando aprobación, o
// la ejecuta si no la necesita (modo de permisos o regla de confianza).
func (d *driver) propose(ctx context.Context, a *store.Action, all []store.Action) error {
	res, err := d.plan(ctx, a, all)
	if err != nil {
		return err
	}
	if res != nil {
		return d.done(a, *res)
	}
	return d.awaitOrApprove(ctx, a, all)
}

// awaitOrApprove decide una propuesta ya preparada en a.Proposal: si pide al
// usuario, la deja esperando junto con las siguientes del paso que también
// lo pidan (proposeAhead); si no, la guarda aprobada (write-ahead del plan)
// y la ejecuta.
func (d *driver) awaitOrApprove(ctx context.Context, a *store.Action, all []store.Action) error {
	ask, how, err := d.needsUser(a, all)
	if err != nil {
		a.Proposal, a.Guard = "", ""
		return err
	}
	if !ask {
		a.AutoApproved = true
		if err := d.setAction(a, store.ActionApproved); err != nil {
			a.Proposal, a.AutoApproved = "", false
			return err
		}
		d.r.emit(Event{Kind: EventAutoApproved, Run: d.run, Action: a, Text: how})
		return d.exec(ctx, a, all)
	}
	a.Approval = store.ApprovalAsked
	if err := d.setAction(a, store.ActionAwaitingApproval); err != nil {
		a.Proposal, a.Guard, a.Approval = "", "", ""
		return err
	}
	d.r.emit(Event{Kind: EventApprovalNeeded, Run: d.run, Action: a})
	if err := d.proposeAhead(ctx, a, all); err != nil {
		return err
	}
	return d.stopAs(store.RunAwaitingApproval, fmt.Sprintf("%s: action %s", ReasonApproval, a.ID))
}

// needsUser decide si una propuesta preparada espera al usuario. Primero la
// guarda de contenido externo (ADR-0029), que ninguna regla salta; luego el
// modo de permisos (ADR-0021) y las reglas de confianza de los comandos
// (TASK-053). how dice qué la aprobó sola: el modo o "rule".
func (d *driver) needsUser(a *store.Action, all []store.Action) (ask bool, how string, err error) {
	chat, err := d.st.GetChat(d.bg, d.run.ChatID)
	if err != nil {
		return false, "", err
	}
	mode, err := d.st.EffectivePermissionMode(d.bg, chat)
	if err != nil {
		return false, "", err
	}
	if a.Guard, err = d.guardFor(a, all); err != nil {
		return false, "", err
	}
	if a.Guard != "" {
		return true, "", nil
	}
	if !NeedsApproval(mode, d.classOf(a.Tool)) {
		return false, string(mode), nil
	}
	ok, err := d.applyRule(a)
	if err != nil || !ok {
		return true, "", err
	}
	return false, "rule", nil
}

// proposeAhead prepara las acciones con efectos que siguen a a en su paso,
// para que el usuario decida el paso entero de una vez (TASK-053): las que
// piden aprobación quedan esperando también. Para en la primera que no se
// pueda preparar ahora (quizá depende de las anteriores) y en la primera de
// solo lectura (podría traer contenido externo que active la guarda). Las
// que no piden aprobación vuelven a pending: se aprueban solas en su turno,
// en orden.
func (d *driver) proposeAhead(ctx context.Context, a *store.Action, all []store.Action) error {
	i := 0
	for i < len(all) && all[i].ID != a.ID {
		i++
	}
	for j := i + 1; j < len(all); j++ {
		b := &all[j]
		if b.Step != a.Step || b.State != store.ActionPending || !d.proposable(b.Tool) {
			return nil
		}
		res, err := d.plan(ctx, b, all)
		if err != nil {
			b.Proposal = ""
			if ctx.Err() != nil {
				return nil // se prepara al reanudar
			}
			return err
		}
		if res != nil {
			b.Proposal = ""
			return nil // el error se le da a la IA en su turno
		}
		ask, _, err := d.needsUser(b, all)
		if err != nil {
			b.Proposal, b.Guard = "", ""
			return err
		}
		if !ask {
			b.Proposal, b.Guard = "", ""
			continue
		}
		b.Approval = store.ApprovalAsked
		if err := d.setAction(b, store.ActionAwaitingApproval); err != nil {
			b.Proposal, b.Guard, b.Approval = "", "", ""
			return err
		}
		d.r.emit(Event{Kind: EventApprovalNeeded, Run: d.run, Action: b})
	}
	return nil
}

// guardSince vuelve a pedir aprobación para una acción que el usuario aprobó
// antes de que se ejecutaran las anteriores de su paso, si alguna de ellas
// trajo contenido externo: la guarda (ADR-0029) no se salta aprobando el
// paso entero.
func (d *driver) guardSince(a *store.Action, all []store.Action) (bool, error) {
	if a.AutoApproved || a.Guard != "" || a.Approval != store.ApprovalApproved || !d.guarded(a.Tool) {
		return false, nil
	}
	guard, err := d.guardFor(a, all)
	if err != nil || guard == "" {
		return false, err
	}
	a.Guard, a.Approval = guard, store.ApprovalAsked
	if err := d.setAction(a, store.ActionAwaitingApproval); err != nil {
		a.Guard, a.Approval = "", store.ApprovalApproved
		return false, err
	}
	d.r.emit(Event{Kind: EventApprovalNeeded, Run: d.run, Action: a})
	return true, d.stopAs(store.RunAwaitingApproval, fmt.Sprintf("%s: action %s", ReasonApproval, a.ID))
}

// failedAction indica si una acción terminada falló: error, o un comando que
// salió con un código distinto de 0 o venció su tiempo. Un rechazo del
// usuario no es un fallo.
func failedAction(a store.Action) bool {
	res := decodeResult(a)
	if a.State != store.ActionDone || res == nil {
		return false
	}
	return res.Status == protocol.ResultError || res.TimedOut || (res.ExitCode != nil && *res.ExitCode != 0)
}

// skipAfter cierra sin ejecutar las acciones del paso de acts[i] (que
// falló) que el usuario aprobó y aún no empezaron: las aprobó contando con
// que las anteriores salieran bien (TASK-053).
func (d *driver) skipAfter(i int, acts []store.Action) error {
	failed := acts[i]
	for j := i + 1; j < len(acts); j++ {
		b := &acts[j]
		if b.Step != failed.Step {
			break
		}
		if b.State != store.ActionApproved || b.AutoApproved {
			continue
		}
		res := protocol.ToolResult{ActionID: b.ID, Tool: b.Tool, Status: protocol.ResultError,
			Error: fmt.Sprintf("Not run: %s (%s) before it in this step failed, and the user had approved them together. Check that result first; call this again only if it still makes sense.", failed.ID, failed.Tool)}
		if err := d.done(b, res); err != nil {
			return err
		}
	}
	return nil
}

// effectOf es el Effect de una herramienta del registro, o nil.
func (d *driver) effectOf(tool string) tools.Effect {
	if def, ok := d.env.Tools.Get(tool); ok {
		return def.Effect
	}
	return nil
}

// runEffect ejecuta el plan aprobado de una herramienta con Effect; la acción
// ya está en started (write-ahead). Si se interrumpe, Status decide.
func (d *driver) runEffect(ctx context.Context, a *store.Action, e tools.Effect) error {
	d.r.emit(Event{Kind: EventActionStarted, Run: d.run, Action: a})
	if err := d.r.crashPoint("effect_started"); err != nil {
		return err
	}
	out, err := e.Execute(d.withAction(ctx, a), json.RawMessage(a.Proposal))
	if cerr := d.r.crashPoint("effect_executed"); cerr != nil {
		return cerr
	}
	if err != nil && ctx.Err() != nil {
		return d.settleEffect(ctx, a, e)
	}
	if err != nil {
		return d.done(a, errorResult(*a, err))
	}
	return d.done(a, d.okResult(*a, out))
}

// effectConfirmed es el resultado de una acción interrumpida que sí ocurrió.
const effectConfirmed = "Done. (The engine was interrupted while finishing this action and checked afterwards that it took effect; the full result was lost.)"

// settleEffect resuelve una acción con Effect interrumpida o encontrada en
// started: ocurrió (resultado ok), no ocurrió (queda started; si ctx sigue
// vivo se ejecuta ya) o no se sabe (indeterminada).
func (d *driver) settleEffect(ctx context.Context, a *store.Action, e tools.Effect) error {
	state, err := e.Status(d.bg, json.RawMessage(a.Proposal))
	switch {
	case err != nil:
		return d.indeterminate(a)
	case state == tools.EffectApplied:
		return d.done(a, protocol.ToolResult{ActionID: a.ID, Tool: a.Tool, Status: protocol.ResultOK, Output: effectConfirmed})
	case state == tools.EffectNotApplied:
		if ctx.Err() != nil {
			return ctx.Err() // queda started; al reanudar se reconcilia
		}
		return d.runEffect(ctx, a, e)
	}
	return d.indeterminate(a)
}

// reconcileEffect resuelve una acción con Effect encontrada en started tras
// un corte.
func (d *driver) reconcileEffect(ctx context.Context, a *store.Action, e tools.Effect) error {
	if a.Proposal == "" {
		return d.indeterminate(a)
	}
	return d.settleEffect(ctx, a, e)
}

// classOf es la clase de permiso de una herramienta; una desconocida cuenta
// como comando (lo más restrictivo).
func (d *driver) classOf(tool string) tools.Class {
	if def, ok := d.env.Tools.Get(tool); ok {
		return def.PermissionClass()
	}
	return tools.ClassCommand
}

// runCommand ejecuta un comando aprobado con write-ahead: si el motor muere a
// mitad, la acción queda en started y al reanudar pasa a indeterminada (no se
// repite sola). Si se cancela, el comando muere y su salida parcial queda
// como resultado.
func (d *driver) runCommand(ctx context.Context, a *store.Action) error {
	p, err := CommandPlanOf(*a)
	if err != nil {
		return err
	}
	if err := d.setAction(a, store.ActionStarted); err != nil {
		return err
	}
	d.r.emit(Event{Kind: EventActionStarted, Run: d.run, Action: a})
	if err := d.r.crashPoint("command_started"); err != nil {
		return err
	}
	out, err := d.env.Commander.Run(ctx, p)
	a.Proposal = mustJSON(p) // con el código de salida y el output_id
	switch {
	case errors.Is(err, command.ErrInterrupted):
		res := protocol.ToolResult{ActionID: a.ID, Tool: a.Tool, Status: protocol.ResultError, Error: out.Text}
		res.SetCommand(out.Command)
		if derr := d.done(a, res); derr != nil {
			return derr
		}
		return ctx.Err()
	case err != nil:
		return d.done(a, errorResult(*a, err))
	}
	return d.done(a, d.okResult(*a, out))
}

// withAction marca ctx con la acción, para que la herramienta guarde junto a
// ella lo necesario para deshacerla (ADR-0028).
func (d *driver) withAction(ctx context.Context, a *store.Action) context.Context {
	return tools.WithAction(ctx, tools.ActionRef{RunID: d.run.ID, ActionID: a.ID})
}

// apply escribe una propuesta aprobada; la acción ya está en started.
func (d *driver) apply(ctx context.Context, a *store.Action, p *workspace.Proposal) error {
	d.r.emit(Event{Kind: EventActionStarted, Run: d.run, Action: a})
	if err := d.r.crashPoint("patch_started"); err != nil {
		return err
	}
	version, err := d.env.Patcher.ApplyPatch(d.withAction(ctx, a), p)
	if cerr := d.r.crashPoint("patch_applied"); cerr != nil {
		return cerr
	}
	if err != nil && ctx.Err() != nil {
		// Interrumpido: averiguar si llegó a escribirse.
		state, serr := d.env.Patcher.PatchStatus(d.bg, p)
		switch {
		case serr == nil && state == workspace.PatchApplied:
			return d.done(a, d.okResult(*a, workspace.AppliedOutput(p, p.NewVersion)))
		case serr == nil && state == workspace.PatchNotApplied:
			return ctx.Err() // queda started; al reanudar se reconcilia
		}
		return d.indeterminate(a)
	}
	if err != nil {
		return d.done(a, errorResult(*a, err))
	}
	return d.done(a, d.okResult(*a, workspace.AppliedOutput(p, version)))
}

// reconcile resuelve un apply_patch encontrado en started tras un corte.
func (d *driver) reconcile(ctx context.Context, a *store.Action) error {
	p, err := ProposalOf(*a)
	if err != nil {
		return d.indeterminate(a)
	}
	state, err := d.env.Patcher.PatchStatus(ctx, p)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return d.indeterminate(a)
	}
	switch state {
	case workspace.PatchApplied:
		return d.done(a, d.okResult(*a, workspace.AppliedOutput(p, p.NewVersion)))
	case workspace.PatchNotApplied:
		// No llegó a escribirse; aplicar es seguro porque ApplyPatch exige
		// la versión base.
		return d.apply(ctx, a, p)
	}
	return d.indeterminate(a)
}

func (d *driver) indeterminate(a *store.Action) error {
	if err := d.setAction(a, store.ActionIndeterminate); err != nil {
		return err
	}
	return d.stopAs(store.RunIndeterminate, fmt.Sprintf("%s: action %s (%s)", ReasonUnknown, a.ID, a.Tool))
}

// setAction cambia el estado de la acción conservando su propuesta y resultado.
func (d *driver) setAction(a *store.Action, to store.ActionState) error {
	expect := a.State
	a.State = to
	if err := d.st.SaveAction(d.bg, a, expect); err != nil {
		a.State = expect
		return err
	}
	return nil
}

func (d *driver) done(a *store.Action, res protocol.ToolResult) error {
	if res.Notice == "" && d.env.Notices != nil {
		res.Notice = d.env.Notices()
	}
	expect := a.State
	a.State, a.Result = store.ActionDone, mustJSON(res)
	if err := d.st.SaveAction(d.bg, a, expect); err != nil {
		return err
	}
	d.r.emit(Event{Kind: EventActionDone, Run: d.run, Action: a, Result: &res})
	return nil
}

func (d *driver) okResult(a store.Action, out tools.Output) protocol.ToolResult {
	text, truncated := out.Text, out.Truncated
	if len(text) > d.limits.MaxToolOutputBytes {
		text = clip(text, d.limits.MaxToolOutputBytes, fmt.Sprintf("\n[output truncated: results are limited to %d bytes per call; request a smaller range]", d.limits.MaxToolOutputBytes))
		truncated = true
	}
	res := protocol.ToolResult{ActionID: a.ID, Tool: a.Tool, Status: protocol.ResultOK, Output: text, Truncated: truncated, More: out.More}
	res.SetCommand(out.Command)
	if out.External != "" {
		res.External = clip(out.External, maxExternalLabel, "…")
	}
	return res
}

func errorResult(a store.Action, err error) protocol.ToolResult {
	status := protocol.ResultError
	if workspace.IsDenied(err) {
		status = protocol.ResultDenied
	}
	res := protocol.ToolResult{ActionID: a.ID, Tool: a.Tool, Status: status, Error: err.Error()}
	var ext *tools.ExternalError
	if errors.As(err, &ext) {
		res.External = clip(ext.Source, maxExternalLabel, "…")
	}
	return res
}

func decodeResult(a store.Action) *protocol.ToolResult {
	if a.State != store.ActionDone || a.Result == "" {
		return nil
	}
	var res protocol.ToolResult
	if json.Unmarshal([]byte(a.Result), &res) != nil {
		return nil
	}
	return &res
}

// countWrites cuenta los parches aplicados y los que esperan aprobación o ya
// la tienen (un paso puede proponer varios a la vez), sin contar la acción
// self. Un parche de varios archivos cuenta como uno.
func countWrites(all []store.Action, self string) int {
	n := 0
	for _, a := range all {
		if a.Tool != PatchTool || a.ID == self {
			continue
		}
		switch a.State {
		case store.ActionAwaitingApproval, store.ActionApproved, store.ActionStarted:
			n++
			continue
		}
		if res := decodeResult(a); res != nil && res.Status == protocol.ResultOK {
			n++
		}
	}
	return n
}

// tick suma al contador de tiempo activo lo transcurrido desde la última vez.
func (d *driver) tick(r *store.Run) {
	if d.mark.IsZero() {
		return
	}
	elapsed := d.r.cfg.Now().Sub(d.mark).Milliseconds()
	r.ActiveMs += elapsed
	d.mark = d.mark.Add(time.Duration(elapsed) * time.Millisecond) // conserva la fracción de ms
}

func (d *driver) save(to store.RunState, reason string) error {
	next := d.run
	next.State, next.Reason = to, reason
	d.tick(&next)
	if err := d.st.SaveRun(d.bg, &next, d.run.State); err != nil {
		return err
	}
	changed := next.State != d.run.State
	d.run = next
	if changed {
		d.r.emit(Event{Kind: EventState, Run: d.run})
	}
	return nil
}

func (d *driver) transition(to store.RunState, reason string) error { return d.save(to, reason) }

// stopAs cambia de estado y detiene el driver.
func (d *driver) stopAs(to store.RunState, reason string) error {
	if err := d.save(to, reason); err != nil {
		return err
	}
	return errStop
}

func (d *driver) fail(code, detail string) error { return d.stopAs(store.RunFailed, code+": "+detail) }

// awaitReply deja la ejecución esperando la respuesta del chat, con el texto
// a enviar guardado en la base.
func (d *driver) awaitReply(prompt string) error {
	d.run.PendingPrompt = prompt
	if err := d.save(store.RunAwaitingReply, fmt.Sprintf("%s: step %d", ReasonReply, d.run.StepCount+1)); err != nil {
		d.run.PendingPrompt = ""
		return err
	}
	return errStop
}

func (d *driver) pause(code, detail string) error {
	return d.stopAs(store.RunPaused, code+": "+clip(detail, 500, "…"))
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // solo se serializan tipos propios
	}
	return string(b)
}

// clip recorta s a n bytes sin partir un carácter y añade suffix.
func clip(s string, n int, suffix string) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	// Quitar un carácter multibyte que quedó partido al final.
	for i := 0; i < utf8.UTFMax && len(s) > 0; i++ {
		if r, size := utf8.DecodeLastRuneInString(s); r != utf8.RuneError || size > 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return s + suffix
}
