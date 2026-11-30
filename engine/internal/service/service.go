// Package service atiende los métodos de proyectos, chats y ejecuciones del
// IPC (paquete api) y conduce las ejecuciones dentro del motor.
//
// Las ejecuciones avanzan en goroutines del motor, no en la conexión del
// cliente: un cliente que se desconecta, o que pasa a mirar otro chat, no las
// detiene ni las redirige. Cada ejecución está fijada a su chat y proyecto en
// la base (ADR-0005).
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
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/testrun"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// Recortes de lo que se envía a la vista (la base guarda todo).
const (
	maxViewArgs   = 4 << 10
	maxViewOutput = 16 << 10
	maxViewDiff   = 256 << 10
	maxGoalBytes  = 64 << 10
	maxTitleBytes = 200
	// maxReplyBytes es el tope de una respuesta del chat (el contrato limita
	// el turno a 256 KiB; algo de margen para el texto alrededor del JSON).
	maxReplyBytes = 512 << 10
)

// Config configura el servicio.
type Config struct {
	Store *store.Store
	// DataDir es la carpeta de datos del motor; las salidas de run_tests van a
	// <DataDir>/outputs/<proyecto>.
	DataDir   string
	Providers *Providers
	// Limits son los límites de las ejecuciones nuevas (cero = por defecto).
	Limits run.Limits
	Logf   func(format string, args ...any)
}

// Service conduce ejecuciones y atiende los métodos del IPC.
type Service struct {
	cfg    Config
	runner *run.Runner

	ctx context.Context // vive lo que el motor; se fija en Start
	wg  sync.WaitGroup

	mu      sync.Mutex
	drivers map[string]*driverState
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
	s := &Service{cfg: cfg, drivers: map[string]*driverState{}, ctx: context.Background()}
	s.runner = run.New(run.Config{
		Store:    cfg.Store,
		OpenEnv:  OpenEnv(cfg.DataDir),
		ModelFor: s.modelFor,
	})
	return s
}

// Start fija el contexto de vida de las ejecuciones y reanuda las que
// quedaron en marcha (created o running) cuando el motor se detuvo.
func (s *Service) Start(ctx context.Context) error {
	s.ctx = ctx
	pending, err := s.cfg.Store.RunsInState(ctx, store.RunCreated, store.RunRunning)
	if err != nil {
		return err
	}
	for _, r := range pending {
		s.cfg.Logf("resuming run %s (%s)", r.ID, r.State)
		s.kick(r.ID)
	}
	return nil
}

// Wait espera a que terminen las goroutines de las ejecuciones (tras cancelar
// el contexto de Start, quedan en running para reanudarse después).
func (s *Service) Wait() { s.wg.Wait() }

// modelFor usa el proveedor del chat de la ejecución.
func (s *Service) modelFor(ctx context.Context, r store.Run) (model.Model, error) {
	c, err := s.cfg.Store.GetChat(ctx, r.ChatID)
	if err != nil {
		return nil, err
	}
	return s.cfg.Providers.Model(c.Transport)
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
		api.MethodProjectsList:    handle(s.projects),
		api.MethodProjectsAdd:     handle(s.addProject),
		api.MethodProjectsSummary: handle(s.summary),
		api.MethodProjectsHistory: handle(s.history),
		api.MethodChatsList:       handle(s.chats),
		api.MethodChatsCreate:     handle(s.createChat),
		api.MethodRunsList:        handle(s.runs),
		api.MethodRunsStart:       handle(s.startRun),
		api.MethodRunsGet:         handle(s.getRun),
		api.MethodRunsDecide:      handle(s.decide),
		api.MethodRunsResolve:     handle(s.resolve),
		api.MethodRunsCancel:      handle(s.cancel),
		api.MethodRunsResume:      handle(s.resume),
		api.MethodRunsReply:       handle(s.reply),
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

type invalidError struct{ msg string }

func (e *invalidError) Error() string { return e.msg }

func invalid(format string, args ...any) error { return &invalidError{fmt.Sprintf(format, args...)} }

func toIPC(err error) error {
	var ie *ipc.Error
	var inv *invalidError
	code := ""
	switch {
	case errors.As(err, &ie):
		return ie
	case errors.As(err, &inv):
		code = api.CodeInvalid
	case errors.Is(err, store.ErrNotFound):
		code = api.CodeNotFound
	case errors.Is(err, store.ErrChatBusy):
		code = api.CodeChatBusy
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
	return &ipc.Error{Code: code, Message: err.Error()}
}

// --- proveedores, proyectos y chats -----------------------------------------

func (s *Service) providers(ctx context.Context, _ struct{}) (api.ProvidersResult, error) {
	return s.cfg.Providers.List(ctx), nil
}

func (s *Service) projects(ctx context.Context, _ struct{}) (api.ProjectsResult, error) {
	ps, err := s.cfg.Store.ListProjects(ctx)
	if err != nil {
		return api.ProjectsResult{}, err
	}
	out := api.ProjectsResult{Projects: make([]api.Project, 0, len(ps))}
	for _, p := range ps {
		out.Projects = append(out.Projects, projectOut(p))
	}
	return out, nil
}

func projectOut(p store.Project) api.Project {
	return api.Project{ID: p.ID, Name: p.Name, Root: p.RootPath, CreatedAt: p.CreatedAt.UnixMilli()}
}

func (s *Service) addProject(ctx context.Context, p api.AddProjectParams) (api.Project, error) {
	if !filepath.IsAbs(p.Root) {
		return api.Project{}, invalid("project root must be an absolute path (got %q)", p.Root)
	}
	root, err := filepath.EvalSymlinks(filepath.Clean(p.Root))
	if err != nil {
		return api.Project{}, invalid("project root: %v", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return api.Project{}, invalid("project root %s is not a folder", root)
	}
	if root == string(filepath.Separator) {
		return api.Project{}, invalid("the whole disk cannot be a project")
	}
	pr, err := s.cfg.Store.EnsureProject(ctx, filepath.Base(root), root)
	if err != nil {
		return api.Project{}, err
	}
	return projectOut(pr), nil
}

func (s *Service) chats(ctx context.Context, p api.ChatsParams) (api.ChatsResult, error) {
	if _, err := s.cfg.Store.GetProject(ctx, p.ProjectID); err != nil {
		return api.ChatsResult{}, err
	}
	cs, err := s.cfg.Store.ListChats(ctx, p.ProjectID)
	if err != nil {
		return api.ChatsResult{}, err
	}
	out := api.ChatsResult{Chats: make([]api.Chat, 0, len(cs))}
	for _, c := range cs {
		ch := chatOut(c.Chat)
		ch.ActiveRunID, ch.ActiveRunState = c.ActiveRunID, string(c.ActiveRunState)
		out.Chats = append(out.Chats, ch)
	}
	return out, nil
}

func chatOut(c store.Chat) api.Chat {
	return api.Chat{ID: c.ID, ProjectID: c.ProjectID, Title: c.Title, Provider: c.Transport, CreatedAt: c.CreatedAt.UnixMilli()}
}

func (s *Service) createChat(ctx context.Context, p api.CreateChatParams) (api.Chat, error) {
	title := strings.TrimSpace(p.Title)
	if title == "" {
		return api.Chat{}, invalid("chat title is empty")
	}
	if len(title) > maxTitleBytes {
		title = clip(title, maxTitleBytes, "…")
	}
	if err := s.cfg.Providers.Check(p.Provider); err != nil {
		return api.Chat{}, invalid("%v", err)
	}
	c, err := s.cfg.Store.CreateChat(ctx, p.ProjectID, title, p.Provider)
	if err != nil {
		return api.Chat{}, err
	}
	return chatOut(c), nil
}

// --- ejecuciones -------------------------------------------------------------

func (s *Service) runOut(r store.Run) api.Run {
	driving, derr := s.driver(r.ID)
	out := api.Run{
		ID: r.ID, ProjectID: r.ProjectID, ChatID: r.ChatID, Goal: r.Goal, State: string(r.State), Reason: r.Reason,
		FinalText: r.FinalText, StepCount: r.StepCount, ActiveMs: r.ActiveMs,
		CreatedAt: r.CreatedAt.UnixMilli(), UpdatedAt: r.UpdatedAt.UnixMilli(),
		Driving: driving, DriverError: derr, WithSummary: r.Context != "",
	}
	if r.State == store.RunAwaitingReply {
		out.PendingPrompt, out.ReplyDelivered = r.PendingPrompt, r.Reply != ""
	}
	if !r.FinishedAt.IsZero() {
		out.FinishedAt = r.FinishedAt.UnixMilli()
	}
	return out
}

func (s *Service) runs(ctx context.Context, p api.RunsParams) (api.RunsResult, error) {
	if _, err := s.cfg.Store.GetChat(ctx, p.ChatID); err != nil {
		return api.RunsResult{}, err
	}
	rs, err := s.cfg.Store.ListRuns(ctx, p.ChatID)
	if err != nil {
		return api.RunsResult{}, err
	}
	out := api.RunsResult{Runs: make([]api.Run, 0, len(rs))}
	for _, r := range rs {
		out.Runs = append(out.Runs, s.runOut(r))
	}
	return out, nil
}

func (s *Service) startRun(ctx context.Context, p api.StartRunParams) (api.Run, error) {
	goal := strings.TrimSpace(p.Goal)
	if goal == "" {
		return api.Run{}, invalid("the message is empty")
	}
	if len(goal) > maxGoalBytes {
		return api.Run{}, invalid("the message is %d bytes; the limit is %d", len(goal), maxGoalBytes)
	}
	c, err := s.cfg.Store.GetChat(ctx, p.ChatID)
	if err != nil {
		return api.Run{}, err
	}
	if err := s.cfg.Providers.Check(c.Transport); err != nil {
		return api.Run{}, invalid("%v", err)
	}
	var summary string
	if p.WithSummary {
		text, n, err := s.summaryText(ctx, c.ProjectID)
		if err != nil {
			return api.Run{}, err
		}
		if n > 0 {
			summary = text
		}
	}
	r, err := s.runner.Create(ctx, run.StartRequest{ProjectID: c.ProjectID, ChatID: c.ID, Goal: goal, Context: summary, Limits: s.cfg.Limits})
	if err != nil {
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
		out.Actions = append(out.Actions, actionOut(a))
	}
	return out, nil
}

func actionOut(a store.Action) api.Action {
	out := api.Action{ID: a.ID, Step: a.Step, Idx: a.Idx, Tool: a.Tool, Args: clip(a.Args, maxViewArgs, "…"), State: string(a.State)}
	if a.Result != "" {
		var res protocol.ToolResult
		if json.Unmarshal([]byte(a.Result), &res) == nil {
			out.Status = string(res.Status)
			out.Output = clip(res.Output, maxViewOutput, "\n[…]")
			out.Error = clip(res.Error, maxViewOutput, "…")
			out.Truncated = res.Truncated || len(res.Output) > maxViewOutput
		}
	}
	if a.Proposal != "" {
		if p, err := run.ProposalOf(a); err == nil {
			out.Proposal = &api.Proposal{
				Path: p.Path, Create: p.Create, Diff: clip(p.Diff, maxViewDiff, "\n[diff truncated]\n"),
				Added: p.Stats.Added, Removed: p.Stats.Removed, DiffTruncated: len(p.Diff) > maxViewDiff,
			}
		}
	}
	return out
}

func (s *Service) decide(ctx context.Context, p api.DecideParams) (api.Run, error) {
	if err := s.runner.Decide(ctx, p.RunID, p.ActionID, p.Approve); err != nil {
		return api.Run{}, err
	}
	return s.continueRun(ctx, p.RunID)
}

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

func (s *Service) cancel(ctx context.Context, p api.RunParams) (api.Run, error) {
	r, err := s.runner.Cancel(ctx, p.RunID)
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

// OpenEnv abre la raíz del proyecto al que está fijada una ejecución, con las
// herramientas de lectura, apply_patch y run_tests. Las salidas de run_tests
// van a <dataDir>/outputs/<proyecto>, fuera de la raíz del proyecto.
func OpenEnv(dataDir string) func(context.Context, store.Project) (*run.Env, error) {
	return func(_ context.Context, p store.Project) (*run.Env, error) {
		ws, err := workspace.New([]workspace.RootSpec{{Name: "project", Path: p.RootPath}}, workspace.Options{})
		if err != nil {
			return nil, err
		}
		reg := tools.NewRegistry()
		if err := ws.Register(reg); err != nil {
			ws.Close()
			return nil, err
		}
		tester, err := testrun.New(testrun.Config{Workspace: ws, OutputDir: filepath.Join(dataDir, "outputs", p.ID)})
		if err == nil {
			err = tester.Register(reg)
		}
		if err != nil {
			ws.Close()
			return nil, err
		}
		return &run.Env{Tools: reg, Patcher: ws, Close: ws.Close}, nil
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
