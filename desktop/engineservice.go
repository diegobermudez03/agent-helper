package main

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"syscall"
	"time"

	"github.com/diegobermudez03/agent-helper/desktop/internal/enginelink"
	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// EngineService expone el motor al frontend. Mantiene una conexión con
// agentd y la rehace si se cae. Las ejecuciones viven en el motor: la app
// solo las inicia, las consulta y transmite las decisiones del usuario.
type EngineService struct {
	mu     sync.Mutex
	client *ipc.Client
	status enginelink.Status
}

const callTimeout = 15 * time.Second

// Status conecta con el motor (lanzándolo si no corre), comprueba que
// responda y devuelve su versión.
func (s *EngineService) Status(ctx context.Context) (enginelink.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if s.client != nil {
		if err := s.client.Call(ctx, ipc.MethodPing, nil, nil); err == nil {
			st := s.status
			st.Launched = false
			return st, nil
		}
		s.drop()
	}
	if err := s.connect(ctx); err != nil {
		return enginelink.Status{}, err
	}
	return s.status, nil
}

func (s *EngineService) connect(ctx context.Context) error {
	c, st, err := enginelink.Connect(ctx, enginelink.Config{Client: "desktop/" + AppVersion})
	if err != nil {
		return err
	}
	s.client, s.status = c, st
	return nil
}

// call envía una petición al motor y reconecta si la conexión se había
// caído (por ejemplo, el motor se reinició). Los métodos de consulta se
// reintentan una vez; los que cambian algo no, porque la petición pudo
// llegar: antes de enviarlos se comprueba la conexión con un ping.
func (s *EngineService) call(ctx context.Context, method string, params, out any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if s.client != nil && !idempotent[method] {
		if err := s.client.Call(ctx, ipc.MethodPing, nil, nil); err != nil {
			s.drop()
		}
	}
	if s.client == nil {
		if err := s.connect(ctx); err != nil {
			return err
		}
	}
	err := s.client.Call(ctx, method, params, out)
	if err == nil || !connectionLost(err) || ctx.Err() != nil {
		return err
	}
	s.drop()
	if !idempotent[method] {
		return errors.New("se perdió la conexión con el motor; revisa el estado antes de repetir la acción")
	}
	if err := s.connect(ctx); err != nil {
		return err
	}
	return s.client.Call(ctx, method, params, out)
}

func (s *EngineService) drop() {
	if s.client != nil {
		s.client.Close()
		s.client = nil
	}
}

// idempotent son los métodos que se pueden repetir sin efectos dobles.
var idempotent = map[string]bool{
	api.MethodProvidersList: true,
	api.MethodProjectsList:  true,
	api.MethodProjectsAdd:   true, // devuelve el proyecto existente
	api.MethodChatsList:     true,
	api.MethodRunsList:      true,
	api.MethodRunsGet:       true,
	api.MethodRunsResume:    true,
}

// connectionLost distingue un fallo del canal de una respuesta de error del
// motor.
func connectionLost(err error) bool {
	var ie *ipc.Error
	if errors.As(err, &ie) {
		return false
	}
	var ne net.Error
	return errors.As(err, &ne) || errors.Is(err, net.ErrClosed) || errors.Is(err, io.EOF) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET)
}

// Providers lista los modelos con los que se puede crear un chat.
func (s *EngineService) Providers(ctx context.Context) (api.ProvidersResult, error) {
	var out api.ProvidersResult
	err := s.call(ctx, api.MethodProvidersList, nil, &out)
	return out, err
}

// Projects lista los proyectos.
func (s *EngineService) Projects(ctx context.Context) ([]api.Project, error) {
	var out api.ProjectsResult
	err := s.call(ctx, api.MethodProjectsList, nil, &out)
	return out.Projects, err
}

// AddProject registra una carpeta como proyecto (o devuelve el existente).
func (s *EngineService) AddProject(ctx context.Context, root string) (api.Project, error) {
	var out api.Project
	err := s.call(ctx, api.MethodProjectsAdd, api.AddProjectParams{Root: root}, &out)
	return out, err
}

// PickFolder abre el selector de carpetas del sistema. Devuelve "" si el
// usuario cancela.
func (s *EngineService) PickFolder() (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("la app no está lista")
	}
	path, err := app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		SetTitle("Elige la carpeta del proyecto").
		PromptForSingleSelection()
	if err != nil && path == "" {
		return "", nil // cancelado
	}
	return path, err
}

// Chats lista los chats de un proyecto con su ejecución activa.
func (s *EngineService) Chats(ctx context.Context, projectID string) ([]api.Chat, error) {
	var out api.ChatsResult
	err := s.call(ctx, api.MethodChatsList, api.ChatsParams{ProjectID: projectID}, &out)
	return out.Chats, err
}

// CreateChat crea un chat con un proveedor fijo.
func (s *EngineService) CreateChat(ctx context.Context, projectID, title, provider string) (api.Chat, error) {
	var out api.Chat
	err := s.call(ctx, api.MethodChatsCreate, api.CreateChatParams{ProjectID: projectID, Title: title, Provider: provider}, &out)
	return out, err
}

// Runs lista las ejecuciones de un chat.
func (s *EngineService) Runs(ctx context.Context, chatID string) ([]api.Run, error) {
	var out api.RunsResult
	err := s.call(ctx, api.MethodRunsList, api.RunsParams{ChatID: chatID}, &out)
	return out.Runs, err
}

// StartRun envía un mensaje: abre una ejecución fijada al chat.
func (s *EngineService) StartRun(ctx context.Context, chatID, goal string) (api.Run, error) {
	var out api.Run
	err := s.call(ctx, api.MethodRunsStart, api.StartRunParams{ChatID: chatID, Goal: goal}, &out)
	return out, err
}

// GetRun devuelve una ejecución con sus acciones.
func (s *EngineService) GetRun(ctx context.Context, runID string) (api.RunDetail, error) {
	var out api.RunDetail
	err := s.call(ctx, api.MethodRunsGet, api.RunParams{RunID: runID}, &out)
	return out, err
}

// Decide aprueba o rechaza un parche propuesto.
func (s *EngineService) Decide(ctx context.Context, runID, actionID string, approve bool) (api.Run, error) {
	var out api.Run
	err := s.call(ctx, api.MethodRunsDecide, api.DecideParams{RunID: runID, ActionID: actionID, Approve: approve}, &out)
	return out, err
}

// Resolve registra lo que el usuario comprobó de una acción indeterminada.
func (s *EngineService) Resolve(ctx context.Context, runID, actionID string, applied bool) (api.Run, error) {
	var out api.Run
	err := s.call(ctx, api.MethodRunsResolve, api.ResolveParams{RunID: runID, ActionID: actionID, Applied: applied}, &out)
	return out, err
}

// Cancel cancela una ejecución.
func (s *EngineService) Cancel(ctx context.Context, runID string) (api.Run, error) {
	var out api.Run
	err := s.call(ctx, api.MethodRunsCancel, api.RunParams{RunID: runID}, &out)
	return out, err
}

// Resume reintenta una ejecución pausada o detenida por un error.
func (s *EngineService) Resume(ctx context.Context, runID string) (api.Run, error) {
	var out api.Run
	err := s.call(ctx, api.MethodRunsResume, api.RunParams{RunID: runID}, &out)
	return out, err
}

// ServiceShutdown cierra la conexión. El motor sigue corriendo.
func (s *EngineService) ServiceShutdown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drop()
	return nil
}

var _ application.ServiceShutdown = (*EngineService)(nil)
