// Package service atiende los métodos del IPC del motor (paquete api) y
// conduce las ejecuciones dentro del motor.
//
// Una ejecución es la única unidad (ADR-0053): nace con el pedido del
// usuario, su carpeta y el sitio desde el que escribe, y muere con la
// respuesta final. Avanza en goroutines del motor, no en la conexión del
// cliente: un cliente que se desconecta no la detiene.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/doctext"
	"github.com/diegobermudez03/agent-helper/engine/internal/files"
	"github.com/diegobermudez03/agent-helper/engine/internal/httpreq"
	"github.com/diegobermudez03/agent-helper/engine/internal/keyring"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/trash"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// Recortes de lo que se envía a la vista (la base guarda todo).
const (
	maxViewArgs   = 4 << 10
	maxViewOutput = 16 << 10
	maxViewDiff   = 256 << 10
	maxGoalBytes  = 64 << 10
	// firstMessageOverhead estima lo que el primer mensaje de un ciclo suma
	// al texto del usuario y al contexto (instrucciones y herramientas).
	firstMessageOverhead = 6 << 10
	// maxReplyBytes es el tope de una respuesta del chat (el contrato limita
	// el turno a 256 KiB; algo de margen para el texto alrededor del JSON).
	maxReplyBytes = 512 << 10
)

// Config configura el servicio.
type Config struct {
	Store *store.Store
	// DataDir es la carpeta de datos del motor; las salidas de run_command van
	// a <DataDir>/outputs/<proyecto>.
	DataDir   string
	Providers *Providers
	// Limits son los límites de las ejecuciones nuevas (cero = por defecto).
	Limits run.Limits
	// HostEnv reemplaza la descripción del equipo que va en las
	// instrucciones (TASK-042). nil = la detectada. Solo pruebas: fija el
	// tamaño del primer mensaje (TASK-048).
	HostEnv func() string
	// Home es la carpeta personal que se protege, con sus rutas sensibles
	// (ADR-0017). Vacío = os.UserHomeDir().
	Home string
	// Keyring guarda los secretos de los servidores MCP. nil = en memoria
	// (se pierden al cerrar el motor): el motor real pasa el del sistema.
	Keyring keyring.Keyring
	// MCPShell, si no está vacío, lanza los servidores MCP a través de esa
	// shell con perfil (-l), para que encuentren npx, uvx, node… Vacío = se
	// lanzan directamente (pruebas).
	MCPShell string
	// Extract saca el texto de PDF, Word y Excel para read_files. nil = en el
	// propio proceso (pruebas); el motor real pasa doctext.Subprocess
	// (ADR-0025).
	Extract doctext.Extractor
	// Trash manda a la papelera del sistema lo que borra delete_path
	// (ADR-0028). nil = se borra (la copia del motor permite deshacer).
	Trash trash.Func
	// Shutdown cierra el motor cuando un cliente lo pide con engine.shutdown
	// para que arranque el binario instalado (TASK-041, ADR-0030). nil: el
	// motor no se cierra a pedido.
	Shutdown func()
	// BusyWithin: una ejecución que espera al chat o una aprobación cuenta
	// como tarea en marcha si cambió hace menos que esto (30 min por
	// defecto). DrainEvery es cada cuánto se revisa un cierre pendiente (5 s
	// por defecto).
	BusyWithin time.Duration
	DrainEvery time.Duration
	// Now reemplaza el reloj (pruebas).
	Now  func() time.Time
	Logf func(format string, args ...any)
}

// Service conduce ejecuciones y atiende los métodos del IPC.
type Service struct {
	cfg    Config
	runner *run.Runner
	keys   keyring.Keyring
	mcp    *mcp.Manager
	// files guarda lo binario que llega a las tareas (TASK-056); progress
	// es el último progreso de cada llamada MCP en curso, por acción.
	files      *files.Store
	progressMu sync.Mutex
	progress   map[string]api.Progress
	auth       *authState
	// maps guarda el mapa de cada carpeta de trabajo (TASK-052).
	maps folderMaps
	// procs son los procesos en segundo plano de las tareas (TASK-054);
	// procWG espera a los que se detienen al terminar una tarea.
	procs  *command.Procs
	procWG sync.WaitGroup

	ctx context.Context // vive lo que el motor; se fija en Start
	wg  sync.WaitGroup

	mu      sync.Mutex
	drivers map[string]*driverState
	// undoing marca las tareas que se están deshaciendo; lastPrune es la
	// última limpieza de copias para deshacer.
	undoing   map[string]bool
	lastPrune time.Time
	// draining: se pidió cerrar el motor y se espera a que no haya tareas en
	// marcha (engine.shutdown).
	draining bool
	started  time.Time
}

type driverState struct {
	active bool
	again  bool // se pidió avanzar mientras ya avanzaba
	err    string
}

// New crea el servicio. Llama a Start antes de atender clientes.
func New(cfg Config) *Service {
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	if cfg.Home == "" {
		cfg.Home, _ = os.UserHomeDir()
	}
	if cfg.Home != "" {
		if real, err := filepath.EvalSymlinks(cfg.Home); err == nil {
			cfg.Home = real
		}
	}
	if cfg.BusyWithin <= 0 {
		cfg.BusyWithin = 30 * time.Minute
	}
	if cfg.DrainEvery <= 0 {
		cfg.DrainEvery = 5 * time.Second
	}
	s := &Service{cfg: cfg, drivers: map[string]*driverState{}, undoing: map[string]bool{}, ctx: context.Background(), keys: cfg.Keyring, started: time.Now()}
	s.auth = newAuthState()
	if s.keys == nil {
		s.keys = keyring.NewMemory()
	}
	hostEnv := cfg.HostEnv
	if hostEnv == nil {
		hostEnv = hostEnvText()
	}
	s.files = files.New(filesDir(cfg.DataDir))
	s.progress = map[string]api.Progress{}
	s.mcp = mcp.NewManager(mcp.ManagerConfig{Catalog: s.mcpCatalog, ClientVersion: version.Engine, Logf: cfg.Logf,
		Files: s.files, OnProgress: s.setProgress})
	s.procs = command.NewProcs(filepath.Join(cfg.DataDir, "procs"), cfg.Logf)
	s.runner = run.New(run.Config{
		Store:    cfg.Store,
		OpenEnv:  openEnv(cfg.DataDir, cfg.Home, s.mcp, s.files, cfg.Extract, cfg.Trash, s.procs),
		OnEvent:  s.onEvent,
		ModelFor: s.modelFor,
		Home:     cfg.Home,
		HostEnv:  hostEnv,
	})
	return s
}

// Start fija el contexto de vida de las ejecuciones y reanuda las que
// quedaron en marcha (created o running) cuando el motor se detuvo.
func (s *Service) Start(ctx context.Context) error {
	s.ctx = ctx
	// Antes de reanudar nada: matar lo que dejó vivo un motor anterior.
	s.procs.Reap(func(runID string) bool {
		r, err := s.cfg.Store.GetRun(ctx, runID)
		return err == nil && !r.State.Terminal()
	})
	pending, err := s.cfg.Store.RunsInState(ctx, store.RunCreated, store.RunRunning)
	if err != nil {
		return err
	}
	for _, r := range pending {
		s.cfg.Logf("resuming run %s (%s)", r.ID, r.State)
		s.kick(r.ID)
	}
	s.pruneUndo()
	return nil
}

// Wait espera a que terminen las goroutines de las ejecuciones (tras cancelar
// el contexto de Start, quedan en running para reanudarse después) y cierra
// los servidores MCP.
func (s *Service) Wait() {
	s.wg.Wait()
	s.procWG.Wait()
	s.procs.Close()
	s.mcp.Close()
	s.closeAuthFlows()
}

// onEvent recibe el progreso de las ejecuciones: al terminar una tarea
// (completada, fallida o cancelada) mueren sus procesos en segundo plano
// (TASK-054).
func (s *Service) onEvent(e run.Event) {
	if e.Kind != run.EventState || !e.Run.State.Terminal() {
		return
	}
	s.procWG.Add(1)
	go func() {
		defer s.procWG.Done()
		s.procs.StopRun(e.Run.ID)
	}()
}

// stopProcess detiene un proceso en segundo plano a pedido del usuario.
func (s *Service) stopProcess(ctx context.Context, p api.StopProcessParams) (struct{}, error) {
	if _, err := s.cfg.Store.GetRun(ctx, p.RunID); err != nil {
		return struct{}{}, err
	}
	if err := s.procs.Stop(p.RunID, p.ProcessID); err != nil {
		return struct{}{}, invalid("%v", err)
	}
	s.cfg.Logf("run %s: the user stopped background process %s", p.RunID, p.ProcessID)
	return struct{}{}, nil
}

// modelFor usa el proveedor de la ejecución.
func (s *Service) modelFor(_ context.Context, r store.Run) (model.Model, error) {
	return s.cfg.Providers.Model(r.Provider)
}

// kick avanza la ejecución en segundo plano. Si ya avanza, se vuelve a
// avanzar cuando termine la pasada actual (por ejemplo, tras aprobar un
// parche justo cuando el driver se estaba deteniendo).
func (s *Service) kick(runID string) {
	s.mu.Lock()
	st, ok := s.drivers[runID]
	if ok && st.active {
		st.again = true
		s.mu.Unlock()
		return
	}
	st = &driverState{active: true}
	s.drivers[runID] = st
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		for {
			_, err := s.runner.Resume(s.ctx, runID)
			s.mu.Lock()
			st.err = ""
			if err != nil && s.ctx.Err() == nil && !errors.Is(err, run.ErrBusy) {
				st.err = err.Error()
				s.cfg.Logf("run %s stopped: %v", runID, err)
			}
			if st.again && s.ctx.Err() == nil {
				st.again = false
				s.mu.Unlock()
				continue
			}
			st.active = false
			s.mu.Unlock()
			return
		}
	}()
}

func (s *Service) driver(runID string) (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.drivers[runID]; ok {
		return st.active, st.err
	}
	return false, ""
}

// Methods devuelve los manejadores para ipc.ServerConfig.Methods.
func (s *Service) Methods() map[string]ipc.Handler {
	return map[string]ipc.Handler{
		api.MethodProvidersList:   handle(s.providers),
		api.MethodSettingsGet:     handle(s.settings),
		api.MethodSettingsUpdate:  handle(s.updateSettings),
		api.MethodRunsStart:       handle(s.startRun),
		api.MethodRunsGet:         handle(s.getRun),
		api.MethodRunsDecide:      handle(s.decide),
		api.MethodRunsDecideAll:   handle(s.decideAll),
		api.MethodRunsResolve:     handle(s.resolve),
		api.MethodRunsCancel:      handle(s.cancel),
		api.MethodRunsStopProcess: handle(s.stopProcess),
		api.MethodRunsResume:      handle(s.resume),
		api.MethodRunsReply:       handle(s.reply),
		api.MethodRunsUndoPreview: handle(s.undoPreview),
		api.MethodRunsUndo:        handle(s.undo),
		api.MethodRunsFiles:       handle(s.runFiles),
		api.MethodMCPList:         handle(s.mcpList),
		api.MethodMCPSave:         handle(s.mcpSave),
		api.MethodMCPRemove:       handle(s.mcpRemove),
		api.MethodMCPTest:         handle(s.mcpTest),
		api.MethodMCPConnect:      handle(s.mcpConnect),
		api.MethodMCPDisconnect:   handle(s.mcpDisconnect),
		api.MethodEngineShutdown:  handle(s.shutdown),
	}
}

// handle decodifica los parámetros y traduce los errores a códigos del
// protocolo.
func handle[P, R any](fn func(context.Context, P) (R, error)) ipc.Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p P
		if len(raw) > 0 && string(raw) != "null" {
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, &ipc.Error{Code: api.CodeInvalid, Message: "invalid params: " + err.Error()}
			}
		}
		res, err := fn(ctx, p)
		if err != nil {
			return nil, toIPC(err)
		}
		return res, nil
	}
}

// invalidError es un error de parámetros. msg va en inglés; reason y params
// dejan que el panel lo diga en el idioma de la persona (ADR-0048).
type invalidError struct {
	msg    string
	reason string
	params map[string]any
}

func (e *invalidError) Error() string { return e.msg }

func invalid(format string, args ...any) error {
	return &invalidError{msg: fmt.Sprintf(format, args...)}
}

// invalidFor es invalid con un motivo que el panel sabe traducir.
func invalidFor(reason string, params map[string]any, format string, args ...any) error {
	return &invalidError{msg: fmt.Sprintf(format, args...), reason: reason, params: params}
}

func toIPC(err error) error {
	var ie *ipc.Error
	var inv *invalidError
	code := ""
	switch {
	case errors.As(err, &ie):
		return ie
	case errors.As(err, &inv), errors.Is(err, run.ErrInvalid):
		code = api.CodeInvalid
	case errors.Is(err, store.ErrNotFound):
		code = api.CodeNotFound
	case errors.Is(err, errUndoConflict):
		code = api.CodeConflict
	case errors.Is(err, store.ErrAlreadyUndone):
		code = api.CodeWrongState
	case errors.Is(err, run.ErrWrongState), errors.Is(err, run.ErrFinished):
		code = api.CodeWrongState
	default:
		if _, ok := store.AsStateChanged(err); ok {
			code = api.CodeWrongState
		}
	}
	if code == "" {
		return err // ipc lo informa como internal
	}
	out := &ipc.Error{Code: code, Message: err.Error()}
	if inv != nil {
		out.Reason, out.Params = inv.reason, inv.params
	}
	return out
}

// --- proveedores ---------------------------------------------------------

func (s *Service) providers(ctx context.Context, _ struct{}) (api.ProvidersResult, error) {
	return s.cfg.Providers.List(ctx), nil
}

// parseMode valida un modo de permisos.
func parseMode(mode string) (store.PermissionMode, error) {
	m := store.PermissionMode(mode)
	if m.Valid() {
		return m, nil
	}
	return "", invalid("permission_mode must be %s, %s or %s (got %q)", api.PermissionAsk, api.PermissionAcceptEdits, api.PermissionNoAsk, mode)
}

// --- ajustes -------------------------------------------------------------

func (s *Service) settings(ctx context.Context, _ struct{}) (api.Settings, error) {
	v, err := s.cfg.Store.Settings(ctx)
	if err != nil {
		return api.Settings{}, err
	}
	return api.Settings{Workdir: v.Workdir, AutoSend: v.AutoSend, PermissionMode: string(v.PermissionMode),
		MessageDelaySeconds: v.MessageDelaySeconds}, nil
}

func (s *Service) updateSettings(ctx context.Context, p api.UpdateSettingsParams) (api.Settings, error) {
	v, err := s.cfg.Store.Settings(ctx)
	if err != nil {
		return api.Settings{}, err
	}
	if p.PermissionMode != nil {
		if v.PermissionMode, err = parseMode(*p.PermissionMode); err != nil {
			return api.Settings{}, err
		}
	}
	if p.Workdir != nil {
		v.Workdir = ""
		if *p.Workdir != "" {
			if v.Workdir, err = s.checkWorkdir(*p.Workdir); err != nil {
				return api.Settings{}, err
			}
		}
	}
	if p.AutoSend != nil {
		v.AutoSend = *p.AutoSend
	}
	if p.MessageDelaySeconds != nil {
		if *p.MessageDelaySeconds < api.MinMessageDelaySeconds || *p.MessageDelaySeconds > api.MaxMessageDelaySeconds {
			return api.Settings{}, invalid("message_delay_seconds must be between %d and %d (got %d)",
				api.MinMessageDelaySeconds, api.MaxMessageDelaySeconds, *p.MessageDelaySeconds)
		}
		v.MessageDelaySeconds = *p.MessageDelaySeconds
	}
	if err := s.cfg.Store.SaveSettings(ctx, v); err != nil {
		return api.Settings{}, err
	}
	s.cfg.Logf("settings: permission mode %s, auto send %v, %d s between messages", v.PermissionMode, v.AutoSend, v.MessageDelaySeconds)
	return s.settings(ctx, struct{}{})
}

// --- ejecuciones -------------------------------------------------------------

func (s *Service) runOut(r store.Run) api.Run {
	driving, derr := s.driver(r.ID)
	out := api.Run{
		ID: r.ID, Goal: r.Goal, Provider: r.Provider, Workdir: r.Workdir, State: string(r.State), Reason: r.Reason,
		FinalText: r.FinalText, StepCount: r.StepCount, ActiveMs: r.ActiveMs,
		CreatedAt: r.CreatedAt.UnixMilli(), UpdatedAt: r.UpdatedAt.UnixMilli(),
		Driving: driving, DriverError: derr, MaxMessageBytes: r.MaxMessageBytes,
	}
	if !r.UndoneAt.IsZero() {
		out.UndoneAt = r.UndoneAt.UnixMilli()
		var sum api.UndoSummary
		if json.Unmarshal([]byte(r.UndoResult), &sum) == nil {
			out.Undo = &sum
		}
	}
	if r.State == store.RunAwaitingReply {
		out.PendingPrompt, out.ReplyDelivered, out.FormatErrorsInRow = r.PendingPrompt, r.Reply != "", r.Retries
	}
	if !r.FinishedAt.IsZero() {
		out.FinishedAt = r.FinishedAt.UnixMilli()
	}
	return out
}

// startRun abre un ciclo: el pedido del usuario, la carpeta de trabajo y el
// sitio desde el que escribe (ADR-0053). El primer mensaje lleva siempre las
// instrucciones completas, el pedido y el mapa de la carpeta si cabe.
func (s *Service) startRun(ctx context.Context, p api.StartRunParams) (api.Run, error) {
	goal := strings.TrimSpace(p.Goal)
	if goal == "" {
		return api.Run{}, invalid("the message is empty")
	}
	if len(goal) > maxGoalBytes {
		return api.Run{}, invalid("the message is %d bytes; the limit is %d", len(goal), maxGoalBytes)
	}
	if err := s.cfg.Providers.Check(p.Provider); err != nil {
		return api.Run{}, invalid("%v", err)
	}
	saved, err := s.cfg.Store.Settings(ctx)
	if err != nil {
		return api.Run{}, err
	}
	folder := p.Folder
	if folder == "" {
		folder = saved.Workdir
	}
	if folder == "" {
		return api.Run{}, invalidFor("no_folder", nil, "the cycle needs a working folder: choose one in the panel")
	}
	workdir, err := s.checkWorkdir(folder)
	if err != nil {
		return api.Run{}, err
	}
	limits := s.cfg.Limits
	if p.MaxSteps != 0 {
		limits.MaxSteps = p.MaxSteps
	}
	maxMsg := s.cfg.Providers.MaxMessageBytes(p.Provider)
	// El primer mensaje lleva el mapa de la carpeta si cabe (TASK-052).
	context := ""
	if m := s.folderMap(ctx, workdir); m != "" && (maxMsg <= 0 || len(goal)+len(m)+firstMessageOverhead <= maxMsg) {
		context = m
	}
	if size := len(goal) + len(context) + firstMessageOverhead; maxMsg > 0 && size > maxMsg {
		return api.Run{}, invalid("the message takes about %d bytes; this chat accepts about %d per message. Shorten it", size, maxMsg)
	}
	s.pruneUndo()
	r, err := s.runner.Create(ctx, run.StartRequest{Provider: p.Provider, Goal: goal, Context: context,
		Limits: limits, Workdir: workdir, MaxMessageBytes: maxMsg})
	if err != nil {
		if strings.Contains(err.Error(), "out of range") {
			return api.Run{}, invalid("%v", err)
		}
		return api.Run{}, err
	}
	s.kick(r.ID)
	return s.runOut(r), nil
}

func (s *Service) getRun(ctx context.Context, p api.RunParams) (api.RunDetail, error) {
	r, err := s.cfg.Store.GetRun(ctx, p.RunID)
	if err != nil {
		return api.RunDetail{}, err
	}
	acts, err := s.cfg.Store.Actions(ctx, r.ID)
	if err != nil {
		return api.RunDetail{}, err
	}
	steps, err := s.cfg.Store.Steps(ctx, r.ID)
	if err != nil {
		return api.RunDetail{}, err
	}
	out := api.RunDetail{Run: s.runOut(r), Actions: make([]api.Action, 0, len(acts))}
	for _, st := range steps {
		if st.Kind == store.StepContractError {
			out.ContractErrors++
		}
	}
	for _, a := range acts {
		v := actionOut(a)
		if a.State == store.ActionStarted {
			v.Progress = s.progressOf(a.ID)
		}
		out.Actions = append(out.Actions, v)
	}
	for _, p := range s.procs.List(r.ID) {
		v := api.Process{ID: p.ID, Command: p.Command, ShownDir: p.Cwd, StartedAt: p.StartedAt.UnixMilli(), Running: p.Running,
			ExitCode: p.ExitCode, StoppedBy: p.StoppedBy}
		if !p.EndedAt.IsZero() {
			v.EndedAt = p.EndedAt.UnixMilli()
		}
		out.Processes = append(out.Processes, v)
	}
	return out, nil
}

func actionOut(a store.Action) api.Action {
	out := api.Action{ID: a.ID, Step: a.Step, Idx: a.Idx, Tool: a.Tool, Args: clip(a.Args, maxViewArgs, "…"), State: string(a.State),
		AutoApproved: a.AutoApproved, Guard: run.GuardSources(a)}
	if a.Result != "" {
		var res protocol.ToolResult
		if json.Unmarshal([]byte(a.Result), &res) == nil {
			out.Status = string(res.Status)
			out.Output = clip(res.Output, maxViewOutput, "\n[…]")
			out.Error = clip(res.Error, maxViewOutput, "…")
			out.Truncated = res.Truncated || len(res.Output) > maxViewOutput
			out.External = res.External
			out.Reason = res.Reason
		}
	}
	if a.Tool == run.CommandTool {
		if p, err := run.CommandPlanOf(a); err == nil {
			out.Command = &api.Command{Command: p.Command, Dir: p.Dir, ShownDir: p.ShownDir, TimeoutSeconds: p.TimeoutSeconds,
				Background: p.Background, ProcessID: p.ProcessID,
				ExitCode: p.ExitCode, TimedOut: p.TimedOut, DurationMS: p.DurationMS}
		}
	} else if e := EffectView(a); e != nil {
		out.Effect = e
	} else if a.Proposal != "" {
		if p, err := run.ProposalOf(a); err == nil {
			out.Proposal = proposalView(p)
		}
	}
	return out
}

// EffectView describe para la vista el plan de delete_path, move_path,
// http_request o mcp_call; nil si la acción es de otra herramienta o no tiene
// plan.
func EffectView(a store.Action) *api.Effect {
	if a.Proposal == "" {
		return nil
	}
	tree := func(e *api.Effect, t workspace.Tree) {
		e.EntryKind, e.Files, e.Dirs, e.Bytes, e.Entries, e.More, e.Link = t.Kind, t.Files, t.Dirs, t.Bytes, t.Entries, t.More, t.Link
	}
	switch a.Tool {
	case DeleteTool:
		var p workspace.DeletePlan
		if json.Unmarshal([]byte(a.Proposal), &p) != nil {
			return nil
		}
		e := &api.Effect{Kind: "delete", Path: p.Path}
		tree(e, p.Tree)
		return e
	case MoveTool:
		var p workspace.MovePlan
		if json.Unmarshal([]byte(a.Proposal), &p) != nil {
			return nil
		}
		e := &api.Effect{Kind: "move", Path: p.From, To: p.To}
		tree(e, p.Tree)
		return e
	case httpreq.Tool:
		var p httpreq.Plan
		if json.Unmarshal([]byte(a.Proposal), &p) != nil {
			return nil
		}
		e := &api.Effect{Kind: "http", Method: p.Method, URL: p.URL, TimeoutSeconds: p.TimeoutSeconds,
			Body: clip(p.Body, maxViewBody, "\n[…]"), BodyTruncated: len(p.Body) > maxViewBody}
		if p.SaveAs != nil {
			e.SaveAs, e.SaveReplaces = p.SaveAs.Path, p.SaveAs.Exists
		} else if p.As == httpreq.AsFile {
			e.SaveTask = true
		}
		for _, h := range p.Headers {
			e.Headers = append(e.Headers, api.Header{Name: h.Name, Value: h.Value})
		}
		return e
	case mcp.CallTool:
		return mcpEffect(a.Proposal)
	case mcp.ReadTool:
		return mcpReadEffect(a.Proposal)
	}
	return nil
}

// Herramientas con efecto que describe effectOut.
const (
	DeleteTool  = "delete_path"
	MoveTool    = "move_path"
	maxViewBody = 8 << 10
)

func (s *Service) resolve(ctx context.Context, p api.ResolveParams) (api.Run, error) {
	if err := s.runner.Resolve(ctx, p.RunID, p.ActionID, p.Applied); err != nil {
		return api.Run{}, err
	}
	return s.continueRun(ctx, p.RunID)
}

// continueRun avanza la ejecución en segundo plano; si aún quedan decisiones
// pendientes, el driver vuelve a detenerse sin cambiar nada.
func (s *Service) continueRun(ctx context.Context, runID string) (api.Run, error) {
	s.kick(runID)
	r, err := s.cfg.Store.GetRun(ctx, runID)
	if err != nil {
		return api.Run{}, err
	}
	return s.runOut(r), nil
}

func (s *Service) cancel(ctx context.Context, p api.CancelParams) (api.Run, error) {
	reason := run.ReasonCancelled
	switch p.Reason {
	case "":
	case api.CancelUserTookOver:
		reason = run.ReasonUserTookOver
	default:
		return api.Run{}, invalid("unknown cancel reason %q", p.Reason)
	}
	r, err := s.runner.CancelAs(ctx, p.RunID, reason)
	if err != nil {
		return api.Run{}, err
	}
	return s.runOut(r), nil
}

func (s *Service) reply(ctx context.Context, p api.ReplyParams) (api.Run, error) {
	if strings.TrimSpace(p.Text) == "" {
		return api.Run{}, invalid("the reply is empty")
	}
	if len(p.Text) > maxReplyBytes {
		return api.Run{}, invalid("the reply is %d bytes; the limit is %d", len(p.Text), maxReplyBytes)
	}
	if err := s.runner.Reply(ctx, p.RunID, p.Step, p.Text); err != nil {
		return api.Run{}, err
	}
	return s.continueRun(ctx, p.RunID)
}

func (s *Service) resume(ctx context.Context, p api.RunParams) (api.Run, error) {
	r, err := s.cfg.Store.GetRun(ctx, p.RunID)
	if err != nil {
		return api.Run{}, err
	}
	if r.State.Terminal() {
		return api.Run{}, fmt.Errorf("%w (%s)", run.ErrFinished, r.State)
	}
	return s.continueRun(ctx, p.RunID)
}

// OpenEnv abre el directorio al que está fijada una ejecución, con las
// herramientas de lectura, apply_patch, delete_path, move_path, run_command y
// http_request, y las protecciones de la carpeta personal de
// os.UserHomeDir(). extract lee PDF, Word y Excel (nil = en el propio
// proceso, ver workspace.Options.Extract). Las salidas de run_command van a
// <dataDir>/outputs/<run>, fuera del directorio.
// OpenEnv prepara el entorno de una tarea. home es la carpeta personal que
// se protege (vacío = la del usuario; "-" la apaga, ADR-0017).
func OpenEnv(dataDir, home string, extract doctext.Extractor) func(context.Context, store.Run) (*run.Env, error) {
	return openEnv(dataDir, home, nil, nil, extract, nil, nil)
}

// openEnv es OpenEnv con la carpeta personal home (vacío = os.UserHomeDir();
// si el directorio es la carpeta personal, se excluyen sus zonas sensibles,
// workspace.HomeSecretPatterns) y con las herramientas MCP del motor
// (mcp_list y mcp_call) si m no es nil. Antes de cada cambio de archivos
// guarda en <dataDir>/undo lo necesario para deshacerlo, y delete_path usa la
// papelera bin (nil = borra; ADR-0028).
// procs da los procesos en segundo plano (nil = no disponibles; TASK-054):
// sus avisos llegan a la IA en el siguiente resultado (Env.Notices).
func openEnv(dataDir, home string, m *mcp.Manager, fs *files.Store, extract doctext.Extractor, bin trash.Func,
	procs *command.Procs) func(context.Context, store.Run) (*run.Env, error) {
	return func(ctx context.Context, r store.Run) (*run.Env, error) {
		if r.Workdir == "" {
			return nil, errors.New("the run has no working folder")
		}
		h := home
		if h == "" {
			h, _ = os.UserHomeDir()
		}
		if err := workspace.CheckRoot(r.Workdir, h); err != nil {
			return nil, err
		}
		ws, err := workspace.New([]workspace.RootSpec{{Name: "project", Path: r.Workdir}},
			workspace.Options{Home: home, Extract: extract, UndoDir: undoDir(dataDir), Trash: bin})
		if err != nil {
			return nil, err
		}
		reg := tools.NewRegistry()
		if err := ws.Register(reg); err != nil {
			ws.Close()
			return nil, err
		}
		cmds, err := command.New(command.Config{Workdir: r.Workdir, Home: h, OutputDir: filepath.Join(dataDir, "outputs", r.ID),
			Login: true, Procs: procs, RunID: r.ID})
		if err == nil {
			err = cmds.Register(reg)
		}
		if err == nil {
			err = httpreq.New(httpreq.Config{UserAgent: "agent-helper/" + version.Engine, Files: fs, Saver: ws}).Register(reg)
		}
		if err == nil && m != nil {
			err = m.Register(reg)
		}
		if err != nil {
			ws.Close()
			return nil, err
		}
		env := &run.Env{Tools: reg, Patcher: ws, Commander: cmds, Close: ws.Close}
		if procs != nil {
			env.Notices = func() string { return procs.TakeNotices(r.ID) }
		}
		return env, nil
	}
}

// clip recorta s a n bytes sin partir un carácter y añade suffix.
func clip(s string, n int, suffix string) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for i := 0; i < utf8.UTFMax && len(s) > 0; i++ {
		if r, size := utf8.DecodeLastRuneInString(s); r != utf8.RuneError || size > 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return s + suffix
}
