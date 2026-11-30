// Package api define los métodos y mensajes del IPC del motor para proyectos,
// chats y ejecuciones. Los usan el motor (agentd serve) y sus clientes; el
// transporte, el saludo y los errores del protocolo están en el paquete ipc.
//
// Los tiempos van en milisegundos Unix (0 = sin valor). Las ejecuciones
// avanzan dentro del motor, no en el cliente: cerrar la app o cambiar de chat
// no las detiene ni las redirige. El cliente consulta su estado con
// runs.get / runs.list (no hay notificaciones empujadas todavía).
package api

// Métodos.
const (
	MethodProvidersList = "providers.list"
	MethodProjectsList  = "projects.list"
	MethodProjectsAdd   = "projects.add"
	MethodChatsList     = "chats.list"
	MethodChatsCreate   = "chats.create"
	MethodRunsList      = "runs.list"
	MethodRunsStart     = "runs.start"
	MethodRunsGet       = "runs.get"
	MethodRunsDecide    = "runs.decide"
	MethodRunsResolve   = "runs.resolve"
	MethodRunsCancel    = "runs.cancel"
	MethodRunsResume    = "runs.resume"
)

// Códigos de error de estos métodos (además de los de ipc).
const (
	CodeNotFound   = "not_found"
	CodeInvalid    = "invalid"     // parámetros inválidos
	CodeChatBusy   = "chat_busy"   // el chat ya tiene una ejecución sin terminar
	CodeWrongState = "wrong_state" // la operación no corresponde al estado actual
)

// Estados de una ejecución (los mismos del motor).
const (
	RunCreated          = "created"
	RunRunning          = "running"
	RunAwaitingApproval = "awaiting_approval"
	RunPaused           = "paused"
	RunIndeterminate    = "indeterminate"
	RunCompleted        = "completed"
	RunCancelled        = "cancelled"
	RunFailed           = "failed"
)

// Estados de una acción.
const (
	ActionPending          = "pending"
	ActionAwaitingApproval = "awaiting_approval"
	ActionApproved         = "approved"
	ActionStarted          = "started"
	ActionDone             = "done"
	ActionIndeterminate    = "indeterminate"
)

// Provider es un modelo con el que se puede crear un chat. ID es lo que se
// guarda en el chat: "ollama:<modelo>" o "script:<nombre>" (solo desarrollo).
type Provider struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Kind      string `json:"kind"` // "ollama" o "script"
	Available bool   `json:"available"`
}

// ProvidersResult responde a providers.list.
type ProvidersResult struct {
	Providers []Provider `json:"providers"`
	// Notice explica por qué falta un tipo de proveedor (p. ej. Ollama apagado).
	Notice string `json:"notice,omitempty"`
}

// Project es una carpeta de trabajo autorizada.
type Project struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Root      string `json:"root"`
	CreatedAt int64  `json:"created_at"`
}

// ProjectsResult responde a projects.list.
type ProjectsResult struct {
	Projects []Project `json:"projects"`
}

// AddProjectParams son los parámetros de projects.add. Root debe ser una ruta
// absoluta a una carpeta; si ya es un proyecto, se devuelve ese.
type AddProjectParams struct {
	Root string `json:"root"`
}

// Chat es una conversación de un proyecto con un proveedor fijo.
type Chat struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Title     string `json:"title"`
	Provider  string `json:"provider"`
	CreatedAt int64  `json:"created_at"`
	// ActiveRunID es la ejecución sin terminar del chat, si hay.
	ActiveRunID    string `json:"active_run_id,omitempty"`
	ActiveRunState string `json:"active_run_state,omitempty"`
}

// ChatsParams son los parámetros de chats.list.
type ChatsParams struct {
	ProjectID string `json:"project_id"`
}

// ChatsResult responde a chats.list.
type ChatsResult struct {
	Chats []Chat `json:"chats"`
}

// CreateChatParams son los parámetros de chats.create.
type CreateChatParams struct {
	ProjectID string `json:"project_id"`
	Title     string `json:"title"`
	Provider  string `json:"provider"`
}

// RunsParams son los parámetros de runs.list.
type RunsParams struct {
	ChatID string `json:"chat_id"`
}

// Run resume una ejecución.
type Run struct {
	ID         string `json:"id"`
	ProjectID  string `json:"project_id"`
	ChatID     string `json:"chat_id"`
	Goal       string `json:"goal"`
	State      string `json:"state"`
	Reason     string `json:"reason,omitempty"`
	FinalText  string `json:"final_text,omitempty"`
	StepCount  int    `json:"step_count"`
	ActiveMs   int64  `json:"active_ms"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
	FinishedAt int64  `json:"finished_at"`
	// Driving dice si el motor la está avanzando ahora mismo.
	Driving bool `json:"driving"`
	// DriverError es el último error que detuvo al motor sin cambiar el
	// estado (p. ej. la carpeta del proyecto ya no existe). runs.resume
	// reintenta.
	DriverError string `json:"driver_error,omitempty"`
}

// RunsResult responde a runs.list, de la ejecución más vieja a la más nueva.
type RunsResult struct {
	Runs []Run `json:"runs"`
}

// StartRunParams son los parámetros de runs.start. La ejecución queda fijada
// al chat y a su proyecto.
type StartRunParams struct {
	ChatID string `json:"chat_id"`
	Goal   string `json:"goal"`
}

// RunParams identifica una ejecución (runs.get, runs.cancel, runs.resume).
type RunParams struct {
	RunID string `json:"run_id"`
}

// Proposal es un parche que espera (o esperó) aprobación.
type Proposal struct {
	Path    string `json:"path"`
	Create  bool   `json:"create"`
	Diff    string `json:"diff"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	// DiffTruncated: el diff se recortó para la vista.
	DiffTruncated bool `json:"diff_truncated,omitempty"`
}

// Action es una llamada a herramienta. Args, Output y Error pueden venir
// recortados para la vista.
type Action struct {
	ID    string `json:"id"`
	Step  int    `json:"step"`
	Idx   int    `json:"idx"`
	Tool  string `json:"tool"`
	Args  string `json:"args"`
	State string `json:"state"`
	// Status es el resultado cuando State es done: ok, error o denied.
	Status    string    `json:"status,omitempty"`
	Output    string    `json:"output,omitempty"`
	Error     string    `json:"error,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
	Proposal  *Proposal `json:"proposal,omitempty"`
}

// RunDetail responde a runs.get.
type RunDetail struct {
	Run     Run      `json:"run"`
	Actions []Action `json:"actions"`
	// ContractErrors cuenta las respuestas del modelo que no cumplieron el
	// contrato y se corrigieron.
	ContractErrors int `json:"contract_errors"`
}

// DecideParams son los parámetros de runs.decide.
type DecideParams struct {
	RunID    string `json:"run_id"`
	ActionID string `json:"action_id"`
	Approve  bool   `json:"approve"`
}

// ResolveParams son los parámetros de runs.resolve: lo que el usuario
// comprobó sobre una acción indeterminada.
type ResolveParams struct {
	RunID    string `json:"run_id"`
	ActionID string `json:"action_id"`
	Applied  bool   `json:"applied"`
}
