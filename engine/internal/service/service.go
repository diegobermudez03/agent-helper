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
	"github.com/diegobermudez03/agent-helper/engine/internal/i18n"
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
	// firstMessageTitleBytes es el largo del nombre de un chat que nace con
	// su primer mensaje (sus primeras palabras, ADR-0043).
	firstMessageTitleBytes = 60
	// placeholderTitle es el nombre de un chat creado sin nombre, hasta su
	// primer mensaje.
	placeholderTitle = "Chat nuevo"
	// maxMemoryBytes es el tope de la memoria de un chat: viaja en el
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
	// Home es la carpeta personal: la base de las carpetas propias de los
	// chats ("Agent Helper/<nombre>") y de las protecciones de rutas
	// sensibles. Vacío = os.UserHomeDir().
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
	// License es "enforce" u "off" (vacío = DefaultLicenseMode): si el motor
	// restringe tareas nuevas al vencer la prueba (TASK-076). Now reemplaza el
	// reloj (pruebas).
	License string
	Now     func() time.Time
	Logf    func(format string, args ...any)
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
	if cfg.License == "" {
		cfg.License = DefaultLicenseMode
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
			c, err := cfg.Store.GetChat(ctx, r.ChatID)
			if err != nil {
				return "", err
			}
			text, useful, err := s.contextText(ctx, c, true, true, r.ID)
			if !useful {
				text = ""
			}
			// La conversación nueva tampoco ha visto la carpeta.
			return withFolderMap(s.folderMap(ctx, c.ID, r.Workdir), text), err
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
		api.MethodChatsList:             handle(s.chats),
		api.MethodChatsGet:              handle(s.getChat),
		api.MethodChatsCreate:           handle(s.createChat),
		api.MethodChatsUpdate:           handle(s.updateChat),
		api.MethodChatsRename:           handle(s.renameChat),
		api.MethodChatsSetMemory:        handle(s.setMemory),
		api.MethodChatsSummary:          handle(s.summary),
		api.MethodChatsHistory:          handle(s.history),
		api.MethodChatsCheckFiles:       handle(s.checkFiles),
		api.MethodChatsAttachments:      handle(s.attachments),
		api.MethodChatsDetach:           handle(s.detach),
		api.MethodChatsExport:           handle(s.exportChat),
		api.MethodChatsExportChunk:      handle(s.exportChunk),
		api.MethodChatsUpload:           handle(s.uploadChat),
		api.MethodChatsImport:           handle(s.importChats),
		api.MethodChatsPractice:         handle(s.createPractice),
		api.MethodChatsFolderKind:       handle(s.folderKind),
		api.MethodSettingsGet:           handle(s.settings),
		api.MethodLicenseStatus:         handle(s.licenseStatus),
		api.MethodSettingsUpdate:        handle(s.updateSettings),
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
		api.MethodRunsFiles:             handle(s.runFiles),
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
	out := &ipc.Error{Code: code, Message: err.Error()}
	if inv != nil {
		out.Reason, out.Params = inv.reason, inv.params
	}
	return out
}

// --- proveedores, proyectos y chats -----------------------------------------

func (s *Service) providers(ctx context.Context, _ struct{}) (api.ProvidersResult, error) {
	return s.cfg.Providers.List(ctx), nil
}

// --- chats -------------------------------------------------------------------

func (s *Service) chats(ctx context.Context, p api.ChatsParams) (api.ChatsResult, error) {
	if p.Limit < 0 {
		return api.ChatsResult{}, invalid("limit must not be negative")
	}
	cs, err := s.cfg.Store.ListChats(ctx, p.Limit, p.IncludeSite)
	if err != nil {
		return api.ChatsResult{}, err
	}
	global, err := s.cfg.Store.GlobalPermissionMode(ctx)
	if err != nil {
		return api.ChatsResult{}, err
	}
	out := api.ChatsResult{Chats: make([]api.Chat, 0, len(cs))}
	for _, c := range cs {
		ch := s.chatOut(c.Chat, global)
		ch.ActiveRunID, ch.ActiveRunState = c.ActiveRunID, string(c.ActiveRunState)
		ch.LastActivity, ch.Runs = c.LastActivity.UnixMilli(), c.Runs
		out.Chats = append(out.Chats, ch)
	}
	return out, nil
}

// chatOut es el chat para la API; global es el modo de permisos global.
func (s *Service) chatOut(c store.Chat, global store.PermissionMode) api.Chat {
	out := api.Chat{ID: c.ID, Title: c.Title, TitleSource: string(c.TitleSource), Provider: c.Transport, Origin: string(c.Origin),
		Workdir: run.ResolveWorkdir(c, s.cfg.Home), WorkdirIsHome: c.Workdir == store.WorkdirHome,
		PermissionMode: string(c.PermissionMode), EffectivePermissionMode: string(global), MemoryRev: c.MemoryRev,
		CreatedAt: c.CreatedAt.UnixMilli(), LastActivity: c.CreatedAt.UnixMilli(),
		Conversation: c.Conversation, ConversationBytes: c.ConversationBytes}
	if c.PermissionMode != "" {
		out.EffectivePermissionMode = string(c.PermissionMode)
	}
	out.WorkdirOwn = c.Workdir == "" || (c.OwnWorkdir != "" && c.Workdir == c.OwnWorkdir)
	if out.Workdir == "" && s.cfg.Home != "" {
		out.WorkdirPlanned = filepath.Join(s.cfg.Home, run.ChatsFolder, run.FolderName(c.Title))
	}
	if !c.MemoryUpdatedAt.IsZero() {
		out.MemoryUpdatedAt = c.MemoryUpdatedAt.UnixMilli()
	}
	return out
}

// chatDetail es el chat con su memoria, su actividad y su tarea sin terminar.
func (s *Service) chatDetail(ctx context.Context, c store.Chat) (api.ChatDetail, error) {
	global, err := s.cfg.Store.GlobalPermissionMode(ctx)
	if err != nil {
		return api.ChatDetail{}, err
	}
	out := api.ChatDetail{Chat: s.chatOut(c, global), Memory: c.Memory}
	runs, err := s.cfg.Store.ListRuns(ctx, c.ID)
	if err != nil {
		return api.ChatDetail{}, err
	}
	out.Runs = len(runs)
	for _, r := range runs {
		out.LastActivity = max(out.LastActivity, r.UpdatedAt.UnixMilli())
		if !r.State.Terminal() {
			out.ActiveRunID, out.ActiveRunState = r.ID, string(r.State)
		}
	}
	secs, _ := memsec.Parse(c.Memory)
	for _, name := range memsec.Names {
		if text := secs[name]; text != "" {
			sec := api.MemorySection{Name: name, Text: text}
			if at := c.MemorySectionTimes[name]; !at.IsZero() {
				sec.UpdatedAt = at.UnixMilli()
			}
			out.MemorySections = append(out.MemorySections, sec)
		}
	}
	return out, nil
}

// memoryProposalReason dice por qué la memoria que propuso la IA no se
// guardó sola: acorta las decisiones guardadas o el usuario editó la
// memoria durante el ciclo.
func (s *Service) memoryProposalReason(r store.Run) string {
	if r.MemoryProposal == "" {
		return ""
	}
	c, err := s.cfg.Store.GetChat(context.Background(), r.ChatID)
	if err != nil {
		return ""
	}
	cur, _ := memsec.Parse(c.Memory)
	prop, _ := memsec.Parse(r.MemoryProposal)
	if memsec.Shrinks(cur[memsec.Decisions], prop[memsec.Decisions]) {
		return "decisions"
	}
	return "conflict"
}

// checkWorkdir valida una carpeta elegida por el usuario y la devuelve como
// se guarda en el chat: resuelta (sin symlinks), o store.WorkdirHome si es la
// carpeta personal.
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
		return store.WorkdirHome, nil
	}
	return real, nil
}

func cleanTitle(title string) (string, error) {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		return "", invalid("the chat title is empty")
	}
	if len(title) > maxTitleBytes {
		title = clip(title, maxTitleBytes, "…")
	}
	return title, nil
}

// titleFromMessage es el nombre de un chat nuevo: las primeras palabras del
// primer mensaje (ADR-0043), sin la lista de adjuntos.
func titleFromMessage(goal string) string {
	words := strings.Fields(goal)
	var b strings.Builder
	for _, w := range words {
		if b.Len() > 0 && b.Len()+1+len(w) > firstMessageTitleBytes {
			b.WriteString("…")
			break
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w)
		if b.Len() >= firstMessageTitleBytes {
			break
		}
	}
	title := clip(b.String(), maxTitleBytes, "…")
	if strings.TrimSpace(title) == "" {
		return "Chat"
	}
	return title
}

// parseMode valida un modo de permisos; empty dice si vale "" (el global).
func parseMode(mode string, empty bool) (store.PermissionMode, error) {
	m := store.PermissionMode(mode)
	if m.Valid() || (empty && m == "") {
		return m, nil
	}
	return "", invalid("permission_mode must be %s, %s or %s (got %q)", api.PermissionAsk, api.PermissionAcceptEdits, api.PermissionNoAsk, mode)
}

func (s *Service) getChat(ctx context.Context, p api.ChatParams) (api.ChatDetail, error) {
	c, err := s.cfg.Store.GetChat(ctx, p.ChatID)
	if err != nil {
		return api.ChatDetail{}, err
	}
	return s.chatDetail(ctx, c)
}

func (s *Service) createChat(ctx context.Context, p api.CreateChatParams) (api.ChatDetail, error) {
	// Sin nombre: el panel lo crea antes del primer mensaje para darle una
	// carpeta o un modo (TASK-070); el primer mensaje le pone nombre.
	title, source := placeholderTitle, store.TitleFirstMessage
	if strings.TrimSpace(p.Title) != "" {
		var err error
		if title, err = cleanTitle(p.Title); err != nil {
			return api.ChatDetail{}, err
		}
		source = store.TitleUser
	}
	if err := s.cfg.Providers.Check(p.Provider); err != nil {
		return api.ChatDetail{}, invalid("%v", err)
	}
	mode, err := parseMode(p.PermissionMode, true)
	if err != nil {
		return api.ChatDetail{}, err
	}
	dir := ""
	if p.Workdir != "" {
		if dir, err = s.checkWorkdir(p.Workdir); err != nil {
			return api.ChatDetail{}, err
		}
	}
	c, err := s.cfg.Store.CreateChat(ctx, store.NewChat{Title: title, TitleSource: source, Transport: p.Provider,
		Workdir: dir, PermissionMode: mode})
	if err != nil {
		return api.ChatDetail{}, err
	}
	return s.chatDetail(ctx, c)
}

func (s *Service) updateChat(ctx context.Context, p api.UpdateChatParams) (api.ChatDetail, error) {
	if _, err := s.cfg.Store.GetChat(ctx, p.ChatID); err != nil {
		return api.ChatDetail{}, err
	}
	var dir string
	var err error
	if p.Workdir != nil && *p.Workdir != "" {
		if dir, err = s.checkWorkdir(*p.Workdir); err != nil {
			return api.ChatDetail{}, err
		}
	}
	var mode store.PermissionMode
	if p.PermissionMode != nil {
		if mode, err = parseMode(*p.PermissionMode, true); err != nil {
			return api.ChatDetail{}, err
		}
	}
	if p.Workdir != nil {
		if dir == "" {
			err = s.cfg.Store.ResetChatWorkdir(ctx, p.ChatID)
		} else {
			err = s.cfg.Store.SetChatWorkdir(ctx, p.ChatID, dir)
		}
		if err != nil {
			return api.ChatDetail{}, err
		}
	}
	if p.PermissionMode != nil {
		if err := s.cfg.Store.SetChatPermissionMode(ctx, p.ChatID, mode); err != nil {
			return api.ChatDetail{}, err
		}
		s.cfg.Logf("chat %s: permission mode %q", p.ChatID, string(mode))
	}
	return s.getChat(ctx, api.ChatParams{ChatID: p.ChatID})
}

func (s *Service) renameChat(ctx context.Context, p api.RenameChatParams) (api.ChatDetail, error) {
	title, err := cleanTitle(p.Title)
	if err != nil {
		return api.ChatDetail{}, err
	}
	if err := s.cfg.Store.RenameChat(ctx, p.ChatID, title, store.TitleUser); err != nil {
		return api.ChatDetail{}, err
	}
	return s.getChat(ctx, api.ChatParams{ChatID: p.ChatID})
}

func (s *Service) setMemory(ctx context.Context, p api.SetMemoryParams) (api.ChatDetail, error) {
	mem := strings.TrimSpace(p.Memory)
	if len(mem) > maxMemoryBytes {
		return api.ChatDetail{}, invalid("the memory is %d bytes; the limit is %d", len(mem), maxMemoryBytes)
	}
	if !utf8.ValidString(mem) {
		return api.ChatDetail{}, invalid("the memory is not valid UTF-8")
	}
	if _, err := s.cfg.Store.SetMemory(ctx, p.ChatID, mem, p.BaseRev); err != nil {
		return api.ChatDetail{}, err
	}
	return s.getChat(ctx, api.ChatParams{ChatID: p.ChatID})
}

func (s *Service) settings(ctx context.Context, _ struct{}) (api.Settings, error) {
	mode, err := s.cfg.Store.GlobalPermissionMode(ctx)
	if err != nil {
		return api.Settings{}, err
	}
	lang, err := s.cfg.Store.UILanguage(ctx)
	return api.Settings{PermissionMode: string(mode), UILanguage: lang}, err
}

func (s *Service) updateSettings(ctx context.Context, p api.UpdateSettingsParams) (api.Settings, error) {
	if p.PermissionMode != nil {
		mode, err := parseMode(*p.PermissionMode, false)
		if err != nil {
			return api.Settings{}, err
		}
		if err := s.cfg.Store.SetGlobalPermissionMode(ctx, mode); err != nil {
			return api.Settings{}, err
		}
		s.cfg.Logf("global permission mode %s", mode)
	}
	if p.UILanguage != nil {
		if !i18n.Valid(*p.UILanguage) {
			return api.Settings{}, invalid("unknown interface language %q", *p.UILanguage)
		}
		if err := s.cfg.Store.SetUILanguage(ctx, *p.UILanguage); err != nil {
			return api.Settings{}, err
		}
	}
	return s.settings(ctx, struct{}{})
}

// --- ejecuciones -------------------------------------------------------------

func (s *Service) runOut(r store.Run) api.Run {
	driving, derr := s.driver(r.ID)
	out := api.Run{
		ID: r.ID, ChatID: r.ChatID, Workdir: r.Workdir, State: string(r.State), Reason: r.Reason,
		FinalText: r.FinalText, StepCount: r.StepCount, ActiveMs: r.ActiveMs,
		CreatedAt: r.CreatedAt.UnixMilli(), UpdatedAt: r.UpdatedAt.UnixMilli(),
		Driving: driving, DriverError: derr, WithSummary: strings.Contains(r.Context, contextHeader), // el mapa de la carpeta no es resumen
		ShortIntro: r.Intro == store.IntroShort, OutsideMessages: r.OutsideMessages, Resent: r.Resent, MaxMessageBytes: r.MaxMessageBytes,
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

func (s *Service) startRun(ctx context.Context, p api.StartRunParams) (_ api.Run, err error) {
	if err := s.checkLicenseToStart(ctx); err != nil {
		return api.Run{}, err
	}
	goal := strings.TrimSpace(p.Goal)
	if goal == "" {
		return api.Run{}, invalid("the message is empty")
	}
	if len(goal) > maxGoalBytes {
		return api.Run{}, invalid("the message is %d bytes; the limit is %d", len(goal), maxGoalBytes)
	}
	if p.OutsideMessages < 0 {
		return api.Run{}, invalid("outside_messages must not be negative")
	}
	c, created, err := s.chatForRun(ctx, p, goal)
	if err != nil {
		return api.Run{}, err
	}
	// Un chat que nace con este mensaje y no llega a empezar no se queda.
	defer func() {
		if created && err != nil {
			s.cfg.Store.DeleteChat(context.WithoutCancel(ctx), c.ID)
		}
	}()
	if err := s.cfg.Providers.Check(c.Transport); err != nil {
		return api.Run{}, invalid("%v", err)
	}
	prev, err := s.cfg.Store.ListRuns(ctx, c.ID)
	if err != nil {
		return api.Run{}, err
	}
	if !created && len(prev) == 0 && c.TitleSource == store.TitleFirstMessage {
		// Creado sin nombre (chats.create): el primer mensaje se lo pone,
		// antes de que su primera tarea cree la carpeta con ese nombre.
		title := titleFromMessage(goal)
		if err := s.cfg.Store.RenameChat(ctx, c.ID, title, store.TitleFirstMessage); err != nil {
			return api.Run{}, err
		}
		c.Title = title
	}
	if !created && len(prev) == 0 && p.OutsideMessages > 0 && c.Origin != store.OriginSite {
		// Creado antes del primer mensaje (chats.create) en una conversación
		// en la que la persona ya escribía a mano (ADR-0044).
		if err := s.cfg.Store.SetChatOrigin(ctx, c.ID, store.OriginSite); err != nil {
			return api.Run{}, err
		}
		c.Origin = store.OriginSite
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
	if p.FreshConversation && switchTo == "" && len(prev) > 0 && c.ConversationBytes > 0 {
		// El usuario ya abrió una conversación nueva: no hay que traspasar
		// por tamaño, y su tamaño empieza aquí.
		if err := s.cfg.Store.FreshConversation(ctx, c.ID); err != nil {
			return api.Run{}, err
		}
		c.Conversation++
		c.ConversationBytes = 0
	}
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
	context, useful, err := s.contextText(ctx, c, c.MemoryRev != seen, withHistory, "")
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
	maxMsg := s.cfg.Providers.MaxMessageBytes(transport)
	if handoff != "" && maxMsg > 0 && len(goal)+len(context)+firstMessageOverhead > maxMsg {
		// El resumen de las tareas anteriores no cabe con el mensaje: el
		// traspaso lleva solo la memoria.
		if context, useful, err = s.contextText(ctx, c, true, false, ""); err != nil {
			return api.Run{}, err
		}
		if !useful {
			context = ""
		}
	}
	if intro == store.IntroFull || handoff != "" {
		// Primer mensaje de una conversación: lleva el mapa de la carpeta si
		// cabe (TASK-052).
		withMap := withFolderMap(s.folderMap(ctx, c.ID, run.ResolveWorkdir(c, s.cfg.Home)), context)
		if maxMsg <= 0 || len(goal)+len(withMap)+firstMessageOverhead <= maxMsg {
			context = withMap
		}
	}
	resent := false
	if intro == store.IntroShort && p.OutsideMessages > 0 {
		// La persona escribió a mano en la conversación desde el último
		// ciclo: la IA pudo olvidar el protocolo, así que van otra vez las
		// instrucciones completas (ADR-0044). El contexto sigue siendo el
		// de un ciclo en la misma conversación.
		intro, resent = store.IntroFull, true
	}
	if size := len(goal) + len(context) + firstMessageOverhead; maxMsg > 0 && size > maxMsg {
		return api.Run{}, invalid("the message and the chat context take about %d bytes; this chat accepts about %d per message. Shorten the message or the chat memory", size, maxMsg)
	}
	attachBlock, unattach, err := s.attachFiles(ctx, c, p.Attachments)
	if err != nil {
		return api.Run{}, err
	}
	if attachBlock != "" {
		goal += "\n\n" + attachBlock
		if size := len(goal) + len(context) + firstMessageOverhead; maxMsg > 0 && size > maxMsg {
			unattach()
			return api.Run{}, invalid("the message, the attached files list and the chat context take about %d bytes; this chat accepts about %d per message. Shorten the message or attach fewer files", size, maxMsg)
		}
	}
	s.pruneUndo()
	base := c.MemoryRev
	r, err := s.runner.Create(ctx, run.StartRequest{ChatID: c.ID, Goal: goal, Context: context, Limits: limits,
		Intro: intro, OutsideMessages: p.OutsideMessages, Resent: resent, MaxMessageBytes: maxMsg, MemoryBaseRev: &base, ConversationBudget: budget, HandoffReason: handoff, HandoffProvider: switchTo,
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

// chatForRun es el chat de runs.start: el pedido o, sin chat_id, uno nuevo
// con el proveedor del mensaje y sus primeras palabras como nombre
// (ADR-0043). created dice si lo creó.
func (s *Service) chatForRun(ctx context.Context, p api.StartRunParams, goal string) (store.Chat, bool, error) {
	if p.ChatID != "" {
		c, err := s.cfg.Store.GetChat(ctx, p.ChatID)
		return c, false, err
	}
	if p.Provider == "" {
		return store.Chat{}, false, invalid("a message without chat_id needs the provider")
	}
	if err := s.cfg.Providers.Check(p.Provider); err != nil {
		return store.Chat{}, false, invalid("%v", err)
	}
	origin := store.OriginPanel
	if p.OutsideMessages > 0 {
		origin = store.OriginSite // nace en una conversación con mensajes a mano (ADR-0044)
	}
	c, err := s.cfg.Store.CreateChat(ctx, store.NewChat{Title: titleFromMessage(goal), TitleSource: store.TitleFirstMessage, Transport: p.Provider, Origin: origin})
	if err != nil {
		return store.Chat{}, false, err
	}
	s.cfg.Logf("chat %s: created with its first message", c.ID)
	return c, true, nil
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
		if v.Effect != nil {
			s.localizeConnector(ctx, v.Effect.Connector)
		}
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
// <dataDir>/outputs/<chat>, fuera del directorio.
// OpenEnv prepara el entorno de una tarea. home es la carpeta personal que
// se protege (vacío = la del usuario; "-" la apaga, ADR-0017).
func OpenEnv(dataDir, home string, extract doctext.Extractor) func(context.Context, store.Run) (*run.Env, error) {
	return openEnv(dataDir, home, nil, nil, nil, extract, nil, bundledEnv{}, nil, nil)
}

// openEnv es OpenEnv con la carpeta personal home (vacío = os.UserHomeDir();
// si el directorio es la carpeta personal, se excluyen sus zonas sensibles,
// workspace.HomeSecretPatterns) y con las herramientas MCP del motor
// (mcp_list y mcp_call) si m no es nil, y las de añadir conectores
// (mcp_search y mcp_propose) si conns no es nil. Antes de cada cambio de archivos
// guarda en <dataDir>/undo lo necesario para deshacerlo, y delete_path usa la
// papelera bin (nil = borra; ADR-0028). Los comandos ven primero el Python
// y el Node incluidos (nil = ninguno; ADR-0031, ADR-0035). attached da los archivos de fuera de
// la carpeta adjuntados al chat (nil = ninguno; ADR-0033): la IA los ve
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
			list, err := attached(ctx, r.ChatID)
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
		cc := command.Config{Workdir: r.Workdir, Home: h, OutputDir: filepath.Join(dataDir, "outputs", r.ChatID), Login: true,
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
			err = httpreq.New(httpreq.Config{UserAgent: "agent-helper/" + version.Engine, Files: fs, Saver: ws}).Register(reg)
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
