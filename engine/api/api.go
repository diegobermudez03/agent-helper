// Package api define los métodos y mensajes del IPC del motor. Los usan el
// motor (agentd serve) y sus clientes; el transporte, el saludo y los errores
// del protocolo están en el paquete ipc.
//
// Los tiempos van en milisegundos Unix (0 = sin valor). Una ejecución es la
// única unidad (ADR-0053): nace con el pedido del usuario, su carpeta y el
// sitio desde el que escribe (runs.start), y muere con la respuesta final.
// No hay chats, memoria, traspasos ni historial. Las ejecuciones avanzan
// dentro del motor, no en el cliente: cerrar el panel no las detiene. El
// cliente consulta su estado con runs.get (no hay notificaciones empujadas;
// ver ADR-0012).
//
// Sesión asistida (proveedor "assisted:<sitio>"): la ejecución queda en
// awaiting_reply con Run.PendingPrompt, el texto que la extensión escribe en
// la conversación del usuario. Cuando el chat responde, la extensión entrega
// la respuesta con runs.reply indicando Run.StepCount; el motor la valida
// con el contrato y, si no cumple, el siguiente PendingPrompt trae la
// corrección.
//
// Protocolo v4 del chat (ADR-0053 y TASK-091): cada PendingPrompt empieza
// con una línea de aviso en español para la persona y la marca
// "[agent-helper:4 run=<id> step=<n>]". La IA responde con un bloque ```json
// de llamadas; cualquier otra respuesta es la final y cierra el ciclo.
package api

// Métodos.
const (
	MethodProvidersList = "providers.list"
	// MethodSettingsGet y MethodSettingsUpdate leen y cambian los cuatro
	// ajustes globales del motor (ADR-0053).
	MethodSettingsGet    = "settings.get"
	MethodSettingsUpdate = "settings.update"
	MethodRunsStart      = "runs.start"
	MethodRunsGet        = "runs.get"
	MethodRunsDecide     = "runs.decide"
	// MethodRunsDecideAll aprueba de una vez varias acciones que esperan
	// (las de un paso, TASK-053). No admite las que tienen guarda.
	MethodRunsDecideAll = "runs.decide_all"
	MethodRunsResolve   = "runs.resolve"
	MethodRunsCancel    = "runs.cancel"
	// MethodRunsStopProcess detiene un proceso en segundo plano de la tarea
	// (TASK-054): el botón "Detener" del panel.
	MethodRunsStopProcess = "runs.stop_process"
	MethodRunsResume      = "runs.resume"
	MethodRunsReply       = "runs.reply"
	// MethodRunsUndoPreview dice qué se revertiría al deshacer los cambios
	// de archivos de una tarea terminada, sin cambiar nada (ADR-0028).
	MethodRunsUndoPreview = "runs.undo_preview"
	// MethodRunsUndo deshace los cambios de archivos de una tarea terminada.
	// Si algo cambió después de la tarea, falla con conflict salvo con
	// Force (lo pisado va a la papelera).
	MethodRunsUndo = "runs.undo"
	// MethodRunsFiles lista los archivos que creó o cambió una tarea
	// (TASK-064): el panel los muestra con "Abrir" y "Mostrar en la
	// carpeta", y el host solo abre rutas de esta lista (host.open_path).
	MethodRunsFiles = "runs.files"

	// Servidores MCP (TASK-023, ADR-0022). Son del motor, no de un proyecto.
	// MethodMCPList devuelve los servidores configurados con su estado.
	MethodMCPList = "mcp.list"
	// MethodMCPSave crea (sin id) o reemplaza un servidor. Los secretos solo
	// se escriben: van al llavero del sistema y nunca vuelven al cliente.
	MethodMCPSave = "mcp.save"
	// MethodMCPRemove borra un servidor, lo detiene y borra sus secretos.
	MethodMCPRemove = "mcp.remove"
	// MethodMCPTest lanza un servidor guardado aparte, lista sus herramientas
	// y lo cierra.
	MethodMCPTest = "mcp.test"
	// MethodMCPConnect empieza el inicio de sesión (OAuth) de un servidor
	// remoto (TASK-035, ADR-0036): devuelve la página que el panel abre en
	// una pestaña. La redirección vuelve a un puerto local del motor, que
	// guarda los tokens en el llavero; mcp.list dice cuándo terminó.
	MethodMCPConnect = "mcp.connect"
	// MethodMCPDisconnect cierra la sesión de un servidor remoto: borra sus
	// tokens del llavero (y pide al servidor que los invalide si sabe cómo).
	MethodMCPDisconnect = "mcp.disconnect"

	// Actualizaciones del motor (TASK-041, ADR-0030).
	// MethodEngineShutdown pide al motor que se cierre para que arranque el
	// binario instalado: enseguida si no hay una tarea en marcha y, si la hay,
	// al terminar. Solo lo usa el host de Chrome (no lo reenvía desde la
	// extensión).
	MethodEngineShutdown = "engine.shutdown"
)

// Códigos de error de estos métodos (además de los de ipc).
const (
	CodeNotFound   = "not_found"
	CodeInvalid    = "invalid"     // parámetros inválidos
	CodeWrongState = "wrong_state" // la operación no corresponde al estado actual
	// CodeConflict: el dato cambió desde que el cliente lo leyó. Hay que
	// volver a leerlo.
	CodeConflict = "conflict"
)

// Estados de una ejecución (los mismos del motor).
const (
	RunCreated          = "created"
	RunRunning          = "running"
	RunAwaitingApproval = "awaiting_approval"
	RunAwaitingReply    = "awaiting_reply" // sesión asistida: ver Run.PendingPrompt
	RunPaused           = "paused"
	RunIndeterminate    = "indeterminate"
	RunCompleted        = "completed"
	RunCancelled        = "cancelled"
	RunFailed           = "failed"
)

// Modos de permisos (ADR-0021): qué acciones se ejecutan sin la aprobación
// del usuario. Es uno solo, global (Settings). La lectura nunca pide
// aprobación.
const (
	// PermissionAsk (por defecto): cambios de archivos, comandos, red y MCP
	// se aprueban uno a uno.
	PermissionAsk = "ask"
	// PermissionAcceptEdits: los cambios de archivos se aplican solos; los
	// comandos, la red y MCP se aprueban.
	PermissionAcceptEdits = "accept_edits"
	// PermissionNoAsk: todo se ejecuta sin preguntar.
	PermissionNoAsk = "no_ask"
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

// Provider es un modelo con el que se puede empezar una ejecución. ID es lo
// que se guarda en ella: "assisted:<sitio>" (el chat del usuario, sesión
// asistida), "ollama:<modelo>" o "script:<nombre>" (solo desarrollo).
type Provider struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Kind      string `json:"kind"` // "assisted", "ollama" o "script"
	Available bool   `json:"available"`
}

// ProvidersResult responde a providers.list.
type ProvidersResult struct {
	Providers []Provider `json:"providers"`
	// Notice explica por qué falta un tipo de proveedor (p. ej. Ollama apagado).
	Notice string `json:"notice,omitempty"`
}

// Settings son los cuatro ajustes globales del motor (ADR-0053;
// settings.get, settings.update).
type Settings struct {
	// Workdir es la carpeta de trabajo por defecto, absoluta (vacía =
	// ninguna elegida todavía). Cada runs.start manda la suya.
	Workdir string `json:"workdir"`
	// AutoSend: la extensión pulsa enviar sola.
	AutoSend bool `json:"auto_send"`
	// PermissionMode es el modo de permisos (ADR-0021).
	PermissionMode string `json:"permission_mode"`
	// MessageDelaySeconds son los segundos entre mensajes automáticos
	// (mínimo MinMessageDelaySeconds).
	MessageDelaySeconds int `json:"message_delay_seconds"`
}

// Topes de Settings.MessageDelaySeconds.
const (
	MinMessageDelaySeconds = 3
	MaxMessageDelaySeconds = 120
)

// UpdateSettingsParams son los parámetros de settings.update. Los campos
// ausentes no cambian.
type UpdateSettingsParams struct {
	Workdir             *string `json:"workdir,omitempty"`
	AutoSend            *bool   `json:"auto_send,omitempty"`
	PermissionMode      *string `json:"permission_mode,omitempty"`
	MessageDelaySeconds *int    `json:"message_delay_seconds,omitempty"`
}

// Run resume una ejecución.
type Run struct {
	ID string `json:"id"`
	// Goal es el pedido del usuario.
	Goal string `json:"goal"`
	// Provider es el sitio desde el que escribe el usuario.
	Provider string `json:"provider"`
	// Workdir es la carpeta donde trabaja la ejecución, fijada al crearla.
	Workdir    string `json:"workdir"`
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
	// estado (p. ej. la carpeta ya no existe). runs.resume reintenta.
	DriverError string `json:"driver_error,omitempty"`
	// PendingPrompt es el texto que hay que enviar al chat cuando State es
	// awaiting_reply (completo, sin recortar).
	PendingPrompt string `json:"pending_prompt,omitempty"`
	// ReplyDelivered: runs.reply ya entregó la respuesta a PendingPrompt y el
	// motor aún no la procesa. No hay que volver a enviarla.
	ReplyDelivered bool `json:"reply_delivered,omitempty"`
	// FormatErrorsInRow: respuestas seguidas del chat que no siguieron el
	// protocolo, con State awaiting_reply (PendingPrompt es la corrección).
	FormatErrorsInRow int `json:"format_errors_in_row,omitempty"`
	// MaxMessageBytes es el tope de cada mensaje al chat (0 = sin tope).
	MaxMessageBytes int `json:"max_message_bytes,omitempty"`
	// UndoneAt: cuándo el usuario deshizo los cambios de archivos de la
	// tarea (0 = no se deshicieron); Undo resume lo revertido.
	UndoneAt int64        `json:"undone_at,omitempty"`
	Undo     *UndoSummary `json:"undo,omitempty"`
}

// UndoSummary cuenta lo que hizo runs.undo.
type UndoSummary struct {
	Undone int `json:"undone"` // revertidos
	Done   int `json:"done"`   // ya estaban como antes
	Lost   int `json:"lost"`   // sin copia: no se pudieron revertir
}

// UndoItem es un cambio de la tarea al deshacer, en el orden en que se
// revierte (el inverso al de la tarea). Op: patch, create, delete o move.
// State en runs.undo_preview: ready, conflict, done o lost; en runs.undo:
// undone, conflict, done, lost, failed o skipped. Reason (conflict y lost):
// changed, missing, occupied, no_copy, too_large o special. InTrash: lo
// borrado sigue en la papelera del sistema.
type UndoItem struct {
	ActionID string `json:"action_id"`
	Op       string `json:"op"`
	Path     string `json:"path"`
	To       string `json:"to,omitempty"`
	Kind     string `json:"kind,omitempty"`
	State    string `json:"state"`
	Reason   string `json:"reason,omitempty"`
	InTrash  bool   `json:"in_trash,omitempty"`
	Error    string `json:"error,omitempty"`
}

// UndoPreview responde a runs.undo_preview. CanUndo es false si la tarea
// sigue en curso (Blocked "running"), ya se deshizo ("undone") o no cambió
// archivos ("nothing"). Commands y External cuentan lo que no se puede
// deshacer: comandos de terminal ejecutados y acciones fuera del equipo
// (peticiones HTTP y conectores MCP).
type UndoPreview struct {
	RunID     string     `json:"run_id"`
	CanUndo   bool       `json:"can_undo"`
	Blocked   string     `json:"blocked,omitempty"`
	Items     []UndoItem `json:"items"`
	Ready     int        `json:"ready"`
	Conflicts int        `json:"conflicts"`
	Lost      int        `json:"lost"`
	Commands  int        `json:"commands"`
	External  int        `json:"external"`
}

// UndoParams son los parámetros de runs.undo.
type UndoParams struct {
	RunID string `json:"run_id"`
	Force bool   `json:"force,omitempty"`
}

// UndoResult responde a runs.undo. Complete: se revirtió todo lo que tenía
// copia y la tarea quedó marcada como deshecha; si no, Items dice dónde paró
// y se puede volver a intentar.
type UndoResult struct {
	Run      Run        `json:"run"`
	Items    []UndoItem `json:"items"`
	Complete bool       `json:"complete"`
}

// RunFilesResult responde a runs.files: los archivos de la tarea, en el
// orden en que la tarea los tocó. Partial: la búsqueda de lo que crearon
// los comandos paró por sus topes (puede haber más).
type RunFilesResult struct {
	RunID   string     `json:"run_id"`
	Files   []TaskFile `json:"files"`
	Partial bool       `json:"partial,omitempty"`
}

// TaskFile es un archivo de la tarea. Path es la ruta como la ve la IA; Abs,
// la absoluta (ya resuelta); Root, la carpeta autorizada que la contiene.
// Op: created, changed, moved (apply_patch o move_path; lo movido sale
// también como deleted en su ruta anterior), deleted o command (cambió en
// la carpeta de un comando de la tarea mientras corría). Exists: hoy hay un
// archivo normal en Abs.
type TaskFile struct {
	Path   string `json:"path"`
	Abs    string `json:"abs"`
	Root   string `json:"root"`
	Op     string `json:"op"`
	Exists bool   `json:"exists"`
	Bytes  int64  `json:"bytes,omitempty"`
}

// StartRunParams son los parámetros de runs.start: el pedido del usuario,
// que abre un ciclo en su conversación (ADR-0053). Folder es la raíz de
// trabajo y Provider el sitio desde el que escribe. La ejecución muere con
// la respuesta final; no hay nada que continuar después.
type StartRunParams struct {
	// Goal es el mensaje del usuario.
	Goal string `json:"goal"`
	// Folder es la carpeta de trabajo, una ruta absoluta que el usuario
	// eligió con el diálogo del sistema. Vacía = la de settings.get.
	Folder string `json:"folder,omitempty"`
	// Provider es el sitio desde el que escribe ("assisted:<sitio>",
	// "ollama:<modelo>" o "script:<nombre>").
	Provider string `json:"provider"`
	// MaxSteps sube o baja el límite de mensajes del modelo en el ciclo
	// (0 = el del motor, 100 por defecto; máximo 500).
	MaxSteps int `json:"max_steps,omitempty"`
}

// RunParams identifica una ejecución (runs.get, runs.cancel, runs.resume).
type RunParams struct {
	RunID string `json:"run_id"`
}

// CancelParams son los parámetros de runs.cancel. Reason vacío = el usuario
// la detuvo; CancelUserTookOver = la persona siguió escribiendo en el chat a
// mano durante la tarea (ADR-0044). Queda en Run.Reason.
type CancelParams struct {
	RunID  string `json:"run_id"`
	Reason string `json:"reason,omitempty"`
}

// Motivos de runs.cancel (CancelParams.Reason).
const CancelUserTookOver = "user_took_over"

// Proposal es un parche que espera (o esperó) aprobación.
type Proposal struct {
	Path    string `json:"path"`
	Create  bool   `json:"create"`
	Diff    string `json:"diff"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	// DiffTruncated: el diff se recortó para la vista.
	DiffTruncated bool `json:"diff_truncated,omitempty"`
	// Files son los archivos de un parche de varios (TASK-053), cada uno
	// con su diff. Entonces Path es un resumen ("3 files (a, b, c)"), Diff
	// va vacío y Added/Removed suman todos.
	Files []ProposalFile `json:"files,omitempty"`
}

// ProposalFile es un archivo de un parche de varios archivos.
type ProposalFile struct {
	Path          string `json:"path"`
	Create        bool   `json:"create"`
	Diff          string `json:"diff"`
	Added         int    `json:"added"`
	Removed       int    `json:"removed"`
	DiffTruncated bool   `json:"diff_truncated,omitempty"`
}

// Command es un comando de terminal (run_command) que espera (o esperó)
// aprobación: el texto exacto y la carpeta en que corre (ADR-0021).
type Command struct {
	Command string `json:"command"`
	// Dir es la carpeta absoluta; ShownDir, como la ve la IA (relativa al
	// directorio de trabajo, ~/… o absoluta).
	Dir            string `json:"dir"`
	ShownDir       string `json:"shown_dir"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	// Background: queda corriendo en segundo plano (TASK-054); ProcessID es
	// su id una vez lanzado.
	Background bool   `json:"background,omitempty"`
	ProcessID  string `json:"process_id,omitempty"`
	// Tras ejecutarse: código de salida (ausente si venció o se detuvo; -1
	// si lo mató una señal) y duración. Cada comando empieza en Dir: la
	// terminal no guarda la carpeta entre comandos (TASK-051).
	ExitCode   *int  `json:"exit_code,omitempty"`
	TimedOut   bool  `json:"timed_out,omitempty"`
	DurationMS int64 `json:"duration_ms,omitempty"`
}

// Effect es otra acción con efectos que espera (o esperó) aprobación
// (ADR-0021): borrar o mover algo dentro del directorio, o una petición HTTP.
type Effect struct {
	// Kind: "delete", "move", "http" o "mcp".
	Kind string `json:"kind"`

	// Borrar y mover. Path es lo que se borra o el origen; To, el destino.
	Path string `json:"path,omitempty"`
	To   string `json:"to,omitempty"`
	// EntryKind: file, dir, symlink u other. Si es carpeta, Files y Dirs
	// cuentan lo que hay dentro y Entries lista las primeras rutas (relativas
	// a la carpeta; las carpetas terminan en "/"); More, las que faltan.
	EntryKind string   `json:"entry_kind,omitempty"`
	Files     int      `json:"files,omitempty"`
	Dirs      int      `json:"dirs,omitempty"`
	Bytes     int64    `json:"bytes,omitempty"`
	Entries   []string `json:"entries,omitempty"`
	More      int      `json:"more,omitempty"`
	Link      string   `json:"link,omitempty"` // destino de un symlink

	// HTTP.
	Method         string   `json:"method,omitempty"`
	URL            string   `json:"url,omitempty"`
	Headers        []Header `json:"headers,omitempty"`
	Body           string   `json:"body,omitempty"`
	BodyTruncated  bool     `json:"body_truncated,omitempty"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
	// SaveAs: el archivo de la carpeta donde se guarda la respuesta
	// (TASK-059); SaveReplaces, si ya existe y se reemplaza. SaveTask: se
	// guarda entre los archivos de la tarea.
	SaveAs       string `json:"save_as,omitempty"`
	SaveReplaces bool   `json:"save_replaces,omitempty"`
	SaveTask     bool   `json:"save_task,omitempty"`

	// MCP: el servidor (su nombre), la herramienta, su descripción y los
	// argumentos (JSON con sangría, quizá recortado). ReadOnly y Destructive
	// son las pistas que declara el servidor (no garantías).
	Server             string `json:"server,omitempty"`
	Tool               string `json:"tool,omitempty"`
	ToolTitle          string `json:"tool_title,omitempty"`
	ToolDescription    string `json:"tool_description,omitempty"`
	Arguments          string `json:"arguments,omitempty"`
	ArgumentsTruncated bool   `json:"arguments_truncated,omitempty"`
	ReadOnly           bool   `json:"read_only,omitempty"`
	Destructive        bool   `json:"destructive,omitempty"`
	// Resource: la lectura de un recurso del servidor (mcp_read, TASK-056),
	// con su nombre y su tipo si el servidor los lista. Tool queda vacío.
	Resource         string `json:"resource,omitempty"`
	ResourceName     string `json:"resource_name,omitempty"`
	ResourceMimeType string `json:"resource_mime_type,omitempty"`
}

// Header es una cabecera de una petición HTTP.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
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
	Command   *Command  `json:"command,omitempty"`
	Effect    *Effect   `json:"effect,omitempty"`
	// AutoApproved: se ejecutó sin preguntar por el modo de permisos.
	AutoApproved bool `json:"auto_approved,omitempty"`
	// External nombra la fuente cuando el resultado trae contenido externo
	// (documento, archivo descargado, página web, conector MCP; ADR-0029).
	External string `json:"external,omitempty"`
	// Guard: la acción pide aprobación porque la IA ya había leído contenido
	// externo en la ejecución; son esas fuentes (ADR-0029).
	Guard []string `json:"guard,omitempty"`
	// Reason es el motivo que el usuario escribió al rechazarla (TASK-051).
	Reason string `json:"reason,omitempty"`
	// Progress es el último progreso que mandó el servidor MCP mientras la
	// acción corre (state started; TASK-056).
	Progress *Progress `json:"progress,omitempty"`
}

// Progress es el progreso de una llamada a un conector en curso. Total es 0
// si el servidor no lo sabe.
type Progress struct {
	Progress float64 `json:"progress"`
	Total    float64 `json:"total,omitempty"`
	Message  string  `json:"message,omitempty"`
}

// RunDetail responde a runs.get.
type RunDetail struct {
	Run     Run      `json:"run"`
	Actions []Action `json:"actions"`
	// ContractErrors cuenta las respuestas del modelo que no cumplieron el
	// contrato y se corrigieron.
	ContractErrors int `json:"contract_errors"`
	// Processes son los procesos en segundo plano de la tarea (TASK-054),
	// del más antiguo al más nuevo. Al terminar la tarea mueren y la lista
	// queda vacía.
	Processes []Process `json:"processes,omitempty"`
}

// Process es un proceso en segundo plano que lanzó la IA con run_command.
type Process struct {
	ID      string `json:"id"`
	Command string `json:"command"`
	// ShownDir es la carpeta como la ve la IA.
	ShownDir  string `json:"shown_dir"`
	StartedAt int64  `json:"started_at"`
	Running   bool   `json:"running"`
	// Tras terminar: código de salida (ausente si lo detuvieron; -1 si lo
	// mató una señal) o quién lo detuvo: ai, user, task_end,
	// engine_stopped o engine_restarted.
	ExitCode  *int   `json:"exit_code,omitempty"`
	StoppedBy string `json:"stopped_by,omitempty"`
	EndedAt   int64  `json:"ended_at,omitempty"`
}

// StopProcessParams son los parámetros de runs.stop_process.
type StopProcessParams struct {
	RunID     string `json:"run_id"`
	ProcessID string `json:"process_id"`
}

// DecideParams son los parámetros de runs.decide.
type DecideParams struct {
	RunID    string `json:"run_id"`
	ActionID string `json:"action_id"`
	Approve  bool   `json:"approve"`
	// Reason es el motivo opcional de un rechazo, en una línea: le llega a
	// la IA con el resultado (TASK-051). Se ignora al aprobar.
	Reason string `json:"reason,omitempty"`
}

// DecideAllParams son los parámetros de runs.decide_all: las acciones que el
// usuario aprobó juntas.
type DecideAllParams struct {
	RunID     string   `json:"run_id"`
	ActionIDs []string `json:"action_ids"`
}

// ResolveParams son los parámetros de runs.resolve: lo que el usuario
// comprobó sobre una acción indeterminada.
type ResolveParams struct {
	RunID    string `json:"run_id"`
	ActionID string `json:"action_id"`
	Applied  bool   `json:"applied"`
}

// ReplyParams son los parámetros de runs.reply: la respuesta del chat al
// texto pendiente. Step es el Run.StepCount que se leyó junto con
// PendingPrompt; si la ejecución ya avanzó (o ya recibió esa respuesta) el
// motor responde wrong_state, así un reintento no se toma como la respuesta
// del paso siguiente.
type ReplyParams struct {
	RunID string `json:"run_id"`
	Step  int    `json:"step"`
	Text  string `json:"text"`
}

// MCPServer es un servidor MCP configurado a mano por el usuario, con su
// estado en el motor.
type MCPServer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Transport: "stdio" (proceso local: Command, Args, Env), "http"
	// (remoto por URL; si el servidor solo habla el transporte antiguo, se
	// usa ese) o "sse" (solo el HTTP+SSE antiguo).
	Transport string `json:"transport"`
	// URL y Headers (cabeceras no secretas) de un servidor remoto. En uno
	// remoto, SecretNames son cabeceras secretas.
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	// Auth es el estado del inicio de sesión de un servidor remoto: ""
	// (no se ha usado), "required" (el servidor lo pide y no hay sesión),
	// "connected" o "expired" (la sesión venció y no se pudo renovar: hay que
	// volver a iniciarla). AuthServer es el host donde se inició.
	// AuthPending: hay una pestaña de inicio de sesión esperando;
	// AuthError: por qué falló el último intento.
	Auth        string            `json:"auth,omitempty"`
	AuthServer  string            `json:"auth_server,omitempty"`
	AuthPending bool              `json:"auth_pending,omitempty"`
	AuthError   string            `json:"auth_error,omitempty"`
	Command     string            `json:"command"`
	Args        []string          `json:"args"`
	Env         map[string]string `json:"env"`
	// SecretNames son las variables secretas (sus valores están en el llavero).
	SecretNames []string `json:"secret_names"`
	Enabled     bool     `json:"enabled"`
	// Running: el motor lo tiene en marcha. ServerName y ServerVersion son
	// los que dijo el servidor; Tools, cuántas herramientas tiene (-1 = no se
	// sabe aún). Error y Stderr explican el último fallo.
	Running       bool   `json:"running"`
	ServerName    string `json:"server_name,omitempty"`
	ServerVersion string `json:"server_version,omitempty"`
	Tools         int    `json:"tools"`
	Error         string `json:"error,omitempty"`
	Stderr        string `json:"stderr,omitempty"`
	// MissingSecrets son variables secretas que no están en el llavero.
	MissingSecrets []string `json:"missing_secrets,omitempty"`
	CreatedAt      int64    `json:"created_at"`
	UpdatedAt      int64    `json:"updated_at"`
}

// MCPServersResult responde a mcp.list.
type MCPServersResult struct {
	Servers []MCPServer `json:"servers"`
	// SecretsSupported: este sistema tiene llavero para guardar secretos.
	SecretsSupported bool `json:"secrets_supported"`
}

// SaveMCPParams son los parámetros de mcp.save. Sin ID crea el servidor.
// Secrets: nombre → valor nuevo (se guarda en el llavero) o null (se borra).
// Los secretos que no aparecen se conservan. Enabled nil = encendido al
// crear y sin cambios al reemplazar.
//
// Un servidor remoto lleva Transport ("http" o "sse") y URL, sin Command,
// Args ni Env; Secrets son sus cabeceras secretas. Cambiar la URL de un
// servidor borra su sesión (los tokens valen solo para la URL anterior).
type SaveMCPParams struct {
	ID        string             `json:"id,omitempty"`
	Name      string             `json:"name"`
	Transport string             `json:"transport,omitempty"`
	URL       string             `json:"url,omitempty"`
	Headers   map[string]string  `json:"headers,omitempty"`
	Command   string             `json:"command"`
	Args      []string           `json:"args,omitempty"`
	Env       map[string]string  `json:"env,omitempty"`
	Secrets   map[string]*string `json:"secrets,omitempty"`
	Enabled   *bool              `json:"enabled,omitempty"`
}

// MCPServerParams identifica un servidor (mcp.remove, mcp.test).
type MCPServerParams struct {
	ID string `json:"id"`
}

// MCPTool es una herramienta de un servidor, para la vista.
type MCPTool struct {
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	ReadOnly    bool   `json:"read_only,omitempty"`
}

// MCPTestResult responde a mcp.test.
type MCPTestResult struct {
	OK bool `json:"ok"`
	// AuthRequired: el servidor remoto pide iniciar sesión (mcp.connect).
	AuthRequired  bool      `json:"auth_required,omitempty"`
	ServerName    string    `json:"server_name,omitempty"`
	ServerVersion string    `json:"server_version,omitempty"`
	Tools         []MCPTool `json:"tools"`
	Error         string    `json:"error,omitempty"`
	Stderr        string    `json:"stderr,omitempty"`
}

// MCPConnectResult responde a mcp.connect: la página de inicio de sesión
// (https, o http en esta máquina) que el panel abre en una pestaña.
type MCPConnectResult struct {
	AuthURL string `json:"auth_url"`
	// AuthServer es el host de esa página, para mostrarlo.
	AuthServer string `json:"auth_server"`
}

// EngineShutdownParams pide cerrar el motor. Version es la del binario
// instalado que lo reemplazará (solo para el registro).
type EngineShutdownParams struct {
	Version string `json:"version,omitempty"`
}

// EngineShutdownResult responde a engine.shutdown. Stopping: el motor se
// cierra ahora. Si no, queda pendiente (Pending) y se cierra solo cuando no
// haya una tarea en marcha.
type EngineShutdownResult struct {
	Stopping bool `json:"stopping"`
	Pending  bool `json:"pending"`
}
