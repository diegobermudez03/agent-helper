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
	"time"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/connectors"
	"github.com/diegobermudez03/agent-helper/engine/internal/doctext"
	"github.com/diegobermudez03/agent-helper/engine/internal/files"
	"github.com/diegobermudez03/agent-helper/engine/internal/httpreq"
	"github.com/diegobermudez03/agent-helper/engine/internal/keyring"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
	"github.com/diegobermudez03/agent-helper/engine/internal/memsec"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/nodeenv"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/pyenv"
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
	maxTitleBytes = 200
	// maxMemoryBytes es el tope de la memoria de un proyecto: viaja en el
	// primer mensaje de cada chat nuevo (~4k tokens).
	maxMemoryBytes = protocol.MaxMemoryBytes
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
	// Home es la carpeta personal: el directorio de los proyectos sin carpeta
	// elegida y la base de las protecciones de rutas sensibles. Vacío =
	// os.UserHomeDir().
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
	// LogFiles son los registros de los que el informe para soporte saca sus
	// últimas líneas de error. KeyringName ("system" o "memory") va al
	// informe.
	LogFiles    []string
	KeyringName string
	// PyEnv es el Python incluido (ADR-0031): los comandos y los servidores
	// MCP ven su bin/ primero en el PATH. nil = sin Python incluido.
	PyEnv *pyenv.Env
	// NodeEnv es el Node incluido (ADR-0035): node, npm y npx para los
	// comandos y los servidores MCP de npx. nil = sin Node incluido.
	NodeEnv *nodeenv.Env
	// MCPRegistry es el registro de servidores MCP en el que busca
	// mcp_search (TASK-055): vacío = el oficial, "off" = ninguno.
	// MCPCatalog reemplaza el catálogo revisado (pruebas; nil = el del
	// motor).
	MCPRegistry string
	MCPCatalog  []connectors.Entry
	Logf        func(format string, args ...any)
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
	// connectors da mcp_search y mcp_propose; conns guarda los valores y la
	// fase de las propuestas de conectores (TASK-055).
	connectors *connectors.Connectors
	conns      connectorState
	// xfers guarda los archivos de proyecto que se exportan o se suben a
	// trozos (TASK-032).
	xfers transfers
	// maps guarda el mapa de la carpeta de cada proyecto (TASK-052).
	maps folderMaps
	// procs son los procesos en segundo plano de las tareas (TASK-054);
	// procWG espera a los que se detienen al terminar una tarea.
	procs  *command.Procs
	procWG sync.WaitGroup

	ctx context.Context // vive lo que el motor; se fija en Start
	wg  sync.WaitGroup
	// envWG espera la goroutine que arranca el Node incluido tras Python.
	envWG sync.WaitGroup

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
		hostEnv = hostEnvText(cfg.PyEnv, cfg.NodeEnv)
	}
	s.files = files.New(filesDir(cfg.DataDir))
	s.progress = map[string]api.Progress{}
	s.mcp = mcp.NewManager(mcp.ManagerConfig{Catalog: s.mcpCatalog, ClientVersion: version.Engine, Logf: cfg.Logf,
		Files: s.files, OnProgress: s.setProgress})
	s.connectors = connectors.New(connectors.Config{Registry: cfg.MCPRegistry, Catalog: cfg.MCPCatalog, Installer: installer{s}})
	s.procs = command.NewProcs(filepath.Join(cfg.DataDir, "procs"), cfg.Logf)
	s.runner = run.New(run.Config{
		Store:    cfg.Store,
		OpenEnv:  openEnv(cfg.DataDir, cfg.Home, s.mcp, s.files, s.connectors, cfg.Extract, cfg.Trash, bundledEnv{cfg.PyEnv, cfg.NodeEnv}, attachedFor(cfg.Store), s.procs),
		OnEvent:  s.onEvent,
		ModelFor: s.modelFor,
		Home:     cfg.Home,
		HostEnv:  hostEnv,
		HandoffContext: func(ctx context.Context, r store.Run) (string, error) {
			pr, err := cfg.Store.GetProject(ctx, r.ProjectID)
			if err != nil {
				return "", err
			}
			text, useful, err := s.contextText(ctx, pr, true, true, r.ID)
			if !useful {
				text = ""
			}
			// La conversación nueva tampoco ha visto la carpeta.
			return withFolderMap(s.folderMap(ctx, pr), text), err
		},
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
	if s.cfg.PyEnv != nil {
		s.cfg.PyEnv.Start(ctx)
	}
	if s.cfg.NodeEnv != nil {
		// Node se descarga después de Python, que la IA usa más: así no se
		// reparten la conexión.
		s.envWG.Add(1)
		go func() {
			defer s.envWG.Done()
			s.cfg.PyEnv.Wait()
			if ctx.Err() == nil {
				s.cfg.NodeEnv.Start(ctx)
			}
		}()
	}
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
	if s.cfg.PyEnv != nil {
		s.cfg.PyEnv.Wait()
	}
	s.envWG.Wait()
	s.cfg.NodeEnv.Wait()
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
		api.MethodProvidersList:         handle(s.providers),
		api.MethodProjectsList:          handle(s.projects),
		api.MethodProjectsAdd:           handle(s.addProject),
		api.MethodProjectsCreate:        handle(s.createProject),
		api.MethodProjectsGet:           handle(s.getProject),
		api.MethodProjectsUpdate:        handle(s.updateProject),
		api.MethodProjectsSetMemory:     handle(s.setMemory),
		api.MethodProjectsSummary:       handle(s.summary),
		api.MethodProjectsHistory:       handle(s.history),
		api.MethodProjectsCheckFiles:    handle(s.checkFiles),
		api.MethodProjectsAttachments:   handle(s.attachments),
		api.MethodProjectsDetach:        handle(s.detach),
		api.MethodProjectsExport:        handle(s.exportProject),
		api.MethodProjectsExportChunk:   handle(s.exportChunk),
		api.MethodProjectsUpload:        handle(s.uploadProject),
		api.MethodProjectsImport:        handle(s.importProject),
		api.MethodChatsList:             handle(s.chats),
		api.MethodChatsCreate:           handle(s.createChat),
		api.MethodRunsList:              handle(s.runs),
		api.MethodRunsStart:             handle(s.startRun),
		api.MethodRunsGet:               handle(s.getRun),
		api.MethodRunsDecide:            handle(s.decide),
		api.MethodRunsDecideAll:         handle(s.decideAll),
		api.MethodRunsApproveConnector:  handle(s.approveConnector),
		api.MethodPermissionsRules:      handle(s.rules),
		api.MethodPermissionsRemoveRule: handle(s.removeRule),
		api.MethodRunsResolve:           handle(s.resolve),
		api.MethodRunsCancel:            handle(s.cancel),
		api.MethodRunsStopProcess:       handle(s.stopProcess),
		api.MethodRunsResume:            handle(s.resume),
		api.MethodRunsReply:             handle(s.reply),
		api.MethodRunsMessageTooLong:    handle(s.messageTooLong),
		api.MethodRunsNewConversation:   handle(s.newConversation),
		api.MethodRunsUndoPreview:       handle(s.undoPreview),
		api.MethodRunsUndo:              handle(s.undo),
		api.MethodMCPList:               handle(s.mcpList),
		api.MethodMCPSave:               handle(s.mcpSave),
		api.MethodMCPRemove:             handle(s.mcpRemove),
		api.MethodMCPTest:               handle(s.mcpTest),
		api.MethodMCPConnect:            handle(s.mcpConnect),
		api.MethodMCPDisconnect:         handle(s.mcpDisconnect),
		api.MethodMCPCatalog:            handle(s.mcpCatalogList),
		api.MethodEngineShutdown:        handle(s.shutdown),
		api.MethodSupportReport:         handle(s.supportReport),
		api.MethodMetricsGet:            handle(s.metrics),
		api.MethodEnvStatus:             handle(s.envStatus),
		api.MethodEnvRepair:             handle(s.envRepair),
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
	case errors.As(err, &inv), errors.Is(err, run.ErrInvalid):
		code = api.CodeInvalid
	case errors.Is(err, store.ErrNotFound):
		code = api.CodeNotFound
	case errors.Is(err, store.ErrChatBusy):
		code = api.CodeChatBusy
	case errors.Is(err, store.ErrMemoryChanged), errors.Is(err, errUndoConflict):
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
		out.Projects = append(out.Projects, s.projectOut(p))
	}
	return out, nil
}

func (s *Service) projectOut(p store.Project) api.Project {
	out := api.Project{ID: p.ID, Name: p.Name, Workdir: p.Workdir, MemoryRev: p.MemoryRev, PermissionMode: string(p.PermissionMode),
		CreatedAt: p.CreatedAt.UnixMilli()}
	if p.Workdir == "" {
		out.Workdir, out.WorkdirIsHome = s.cfg.Home, true
	}
	out.Root = out.Workdir
	if !p.MemoryUpdatedAt.IsZero() {
		out.MemoryUpdatedAt = p.MemoryUpdatedAt.UnixMilli()
	}
	return out
}

func (s *Service) projectDetail(p store.Project) api.ProjectDetail {
	out := api.ProjectDetail{Project: s.projectOut(p), Memory: p.Memory}
	secs, _ := memsec.Parse(p.Memory)
	for _, name := range memsec.Names {
		if text := secs[name]; text != "" {
			sec := api.MemorySection{Name: name, Text: text}
			if at := p.MemorySectionTimes[name]; !at.IsZero() {
				sec.UpdatedAt = at.UnixMilli()
			}
			out.MemorySections = append(out.MemorySections, sec)
		}
	}
	return out
}

// memoryProposalReason dice por qué la memoria que propuso la IA no se
// guardó sola: acorta las decisiones guardadas o el usuario editó la
// memoria durante el ciclo.
func (s *Service) memoryProposalReason(r store.Run) string {
	if r.MemoryProposal == "" {
		return ""
	}
	p, err := s.cfg.Store.GetProject(context.Background(), r.ProjectID)
	if err != nil {
		return ""
	}
	cur, _ := memsec.Parse(p.Memory)
	prop, _ := memsec.Parse(r.MemoryProposal)
	if memsec.Shrinks(cur[memsec.Decisions], prop[memsec.Decisions]) {
		return "decisions"
	}
	return "conflict"
}

// checkWorkdir valida una carpeta elegida por el usuario y la devuelve
// resuelta (sin symlinks). Si es la carpeta personal, devuelve "" (el
// proyecto sigue a la personal).
func (s *Service) checkWorkdir(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", invalid("the folder must be an absolute path (got %q)", dir)
	}
	real, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		return "", invalid("folder: %v", err)
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return "", invalid("%s is not a folder", real)
	}
	if err := workspace.CheckRoot(real, s.cfg.Home); err != nil {
		return "", invalid("%v", err)
	}
	if real == s.cfg.Home {
		return "", nil
	}
	return real, nil
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", invalid("the project name is empty")
	}
	if len(name) > maxTitleBytes {
		name = clip(name, maxTitleBytes, "…")
	}
	return name, nil
}

func (s *Service) addProject(ctx context.Context, p api.AddProjectParams) (api.Project, error) {
	dir, err := s.checkWorkdir(p.Root)
	if err != nil {
		return api.Project{}, err
	}
	name := filepath.Base(dir)
	if dir == "" {
		dir = s.cfg.Home // la personal como carpeta explícita, como antes
		name = filepath.Base(dir)
	}
	pr, err := s.cfg.Store.EnsureProject(ctx, name, dir)
	if err != nil {
		return api.Project{}, err
	}
	return s.projectOut(pr), nil
}

func (s *Service) createProject(ctx context.Context, p api.CreateProjectParams) (api.ProjectDetail, error) {
	name, err := cleanName(p.Name)
	if err != nil {
		return api.ProjectDetail{}, err
	}
	dir := ""
	if p.Workdir != "" {
		if dir, err = s.checkWorkdir(p.Workdir); err != nil {
			return api.ProjectDetail{}, err
		}
	}
	pr, err := s.cfg.Store.CreateProject(ctx, name, dir)
	if err != nil {
		return api.ProjectDetail{}, err
	}
	return s.projectDetail(pr), nil
}

func (s *Service) getProject(ctx context.Context, p api.ProjectParams) (api.ProjectDetail, error) {
	pr, err := s.cfg.Store.GetProject(ctx, p.ProjectID)
	if err != nil {
		return api.ProjectDetail{}, err
	}
	return s.projectDetail(pr), nil
}

func (s *Service) updateProject(ctx context.Context, p api.UpdateProjectParams) (api.ProjectDetail, error) {
	if _, err := s.cfg.Store.GetProject(ctx, p.ProjectID); err != nil {
		return api.ProjectDetail{}, err
	}
	var name, dir string
	var err error
	if p.Name != nil {
		if name, err = cleanName(*p.Name); err != nil {
			return api.ProjectDetail{}, err
		}
	}
	if p.Workdir != nil && *p.Workdir != "" {
		if dir, err = s.checkWorkdir(*p.Workdir); err != nil {
			return api.ProjectDetail{}, err
		}
	}
	mode := store.PermissionMode("")
	if p.PermissionMode != nil {
		if mode = store.PermissionMode(*p.PermissionMode); !mode.Valid() {
			return api.ProjectDetail{}, invalid("permission_mode must be %s, %s or %s (got %q)",
				api.PermissionAsk, api.PermissionAcceptEdits, api.PermissionNoAsk, *p.PermissionMode)
		}
	}
	if p.Name != nil {
		if err := s.cfg.Store.RenameProject(ctx, p.ProjectID, name); err != nil {
			return api.ProjectDetail{}, err
		}
	}
	if p.Workdir != nil {
		if err := s.cfg.Store.SetProjectWorkdir(ctx, p.ProjectID, dir); err != nil {
			return api.ProjectDetail{}, err
		}
	}
	if mode != "" {
		if err := s.cfg.Store.SetPermissionMode(ctx, p.ProjectID, mode); err != nil {
			return api.ProjectDetail{}, err
		}
		s.cfg.Logf("project %s: permission mode %s", p.ProjectID, mode)
	}
	return s.getProject(ctx, api.ProjectParams{ProjectID: p.ProjectID})
}

func (s *Service) setMemory(ctx context.Context, p api.SetMemoryParams) (api.ProjectDetail, error) {
	mem := strings.TrimSpace(p.Memory)
	if len(mem) > maxMemoryBytes {
		return api.ProjectDetail{}, invalid("the memory is %d bytes; the limit is %d", len(mem), maxMemoryBytes)
	}
	if !utf8.ValidString(mem) {
		return api.ProjectDetail{}, invalid("the memory is not valid UTF-8")
	}
	if _, err := s.cfg.Store.SetMemory(ctx, p.ProjectID, mem, p.BaseRev); err != nil {
		return api.ProjectDetail{}, err
	}
	return s.getProject(ctx, api.ProjectParams{ProjectID: p.ProjectID})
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
	return api.Chat{ID: c.ID, ProjectID: c.ProjectID, Title: c.Title, Provider: c.Transport, CreatedAt: c.CreatedAt.UnixMilli(),
		Conversation: c.Conversation, ConversationBytes: c.ConversationBytes}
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
		ID: r.ID, ProjectID: r.ProjectID, ChatID: r.ChatID, Workdir: r.Workdir, State: string(r.State), Reason: r.Reason,
		FinalText: r.FinalText, StepCount: r.StepCount, ActiveMs: r.ActiveMs,
		CreatedAt: r.CreatedAt.UnixMilli(), UpdatedAt: r.UpdatedAt.UnixMilli(),
		Driving: driving, DriverError: derr, WithSummary: strings.Contains(r.Context, contextHeader), // el mapa de la carpeta no es resumen
		ShortIntro: r.Intro == store.IntroShort, MaxMessageBytes: r.MaxMessageBytes,
		MemorySavedRev: r.MemorySavedRev, MemoryProposal: r.MemoryProposal, MemoryProposalReason: s.memoryProposalReason(r),
	}
	out.Goal, out.Attachments = attachmentsOf(r.Goal)
	if r.NewConversation() {
		out.NewConversation, out.HandoffReason, out.HandoffProvider = true, r.HandoffReason, r.SwitchProvider()
	}
	out.NotesRequest, out.ConversationBudget = r.NotesRequest(), r.ConversationBudget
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
	pr, err := s.cfg.Store.GetProject(ctx, c.ProjectID)
	if err != nil {
		return api.Run{}, err
	}
	prev, err := s.cfg.Store.ListRuns(ctx, c.ID)
	if err != nil {
		return api.Run{}, err
	}
	// Primer ciclo del chat (o conversación nueva del proveedor): todas las
	// instrucciones y la memoria. Si no, un recordatorio, y la memoria solo
	// si cambió desde la que vio el chat (la que entregó o guardó el último
	// ciclo).
	// Si la conversación del proveedor ya llegó a su tope, el ciclo empieza
	// en una nueva (ADR-0023), con todo lo que lleva un primer ciclo.
	// El usuario escribe desde otro chat web que el del chat (TASK-040): la
	// tarea anterior siguió en otro sitio, o vuelve al de antes. El ciclo
	// empieza en una conversación nueva de ese sitio.
	transport, switchTo := c.Transport, ""
	if p.Provider != "" && p.Provider != c.Transport {
		if err := s.checkSwitch(c, p.Provider, false); err != nil {
			return api.Run{}, err
		}
		transport = p.Provider
		if len(prev) == 0 {
			// Un chat sin ciclos no tiene conversación que traspasar.
			if err := s.cfg.Store.SetChatTransport(ctx, c.ID, transport); err != nil {
				return api.Run{}, err
			}
		} else {
			switchTo = transport
		}
	}
	site := s.cfg.Providers.Budget(transport, p.PaidPlan)
	budget := site.Conversation
	handoff := ""
	if switchTo != "" {
		handoff = run.HandoffSwitch
	} else if budget > 0 && len(prev) > 0 && c.ConversationBytes >= budget {
		handoff = run.HandoffBudget
	}
	intro, seen := store.IntroFull, int64(-1)
	if len(prev) > 0 && !p.FreshConversation && handoff == "" {
		last := prev[len(prev)-1]
		intro, seen = store.IntroShort, last.MemoryBaseRev
		if last.MemorySavedRev > 0 {
			seen = last.MemorySavedRev
		}
	}
	withHistory := (p.WithSummary && intro == store.IntroFull) || handoff != ""
	context, useful, err := s.contextText(ctx, pr, pr.MemoryRev != seen, withHistory, "")
	if err != nil {
		return api.Run{}, err
	}
	if !useful {
		context = ""
	}
	limits := s.cfg.Limits
	if p.MaxSteps != 0 {
		limits.MaxSteps = p.MaxSteps
	}
	limits = site.apply(limits)
	if p.MessagesLeft != nil && s.cfg.Providers.MaxMessageBytes(transport) > 0 {
		left := min(max(*p.MessagesLeft, 0), 1000)
		limits.MessagesLeft = &left
	}
	maxMsg := s.cfg.Providers.MaxMessageBytes(transport)
	if handoff != "" && maxMsg > 0 && len(goal)+len(context)+firstMessageOverhead > maxMsg {
		// El resumen de las tareas anteriores no cabe con el mensaje: el
		// traspaso lleva solo la memoria.
		if context, useful, err = s.contextText(ctx, pr, true, false, ""); err != nil {
			return api.Run{}, err
		}
		if !useful {
			context = ""
		}
	}
	if intro == store.IntroFull || handoff != "" {
		// Primer mensaje de una conversación: lleva el mapa de la carpeta si
		// cabe (TASK-052).
		withMap := withFolderMap(s.folderMap(ctx, pr), context)
		if maxMsg <= 0 || len(goal)+len(withMap)+firstMessageOverhead <= maxMsg {
			context = withMap
		}
	}
	if size := len(goal) + len(context) + firstMessageOverhead; maxMsg > 0 && size > maxMsg {
		return api.Run{}, invalid("the message and the project context take about %d bytes; this chat accepts about %d per message. Shorten the message or the project memory", size, maxMsg)
	}
	attachBlock, unattach, err := s.attachFiles(ctx, pr, p.Attachments)
	if err != nil {
		return api.Run{}, err
	}
	if attachBlock != "" {
		goal += "\n\n" + attachBlock
		if size := len(goal) + len(context) + firstMessageOverhead; maxMsg > 0 && size > maxMsg {
			unattach()
			return api.Run{}, invalid("the message, the attached files list and the project context take about %d bytes; this chat accepts about %d per message. Shorten the message or attach fewer files", size, maxMsg)
		}
	}
	s.pruneUndo()
	base := pr.MemoryRev
	r, err := s.runner.Create(ctx, run.StartRequest{ProjectID: c.ProjectID, ChatID: c.ID, Goal: goal, Context: context, Limits: limits,
		Intro: intro, MaxMessageBytes: maxMsg, MemoryBaseRev: &base, ConversationBudget: budget, HandoffReason: handoff, HandoffProvider: switchTo,
		PaidPlan: p.PaidPlan && budget > 0})
	if err != nil {
		unattach()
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
	hs, err := s.cfg.Store.Handoffs(ctx, r.ID)
	if err != nil {
		return api.RunDetail{}, err
	}
	out := api.RunDetail{Run: s.runOut(r), Actions: make([]api.Action, 0, len(acts))}
	for _, h := range hs {
		out.Handoffs = append(out.Handoffs, api.Handoff{Step: h.Step, Conversation: h.Conversation, Reason: h.Reason,
			PrevBytes: h.PrevBytes, NotesBytes: h.NotesBytes, Provider: h.Provider, FromProvider: h.FromProvider, At: h.At.UnixMilli()})
	}
	for _, st := range steps {
		if st.Kind == store.StepContractError {
			out.ContractErrors++
		}
	}
	for _, a := range acts {
		v := actionOut(a)
		s.connectorLiveView(a, &v)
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
				ExitCode: p.ExitCode, TimedOut: p.TimedOut, DurationMS: p.DurationMS, Rule: p.Rule, RuleMatch: p.RuleMatch, RuleScope: p.RuleScope}
			if a.State == store.ActionAwaitingApproval {
				trustView(out.Command, a)
			}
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
		for _, h := range p.Headers {
			e.Headers = append(e.Headers, api.Header{Name: h.Name, Value: h.Value})
		}
		return e
	case mcp.CallTool:
		return mcpEffect(a.Proposal)
	case mcp.ReadTool:
		return mcpReadEffect(a.Proposal)
	case connectors.ProposeTool:
		return connectorEffect(a.Proposal)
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

func (s *Service) messageTooLong(ctx context.Context, p api.MessageTooLongParams) (api.Run, error) {
	n, err := s.runner.MessageTooLong(ctx, p.RunID, p.Step)
	if err != nil {
		return api.Run{}, err
	}
	s.cfg.Logf("run %s: the chat rejected a long message; messages now up to %d bytes", p.RunID, n)
	return s.continueRun(ctx, p.RunID)
}

func (s *Service) newConversation(ctx context.Context, p api.NewConversationParams) (api.Run, error) {
	if p.Reason == run.HandoffSwitch {
		return s.switchProvider(ctx, p)
	}
	if p.Reason != run.HandoffProvider && p.Reason != run.HandoffUser {
		return api.Run{}, invalid("reason must be %q, %q or %q", run.HandoffProvider, run.HandoffUser, run.HandoffSwitch)
	}
	if p.Provider != "" {
		return api.Run{}, invalid("provider goes only with reason %q", run.HandoffSwitch)
	}
	if err := s.runner.NewConversation(ctx, p.RunID, p.Step, p.Reason); err != nil {
		return api.Run{}, err
	}
	s.cfg.Logf("run %s: the next message goes to a new conversation (%s)", p.RunID, p.Reason)
	return s.continueRun(ctx, p.RunID)
}

// switchProvider sigue una tarea en otro chat web (TASK-040, ADR-0034).
func (s *Service) switchProvider(ctx context.Context, p api.NewConversationParams) (api.Run, error) {
	r, err := s.cfg.Store.GetRun(ctx, p.RunID)
	if err != nil {
		return api.Run{}, err
	}
	c, err := s.cfg.Store.GetChat(ctx, r.ChatID)
	if err != nil {
		return api.Run{}, err
	}
	// Volver al sitio del chat antes de que el otro responda deshace el
	// cambio: el texto va a una conversación nueva del sitio de siempre.
	if err := s.checkSwitch(c, p.Provider, r.SwitchProvider() != ""); err != nil {
		return api.Run{}, err
	}
	sw := run.Switch{Provider: p.Provider, MaxMessageBytes: s.cfg.Providers.MaxMessageBytes(p.Provider),
		ConversationBudget: s.cfg.Providers.ConversationBytes(p.Provider, p.PaidPlan), PaidPlan: p.PaidPlan}
	if err := s.runner.SwitchProvider(ctx, p.RunID, p.Step, sw); err != nil {
		return api.Run{}, err
	}
	s.cfg.Logf("run %s: the task continues in another chat (%s)", p.RunID, p.Provider)
	return s.continueRun(ctx, p.RunID)
}

// checkSwitch valida el chat web al que pasa un chat: otro sitio con sesión
// asistida, desde un chat que también lo es (un modelo local o simulado no
// tiene a dónde pasar). sameOK admite el sitio del propio chat.
func (s *Service) checkSwitch(c store.Chat, to string, sameOK bool) error {
	if kind, _, _ := strings.Cut(to, ":"); kind != kindAssisted {
		return invalid("a task can only continue in another web chat (assisted:<site>), not %q", to)
	}
	if err := s.cfg.Providers.Check(to); err != nil {
		return invalid("%v", err)
	}
	if kind, _, _ := strings.Cut(c.Transport, ":"); kind != kindAssisted {
		return invalid("chat %s uses %s, which is not a web chat", c.ID, c.Transport)
	}
	if to == c.Transport && !sameOK {
		return invalid("the chat already uses %s; ask for a new conversation instead", to)
	}
	return nil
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
// <dataDir>/outputs/<proyecto>, fuera del directorio.
func OpenEnv(dataDir string, extract doctext.Extractor) func(context.Context, store.Run) (*run.Env, error) {
	return openEnv(dataDir, "", nil, nil, nil, extract, nil, bundledEnv{}, nil, nil)
}

// openEnv es OpenEnv con la carpeta personal home (vacío = os.UserHomeDir();
// si el directorio es la carpeta personal, se excluyen sus zonas sensibles,
// workspace.HomeSecretPatterns) y con las herramientas MCP del motor
// (mcp_list y mcp_call) si m no es nil, y las de añadir conectores
// (mcp_search y mcp_propose) si conns no es nil. Antes de cada cambio de archivos
// guarda en <dataDir>/undo lo necesario para deshacerlo, y delete_path usa la
// papelera bin (nil = borra; ADR-0028). Los comandos ven primero el Python
// y el Node incluidos (nil = ninguno; ADR-0031, ADR-0035). attached da los archivos de fuera de
// la carpeta adjuntados al proyecto (nil = ninguno; ADR-0033): la IA los ve
// como "@attached/<nombre>" y run_command recibe su ruta en ATTACHED_<id>.
// procs da los procesos en segundo plano (nil = no disponibles; TASK-054):
// sus avisos llegan a la IA en el siguiente resultado (Env.Notices).
func openEnv(dataDir, home string, m *mcp.Manager, fs *files.Store, conns *connectors.Connectors, extract doctext.Extractor, bin trash.Func, bundled bundledEnv,
	attached func(context.Context, string) ([]store.Attachment, error), procs *command.Procs) func(context.Context, store.Run) (*run.Env, error) {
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
		var files []workspace.Attached
		var vars []string
		if attached != nil {
			list, err := attached(ctx, r.ProjectID)
			if err != nil {
				return nil, err
			}
			for _, a := range list {
				files = append(files, workspace.Attached{Name: a.Name, Path: a.Path})
				vars = append(vars, attachEnv(a.ID)+"="+a.Path)
			}
		}
		ws, err := workspace.New([]workspace.RootSpec{{Name: "project", Path: r.Workdir}},
			workspace.Options{Home: home, Extract: extract, UndoDir: undoDir(dataDir), Trash: bin, Attached: files})
		if err != nil {
			return nil, err
		}
		reg := tools.NewRegistry()
		if err := ws.Register(reg); err != nil {
			ws.Close()
			return nil, err
		}
		cc := command.Config{Workdir: r.Workdir, Home: h, OutputDir: filepath.Join(dataDir, "outputs", r.ProjectID), Login: true,
			Procs: procs, RunID: r.ID}
		if dirs := bundled.pathDirs(); len(dirs) > 0 {
			cc.PathFirst = dirs
			cc.Env = append(os.Environ(), bundled.vars()...)
		}
		if len(vars) > 0 {
			if cc.Env == nil {
				cc.Env = os.Environ()
			}
			cc.Env = append(cc.Env, vars...)
		}
		cmds, err := command.New(cc)
		if err == nil {
			err = cmds.Register(reg)
		}
		if err == nil {
			err = httpreq.New(httpreq.Config{UserAgent: "agent-helper/" + version.Engine, Files: fs}).Register(reg)
		}
		if err == nil && m != nil {
			err = m.Register(reg)
		}
		if err == nil && conns != nil {
			err = conns.Register(reg)
		}
		if err != nil {
			ws.Close()
			return nil, err
		}
		env := &run.Env{Tools: reg, Patcher: ws, Commander: cmds, Close: ws.Close}
		if procs != nil {
			env.Notices = func() string { return procs.TakeNotices(r.ID) }
			env.Background = func() []string { return procs.Running(r.ID) }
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
