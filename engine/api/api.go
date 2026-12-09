// Package api define los métodos y mensajes del IPC del motor para chats y
// ejecuciones. Los usan el motor (agentd serve) y sus clientes; el
// transporte, el saludo y los errores del protocolo están en el paquete ipc.
//
// Los tiempos van en milisegundos Unix (0 = sin valor). Las ejecuciones
// avanzan dentro del motor, no en el cliente: cerrar la app o cambiar de chat
// no las detiene ni las redirige. El cliente consulta su estado con
// runs.get / runs.list (no hay notificaciones empujadas; ver ADR-0012).
//
// Sesión asistida (proveedor "assisted:<sitio>", ADR-0011/ADR-0012): la
// ejecución queda en awaiting_reply con Run.PendingPrompt, el texto que la
// extensión inserta en el chat del proveedor. Cuando el usuario lo envía y el
// chat responde, la extensión entrega la respuesta con runs.reply indicando
// Run.StepCount; el motor la valida con el mismo contrato que cualquier
// modelo y, si no cumple, el siguiente PendingPrompt trae la corrección.
//
// Varias conversaciones por chat (ADR-0023): un chat del motor puede ocupar
// varias conversaciones del proveedor seguidas. Si Run.NewConversation, el
// PendingPrompt es un traspaso y la extensión debe abrir una conversación
// nueva en el sitio antes de escribirlo. El motor lo decide por el tamaño de
// la conversación (Chat.ConversationBytes frente al tope del sitio) o lo pide
// la extensión con runs.new_conversation.
//
// Solo chats (ADR-0043, ipc.ProtocolVersion 4): el chat es la única unidad,
// con su memoria, su carpeta, sus adjuntos, sus reglas y su modo de permisos
// (vacío = el global, settings.get). runs.start sin chat_id crea uno.
//
// Protocolo v3 (ADR-0018 y TASK-049): cada
// PendingPrompt empieza con la marca "[agent-helper:3 run=<id> step=<n>]" (las
// conversaciones empezadas con v2 llevan ":2"); la respuesta final de la IA
// (bloque @final, o el objeto "final" de v2) puede traer la memoria del
// chat (bloque @memory), que el motor guarda al cerrar el
// ciclo (Run.MemorySavedRev) o deja como propuesta si el usuario la editó
// entretanto (Run.MemoryProposal). Si el sitio rechaza un mensaje por largo,
// la extensión llama runs.message_too_long y vuelve a leer PendingPrompt.
package api

// Métodos.
const (
	MethodProvidersList = "providers.list"
	// MethodChatsList devuelve los chats, del de actividad más reciente al
	// más viejo.
	MethodChatsList = "chats.list"
	// MethodChatsGet devuelve un chat con su memoria.
	MethodChatsGet = "chats.get"
	// MethodChatsCreate crea un chat sin tareas (runs.start sin chat_id
	// también crea uno).
	MethodChatsCreate = "chats.create"
	// MethodChatsUpdate cambia la carpeta o el modo de permisos de un chat.
	MethodChatsUpdate = "chats.update"
	// MethodChatsRename cambia el nombre de un chat.
	MethodChatsRename = "chats.rename"
	// MethodChatsSetMemory reemplaza la memoria del chat si no cambió desde
	// que el cliente la leyó.
	MethodChatsSetMemory = "chats.set_memory"
	// MethodChatsSummary devuelve un resumen del trabajo hecho en el chat
	// (el texto que puede acompañar al primer mensaje de un ciclo).
	MethodChatsSummary = "chats.summary"
	// MethodChatsHistory devuelve las ejecuciones del chat, de la más nueva
	// a la más vieja, con el recuento de sus acciones.
	MethodChatsHistory = "chats.history"
	// MethodChatsCheckFiles comprueba archivos elegidos en el panel antes
	// de adjuntarlos (ADR-0033).
	MethodChatsCheckFiles = "chats.check_files"
	// MethodChatsAttachments lista los archivos de fuera de la carpeta
	// adjuntados al chat.
	MethodChatsAttachments = "chats.attachments"
	// MethodChatsDetach quita un adjunto del chat y con él el permiso.
	MethodChatsDetach = "chats.detach"
	// MethodChatsExport arma el archivo de un chat (TASK-032, ADR-0038); se
	// descarga a trozos con chats.export_chunk (el canal con Chrome no pasa
	// mensajes de más de 1 MB).
	MethodChatsExport      = "chats.export"
	MethodChatsExportChunk = "chats.export_chunk"
	// MethodChatsUpload recibe a trozos un archivo exportado; con el último
	// trozo lo lee y devuelve qué trae.
	MethodChatsUpload = "chats.upload"
	// MethodChatsImport crea los chats de un archivo subido.
	MethodChatsImport = "chats.import"
	// MethodChatsPractice crea el chat de práctica del primer uso (TASK-061):
	// con nombre propio y su carpeta en "Agent Helper", ya con unos archivos
	// de ejemplo en el idioma de la interfaz.
	MethodChatsPractice = "chats.practice"
	// MethodChatsFolderKind dice qué hay en la carpeta de un chat (vacía,
	// documentos o código), para los ejemplos del estado vacío del panel
	// (TASK-061).
	MethodChatsFolderKind = "chats.folder_kind"
	// MethodSettingsGet y MethodSettingsUpdate leen y cambian los ajustes
	// globales del motor (el modo de permisos por defecto).
	// MethodLicenseStatus devuelve el estado de la licencia (TASK-076).
	MethodLicenseStatus  = "license.status"
	MethodSettingsGet    = "settings.get"
	MethodSettingsUpdate = "settings.update"
	MethodRunsList       = "runs.list"
	MethodRunsStart      = "runs.start"
	MethodRunsGet        = "runs.get"
	MethodRunsDecide     = "runs.decide"
	// MethodRunsDecideAll aprueba de una vez varias acciones que esperan
	// (las de un paso, TASK-053). No admite las que tienen guarda.
	MethodRunsDecideAll = "runs.decide_all"
	// MethodRunsApproveConnector aprueba un conector que propuso la IA
	// (mcp_propose, TASK-055, ADR-0041) con los valores que el usuario
	// escribió en la tarjeta (van al llavero, nunca a la IA). Es la única
	// forma de aprobarlo: runs.decide solo lo rechaza. Solo desde el panel.
	MethodRunsApproveConnector = "runs.approve_connector"
	MethodRunsResolve          = "runs.resolve"
	MethodRunsCancel           = "runs.cancel"
	// MethodRunsStopProcess detiene un proceso en segundo plano de la tarea
	// (TASK-054): el botón "Detener" del panel.
	MethodRunsStopProcess = "runs.stop_process"
	MethodRunsResume      = "runs.resume"
	MethodRunsReply       = "runs.reply"
	// MethodRunsMessageTooLong: el chat rechazó el texto pendiente por
	// largo. El motor baja el tope de mensaje y lo vuelve a armar.
	MethodRunsMessageTooLong = "runs.message_too_long"
	// MethodRunsNewConversation: el texto pendiente debe ir a una
	// conversación nueva del chat (el chat avisó que la actual llegó a su
	// límite, o el usuario lo pidió). El motor arma un traspaso (ADR-0023).
	// Con reason switch, la tarea sigue en otro chat web (ADR-0034).
	MethodRunsNewConversation = "runs.new_conversation"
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
	// MethodMCPCatalog devuelve el catálogo revisado de conectores (ADR-0037,
	// ADR-0041): el que muestra el panel y en el que busca mcp_search.
	MethodMCPCatalog = "mcp.catalog"

	// Reglas de confianza para comandos (TASK-053, ADR-0021). Se crean al
	// aprobar un comando (DecideParams.Trust).
	// MethodPermissionsRules lista las reglas de un chat (las de siempre y
	// las de tareas sin terminar).
	MethodPermissionsRules = "permissions.rules"
	// MethodPermissionsRemoveRule quita una regla.
	MethodPermissionsRemoveRule = "permissions.remove_rule"

	// Actualizaciones e informe para soporte (TASK-041, ADR-0030).
	// MethodEngineShutdown pide al motor que se cierre para que arranque el
	// binario instalado: enseguida si no hay una tarea en marcha y, si la hay,
	// al terminar. Solo lo usa el host de Chrome (no lo reenvía desde la
	// extensión).
	MethodEngineShutdown = "engine.shutdown"
	// MethodSupportReport devuelve lo que el motor aporta al informe para
	// soporte, ya sin datos personales.
	MethodSupportReport = "support.report"
	// MethodMetricsGet devuelve las métricas por tarea y los totales por
	// sitio y plan (TASK-048, ADR-0040), sin textos de las tareas ni rutas.
	// MetricsParams.ChatID limita a un chat.
	MethodMetricsGet = "metrics.get"

	// Entorno de trabajo incluido (TASK-031, ADR-0031; Node en TASK-047,
	// ADR-0035).
	// MethodEnvStatus devuelve el estado del Python y del Node incluidos.
	MethodEnvStatus = "env.status"
	// MethodEnvRepair rehace un componente del entorno (o lo reintenta tras
	// un error): EnvRepairRequest.Component, python por defecto. Solo desde
	// el panel.
	MethodEnvRepair = "env.repair"
)

// Códigos de error de estos métodos (además de los de ipc).
const (
	CodeNotFound = "not_found"
	CodeInvalid  = "invalid" // parámetros inválidos
	// CodeLicenseRequired: la prueba gratuita terminó y no hay licencia
	// (runs.start, TASK-076, ADR-0046).
	CodeLicenseRequired = "license_required"
	CodeChatBusy        = "chat_busy"   // el chat ya tiene una ejecución sin terminar
	CodeWrongState      = "wrong_state" // la operación no corresponde al estado actual
	// CodeConflict: el dato cambió desde que el cliente lo leyó (p. ej. la
	// memoria del chat). Hay que volver a leerlo.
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
// del usuario. Hay uno global (Settings) y cada chat puede tener el suyo. La lectura nunca pide aprobación.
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

// Provider es un modelo con el que se puede crear un chat. ID es lo que se
// guarda en el chat: "assisted:<sitio>" (chat web del usuario, sesión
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

// Chat es la única unidad del producto (ADR-0043): una conversación del
// usuario con un proveedor, su memoria, su carpeta, sus adjuntos, sus reglas
// y su modo de permisos.
type Chat struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// TitleSource dice quién puso el nombre: user, ai o first_message (las
	// primeras palabras del primer mensaje).
	TitleSource string `json:"title_source"`
	Provider    string `json:"provider"`
	// Origin es panel (el chat nació en una conversación vacía) o site
	// (nació en una conversación con mensajes escritos a mano, ADR-0044).
	Origin string `json:"origin"`
	// Workdir es la ruta absoluta de la carpeta de trabajo, o vacía si el
	// chat aún no tiene: el motor crea WorkdirPlanned (en "Agent Helper"
	// de la carpeta personal) al empezar la primera tarea. WorkdirIsHome:
	// es la carpeta personal.
	Workdir        string `json:"workdir,omitempty"`
	WorkdirIsHome  bool   `json:"workdir_is_home,omitempty"`
	WorkdirPlanned string `json:"workdir_planned,omitempty"`
	// WorkdirOwn: trabaja (o trabajará) en su carpeta propia, no en una que
	// le dio el usuario (TASK-070: el panel ofrece volver a ella).
	WorkdirOwn bool `json:"workdir_own,omitempty"`
	// PermissionMode es el modo propio del chat (vacío = el global);
	// EffectivePermissionMode, el que vale ahora (ver Permission*).
	PermissionMode          string `json:"permission_mode,omitempty"`
	EffectivePermissionMode string `json:"effective_permission_mode"`
	MemoryRev               int64  `json:"memory_rev"`
	MemoryUpdatedAt         int64  `json:"memory_updated_at,omitempty"`
	CreatedAt               int64  `json:"created_at"`
	// LastActivity es la última vez que cambió una de sus tareas (o su
	// creación); Runs, cuántas tiene.
	LastActivity int64 `json:"last_activity"`
	Runs         int   `json:"runs"`
	// ActiveRunID es la ejecución sin terminar del chat, si hay.
	ActiveRunID    string `json:"active_run_id,omitempty"`
	ActiveRunState string `json:"active_run_state,omitempty"`
	// Conversation es el número de la conversación del proveedor en que
	// sigue el chat (1 = la primera); ConversationBytes, el texto enviado y
	// recibido en ella (ADR-0023).
	Conversation      int `json:"conversation"`
	ConversationBytes int `json:"conversation_bytes"`
}

// ChatDetail responde a chats.get, chats.create, chats.update, chats.rename
// y chats.set_memory: el chat con el texto de su memoria.
type ChatDetail struct {
	Chat
	Memory string `json:"memory"`
	// MemorySections es la memoria por secciones (TASK-058): Other (texto
	// sin sección), Goal, State, Decisions y Next steps, en ese orden y
	// solo las que tienen texto.
	MemorySections []MemorySection `json:"memory_sections,omitempty"`
}

// ChatParams identifica un chat (chats.get, chats.summary, chats.export,
// chats.attachments).
type ChatParams struct {
	ChatID string `json:"chat_id"`
}

// ChatsParams son los parámetros de chats.list. Limit acota cuántos se
// devuelven (0 = todos).
type ChatsParams struct {
	Limit int `json:"limit,omitempty"`
	// IncludeSite lista también los chats de origen site (ADR-0044), que
	// "Chats recientes" no muestra.
	IncludeSite bool `json:"include_site,omitempty"`
}

// ChatsResult responde a chats.list.
type ChatsResult struct {
	Chats []Chat `json:"chats"`
}

// CreateChatParams son los parámetros de chats.create. Title vacío: el chat
// se llama "Chat nuevo" hasta su primer mensaje, que le pone nombre como a
// uno creado por runs.start (el panel lo crea así para darle una carpeta o un
// modo antes de escribir, TASK-070). Workdir vacío = la
// carpeta propia del chat, que el motor crea al empezar la primera tarea.
// PermissionMode vacío = el global.
type CreateChatParams struct {
	Title          string `json:"title"`
	Provider       string `json:"provider"`
	Workdir        string `json:"workdir,omitempty"`
	PermissionMode string `json:"permission_mode,omitempty"`
}

// PracticeParams son los parámetros de chats.practice. Language es el
// idioma de los archivos (en, es, pt_BR o fr; otro valor = en).
type PracticeParams struct {
	Provider string `json:"provider"`
	Language string `json:"language"`
}

// Tipos de carpeta de chats.folder_kind.
const (
	FolderEmpty     = "empty"     // sin archivos, o el chat aún no tiene carpeta
	FolderDocuments = "documents" // documentos, hojas de cálculo, textos…
	FolderCode      = "code"      // un proyecto de programación
)

// FolderKindResult responde a chats.folder_kind.
type FolderKindResult struct {
	Kind string `json:"kind"`
}

// UpdateChatParams son los parámetros de chats.update. Los campos ausentes
// no cambian. Workdir: una carpeta que elige el usuario ("Dar acceso a una
// carpeta…"); "" vuelve a la carpeta propia del chat. PermissionMode: ask,
// accept_edits, no_ask o "" (el global); las acciones que ya esperan
// aprobación siguen esperando.
type UpdateChatParams struct {
	ChatID         string  `json:"chat_id"`
	Workdir        *string `json:"workdir,omitempty"`
	PermissionMode *string `json:"permission_mode,omitempty"`
}

// RenameChatParams son los parámetros de chats.rename.
type RenameChatParams struct {
	ChatID string `json:"chat_id"`
	Title  string `json:"title"`
}

// Settings son los ajustes globales (settings.get, settings.update).
// PermissionMode es el modo de los chats sin modo propio. UILanguage es el
// idioma de la interfaz que comunica el panel (en, es, pt_BR o fr; vacío si
// nunca lo hizo): el motor lo usa en lo poco que muestra por su cuenta
// (ADR-0048).
type Settings struct {
	PermissionMode string `json:"permission_mode"`
	UILanguage     string `json:"ui_language"`
}

// Estados de la licencia (ADR-0046).
const (
	LicenseTrial        = "trial"
	LicenseTrialExpired = "trial_expired"
	LicenseActive       = "active"
)

// LicenseStatus es el resultado de license.status. Nunca lleva la clave:
// solo sus últimos caracteres.
type LicenseStatus struct {
	State string `json:"state"`
	// Enforced es falso en los motores de desarrollo y de prueba: nada se
	// restringe aunque la prueba haya vencido.
	Enforced  bool `json:"enforced"`
	TrialDays int  `json:"trial_days"`
	DaysLeft  int  `json:"days_left"`
	// TrialStartedAt y ActivatedAt son unix ms; 0 = no ocurrió.
	TrialStartedAt int64  `json:"trial_started_at"`
	ActivatedAt    int64  `json:"activated_at"`
	KeyTail        string `json:"key_tail,omitempty"`
	CheckoutURL    string `json:"checkout_url,omitempty"`
	RecoveryURL    string `json:"recovery_url,omitempty"`
}

// UpdateSettingsParams son los parámetros de settings.update. Los campos
// ausentes no cambian.
type UpdateSettingsParams struct {
	PermissionMode *string `json:"permission_mode,omitempty"`
	UILanguage     *string `json:"ui_language,omitempty"`
}

// MemorySection es una sección de la memoria del chat. UpdatedAt es
// cuándo cambió por última vez, en ms; 0 si no cambió desde TASK-058 (vale
// memory_updated_at).
type MemorySection struct {
	Name      string `json:"name"`
	Text      string `json:"text"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
}

// SetMemoryParams son los parámetros de chats.set_memory. BaseRev es la
// MemoryRev que leyó el cliente; si la memoria cambió desde entonces, el
// motor responde conflict y no escribe.
type SetMemoryParams struct {
	ChatID  string `json:"chat_id"`
	Memory  string `json:"memory"`
	BaseRev int64  `json:"base_rev"`
}

// SummaryResult responde a chats.summary. Text está en inglés, como los
// prompts, y se puede anteponer a la tarea de una ejecución nueva.
type SummaryResult struct {
	Text string `json:"text"`
}

// CheckFilesParams son los parámetros de chats.check_files: rutas absolutas
// que devolvió el diálogo de archivos. ChatID vacío: el chat aún no existe
// (y no tiene carpeta: todo archivo queda fuera).
type CheckFilesParams struct {
	ChatID string   `json:"chat_id,omitempty"`
	Paths  []string `json:"paths"`
}

// FileCheck es un archivo elegido para adjuntar; Path es la ruta tal como se
// pidió (la que hay que mandar a runs.start). Error no vacío (en inglés;
// el panel lo muestra por ErrorCode con ErrorParams, ADR-0048): no se puede
// adjuntar. Si no, Shown es la ruta con la que
// lo verá la IA: relativa si está dentro de la carpeta del chat (InFolder)
// o "@attached/<nombre>" si está fuera.
type FileCheck struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Kind     string `json:"kind,omitempty"`
	Size     int64  `json:"size"`
	InFolder bool   `json:"in_folder,omitempty"`
	Shown    string `json:"shown,omitempty"`
	Error    string `json:"error,omitempty"`
	// ErrorCode: bad_path, no_folder, gone, unreadable, symlink, is_dir,
	// not_regular, private o bad_name; ErrorParams lleva name.
	ErrorCode   string            `json:"error_code,omitempty"`
	ErrorParams map[string]string `json:"error_params,omitempty"`
}

// CheckFilesResult responde a chats.check_files, en el orden pedido.
type CheckFilesResult struct {
	Files []FileCheck `json:"files"`
}

// Attachment es un archivo de fuera de la carpeta adjuntado al chat.
// Missing: el archivo ya no está (la IA recibe not_found si lo pide).
type Attachment struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Shown     string `json:"shown"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Missing   bool   `json:"missing,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

// AttachmentsResult responde a chats.attachments.
type AttachmentsResult struct {
	Attachments []Attachment `json:"attachments"`
}

// DetachParams son los parámetros de chats.detach.
type DetachParams struct {
	ChatID       string `json:"chat_id"`
	AttachmentID int64  `json:"attachment_id"`
}

// ExportResult responde a chats.export. El archivo (un .zip) queda en el
// motor unos minutos con el id TransferID: se lee con chats.export_chunk
// del 0 a Chunks-1 y se libera al leer el último. FileName es un nombre
// sugerido. Skipped cuenta las tareas sin terminar, que no se exportan.
type ExportResult struct {
	TransferID string `json:"transfer_id"`
	FileName   string `json:"file_name"`
	Size       int    `json:"size"`
	Chunks     int    `json:"chunks"`
	Chats      int    `json:"chats"`
	Runs       int    `json:"runs"`
	Skipped    int    `json:"skipped,omitempty"`
}

// ChunkParams son los parámetros de chats.export_chunk.
type ChunkParams struct {
	TransferID string `json:"transfer_id"`
	Index      int    `json:"index"`
}

// ChunkResult responde a chats.export_chunk: Data va en base64.
type ChunkResult struct {
	Data string `json:"data"`
}

// UploadParams son los parámetros de chats.upload. Sin TransferID empieza
// una subida nueva; Data (base64, hasta 512 KiB por trozo) se añade a lo
// recibido. Done: es el último trozo y el motor lee el archivo.
type UploadParams struct {
	TransferID string `json:"transfer_id,omitempty"`
	Data       string `json:"data"`
	Done       bool   `json:"done,omitempty"`
}

// UploadResult responde a chats.upload. Con Done, Preview dice qué trae el
// archivo; si no sirve, el motor responde invalid con el motivo en español.
type UploadResult struct {
	TransferID string         `json:"transfer_id"`
	Size       int            `json:"size"`
	Preview    *ImportPreview `json:"preview,omitempty"`
}

// ImportPreview resume un archivo exportado antes de importarlo. Chats es
// cuántos chats creará (más de uno solo con archivos de proyecto de antes de
// TASK-068); Memory, la memoria del primero (la IA la leerá).
type ImportPreview struct {
	Name       string `json:"name"`
	AppVersion string `json:"app_version,omitempty"`
	ExportedAt int64  `json:"exported_at,omitempty"`
	Chats      int    `json:"chats"`
	Runs       int    `json:"runs"`
	Memory     string `json:"memory"`
}

// ImportParams son los parámetros de chats.import. Name vacío = el del
// archivo (solo vale si el archivo trae un chat). Workdir vacío = cada chat
// tiene su carpeta propia en "Agent Helper", que el motor crea al importar.
type ImportParams struct {
	TransferID string `json:"transfer_id"`
	Name       string `json:"name,omitempty"`
	Workdir    string `json:"workdir,omitempty"`
}

// ImportResult responde a chats.import con los chats nuevos.
type ImportResult struct {
	Chats []ChatDetail `json:"chats"`
	Runs  int          `json:"runs"`
}

// HistoryParams son los parámetros de chats.history. Limit acota cuántas
// ejecuciones se devuelven (0 = 50, máximo 200).
type HistoryParams struct {
	ChatID string `json:"chat_id"`
	Limit  int    `json:"limit,omitempty"`
}

// HistoryRun es una ejecución del historial del chat, con el proveedor en
// que empezó y el recuento de sus acciones.
type HistoryRun struct {
	Run
	Provider  string `json:"provider"`
	ChatTitle string `json:"chat_title"`
	// Actions cuenta las llamadas a herramientas; ChangesApplied y
	// ChangesDenied, los parches aplicados y los rechazados (por el usuario o
	// por el motor).
	Actions        int `json:"actions"`
	ChangesApplied int `json:"changes_applied"`
	ChangesDenied  int `json:"changes_denied"`
}

// HistoryResult responde a chats.history. Total es el número de
// ejecuciones del chat (puede ser mayor que len(Runs)).
type HistoryResult struct {
	Runs  []HistoryRun `json:"runs"`
	Total int          `json:"total"`
}

// RunsParams son los parámetros de runs.list.
type RunsParams struct {
	ChatID string `json:"chat_id"`
}

// Run resume una ejecución.
type Run struct {
	ID     string `json:"id"`
	ChatID string `json:"chat_id"`
	// Goal es el mensaje del usuario, sin la lista de adjuntos que el motor
	// le añadió para la IA; esa lista va en Attachments (rutas como las ve
	// la IA).
	Goal        string   `json:"goal"`
	Attachments []string `json:"attachments,omitempty"`
	// Workdir es la carpeta donde trabaja la ejecución, fijada al crearla.
	Workdir    string `json:"workdir,omitempty"`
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
	// estado (p. ej. la carpeta del chat ya no existe). runs.resume
	// reintenta.
	DriverError string `json:"driver_error,omitempty"`
	// PendingPrompt es el texto que hay que enviar al chat del proveedor
	// cuando State es awaiting_reply (completo, sin recortar).
	PendingPrompt string `json:"pending_prompt,omitempty"`
	// ReplyDelivered: runs.reply ya entregó la respuesta a PendingPrompt y el
	// motor aún no la procesa. No hay que volver a enviarla.
	ReplyDelivered bool `json:"reply_delivered,omitempty"`
	// FormatErrorsInRow: respuestas seguidas del chat que no siguieron el
	// protocolo, con State awaiting_reply (PendingPrompt es la corrección).
	// Desde 2 (la primera corrección ya llevó las instrucciones completas si
	// la IA las había perdido, TASK-050), el panel ofrece seguir en una
	// conversación nueva o en otro chat.
	FormatErrorsInRow int `json:"format_errors_in_row,omitempty"`
	// WithSummary: el primer mensaje llevó contexto del chat (memoria o
	// resumen del trabajo anterior).
	WithSummary bool `json:"with_summary,omitempty"`
	// ShortIntro: el primer mensaje no repitió las instrucciones del
	// protocolo porque el chat ya las recibió en un ciclo anterior.
	ShortIntro bool `json:"short_intro,omitempty"`
	// OutsideMessages son los mensajes escritos a mano en la conversación
	// antes del ciclo (runs.start); con ShortIntro falso en una
	// conversación que ya tenía las instrucciones, se reenviaron (ADR-0044).
	OutsideMessages int `json:"outside_messages,omitempty"`
	// Resent: el ciclo siguió en la misma conversación y reenvió las
	// instrucciones completas por los mensajes escritos a mano.
	Resent bool `json:"resent,omitempty"`
	// MaxMessageBytes es el tope de cada mensaje al chat (0 = sin tope).
	MaxMessageBytes int `json:"max_message_bytes,omitempty"`
	// MemorySavedRev es la revisión de la memoria del chat que guardó
	// el ciclo (0 = no la cambió).
	MemorySavedRev int64 `json:"memory_saved_rev,omitempty"`
	// MemoryProposal es la memoria que propuso la IA y no se guardó porque
	// el usuario la editó durante el ciclo. Para aceptarla:
	// chats.set_memory con la revisión actual.
	MemoryProposal string `json:"memory_proposal,omitempty"`
	// MemoryProposalReason dice por qué la propuesta no se guardó sola:
	// "decisions" (acorta o quita decisiones guardadas, TASK-058; el resto
	// de la memoria sí se guardó) o "conflict" (el usuario editó la memoria
	// durante el ciclo).
	MemoryProposalReason string `json:"memory_proposal_reason,omitempty"`
	// NewConversation: PendingPrompt (o el texto que se está armando) va a
	// una conversación nueva del sitio, con un traspaso. HandoffReason:
	// budget (la conversación creció demasiado), provider (el chat avisó
	// que llegó a su límite), user (lo pidió el usuario) o switch (la tarea
	// sigue en otro chat web, HandoffProvider; TASK-040, ADR-0034).
	NewConversation bool   `json:"new_conversation,omitempty"`
	HandoffReason   string `json:"handoff_reason,omitempty"`
	HandoffProvider string `json:"handoff_provider,omitempty"`
	// NotesRequest: PendingPrompt pide a la IA, en la conversación que se
	// cierra, notas para la siguiente (traspaso por tamaño, ADR-0026). Va
	// en la misma conversación; el traspaso viene después.
	NotesRequest bool `json:"notes_request,omitempty"`
	// ConversationBudget es el tamaño de conversación del sitio con el que
	// el motor pasa a una nueva (0 = sin tope), según el plan que indicó la
	// extensión al empezar el ciclo (StartRunParams.PaidPlan).
	ConversationBudget int `json:"conversation_budget,omitempty"`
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

// RunsResult responde a runs.list, de la ejecución más vieja a la más nueva.
type RunsResult struct {
	Runs []Run `json:"runs"`
}

// StartRunParams son los parámetros de runs.start: un mensaje del usuario,
// que abre un ciclo. La ejecución queda fijada al chat. Sin ChatID, el motor
// crea un chat con el proveedor Provider (obligatorio entonces), con las
// primeras palabras del mensaje como nombre y su carpeta propia (ADR-0043).
//
// El primer mensaje del ciclo lleva las instrucciones completas del
// protocolo si es el primer ciclo del chat o si FreshConversation (la
// conversación del proveedor es nueva); si no, solo un recordatorio. La
// memoria del chat va en el primer ciclo, y en los siguientes solo si cambió
// desde lo que vio la IA. Con WithSummary, el primer ciclo lleva además el
// resumen de las tareas anteriores del chat.
type StartRunParams struct {
	ChatID      string `json:"chat_id,omitempty"`
	Goal        string `json:"goal"`
	WithSummary bool   `json:"with_summary,omitempty"`
	// Attachments son rutas absolutas de archivos elegidos en el panel
	// (ADR-0033, máximo 10). Los de fuera de la carpeta del chat quedan
	// autorizados (solo ese archivo) para las tareas del chat; el mensaje
	// a la IA lleva la referencia de cada uno. Si uno no se puede adjuntar,
	// runs.start falla sin empezar nada.
	Attachments       []string `json:"attachments,omitempty"`
	FreshConversation bool     `json:"fresh_conversation,omitempty"`
	// MaxSteps sube o baja el límite de mensajes del modelo en el ciclo
	// (0 = el del motor, 100 por defecto; máximo 500).
	MaxSteps int `json:"max_steps,omitempty"`
	// PaidPlan: el usuario usa un plan de pago del sitio, con más contexto;
	// las conversaciones crecen más antes de pasar a una nueva (ADR-0026).
	// Se ignora en sitios sin plan de pago y en modelos que no son chats web.
	PaidPlan bool `json:"paid_plan,omitempty"`
	// Provider es el chat web desde el que el usuario escribe
	// ("assisted:<sitio>"; vacío = el del chat; obligatorio sin ChatID). Si
	// no es el del chat (la
	// tarea anterior siguió en otro sitio, TASK-040), el ciclo empieza en
	// una conversación nueva de ese sitio, con todo lo de un primer ciclo, y
	// el chat pasa a ese proveedor cuando el sitio responde.
	Provider string `json:"provider,omitempty"`
	// MessagesLeft lo mandaban las extensiones hasta la 0.31.0 (un cupo
	// estimado por sitio). El motor lo ignora: no supone límites de los
	// sitios (ADR-0042).
	MessagesLeft *int `json:"messages_left,omitempty"`
	// OutsideMessages son los mensajes del usuario sin marca en la
	// conversación desde el último mensaje con marca (o desde el principio)
	// (ADR-0044). Con más de cero en una conversación que ya recibió las
	// instrucciones, el ciclo las reenvía completas. Si es la primera tarea
	// del chat, el chat queda de origen site.
	OutsideMessages int `json:"outside_messages,omitempty"`
}

// MessageTooLongParams son los parámetros de runs.message_too_long. Step es
// el Run.StepCount leído con PendingPrompt.
type MessageTooLongParams struct {
	RunID string `json:"run_id"`
	Step  int    `json:"step"`
}

// NewConversationParams son los parámetros de runs.new_conversation. Step es
// el Run.StepCount leído con PendingPrompt; Reason es provider, user o
// switch.
//
// Con switch (TASK-040, ADR-0034) la tarea sigue en otro chat web: Provider
// ("assisted:<sitio>", distinto del del chat) recibe el traspaso, con los
// topes de ese sitio (PaidPlan: el usuario paga su plan). Vale aunque el
// texto ya fuera un traspaso. El chat pasa a ese proveedor cuando el sitio
// responde.
type NewConversationParams struct {
	RunID    string `json:"run_id"`
	Step     int    `json:"step"`
	Reason   string `json:"reason"`
	Provider string `json:"provider,omitempty"`
	PaidPlan bool   `json:"paid_plan,omitempty"`
}

// Handoff es un traspaso a una conversación nueva que llegó a hacerse.
type Handoff struct {
	// Step es el Run.StepCount del texto del traspaso (0 = primer mensaje
	// del ciclo); el traspaso ocurre antes del paso Step + 1.
	Step         int    `json:"step"`
	Conversation int    `json:"conversation"`
	Reason       string `json:"reason"`
	PrevBytes    int    `json:"prev_bytes"`
	// NotesBytes es el tamaño de las notas que escribió la IA para la
	// conversación nueva (0 = el traspaso no las llevó; ADR-0026).
	NotesBytes int `json:"notes_bytes,omitempty"`
	// Provider y FromProvider: en un cambio de chat web (Reason switch), a
	// cuál pasó la tarea y de cuál venía.
	Provider     string `json:"provider,omitempty"`
	FromProvider string `json:"from_provider,omitempty"`
	At           int64  `json:"at"`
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
	// Rule es la regla de confianza que lo aprobó sin preguntar (TASK-053):
	// el comando o prefijo, su tipo (exact o prefix) y su alcance (run o
	// chat; project en los planes de antes de TASK-068).
	Rule      string `json:"rule,omitempty"`
	RuleMatch string `json:"rule_match,omitempty"`
	RuleScope string `json:"rule_scope,omitempty"`
	// Trust son las reglas que admite mientras espera aprobación: el
	// comando exacto (TrustExact) y el prefijo de programa y subcomando
	// (TrustPrefix, vacío si no tiene). TrustWhy dice por qué no admite
	// ninguna: sudo, shell (tubería a una shell), redirect (escribe fuera
	// de la carpeta) o guard (la IA leyó contenido externo).
	TrustExact  string `json:"trust_exact,omitempty"`
	TrustPrefix string `json:"trust_prefix,omitempty"`
	TrustWhy    string `json:"trust_why,omitempty"`
}

// Effect es otra acción con efectos que espera (o esperó) aprobación
// (ADR-0021): borrar o mover algo dentro del directorio, o una petición HTTP.
type Effect struct {
	// Kind: "delete", "move", "http", "mcp" o "connector".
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

	// Connector: un conector que propone la IA (kind "connector", TASK-055).
	Connector *Connector `json:"connector,omitempty"`
}

// Connector es un conector propuesto por la IA (mcp_propose): qué servicio
// es, quién lo publica, qué datos ve y qué se ejecuta, para aprobarlo.
type Connector struct {
	Name      string `json:"name"`
	Title     string `json:"title,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Sees      string `json:"sees,omitempty"`
	Docs      string `json:"docs,omitempty"`
	// Source: catalog, registry, url o command. Reviewed: está en el
	// catálogo revisado.
	Source   string `json:"source"`
	SourceID string `json:"source_id,omitempty"`
	Reviewed bool   `json:"reviewed"`
	// Kind: remote o local.
	Kind       string            `json:"kind"`
	Transport  string            `json:"transport"`
	URL        string            `json:"url,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Command    string            `json:"command,omitempty"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	Package    string            `json:"package,omitempty"`
	PackageURL string            `json:"package_url,omitempty"`
	// Needs son los valores que el usuario escribe al aprobar.
	Needs   []ConnectorNeed `json:"needs,omitempty"`
	Login   bool            `json:"login,omitempty"`
	Purpose string          `json:"purpose,omitempty"`
	// Mientras se conecta (acción en marcha): Phase "testing" o "signin";
	// con signin, AuthURL es la página de inicio de sesión que abre el
	// panel y AuthServer su host.
	Phase      string `json:"phase,omitempty"`
	AuthURL    string `json:"auth_url,omitempty"`
	AuthServer string `json:"auth_server,omitempty"`
}

// ConnectorNeed es un valor que pide el conector: una variable de entorno
// o una cabecera (Header). Secret: se escribe como contraseña.
type ConnectorNeed struct {
	Name     string `json:"name"`
	Hint     string `json:"hint,omitempty"`
	Secret   bool   `json:"secret,omitempty"`
	Required bool   `json:"required,omitempty"`
	Header   bool   `json:"header,omitempty"`
}

// ApproveConnectorParams aprueba una propuesta de conector. Values son los
// valores que el usuario escribió, por nombre (Connector.Needs).
type ApproveConnectorParams struct {
	RunID    string            `json:"run_id"`
	ActionID string            `json:"action_id"`
	Values   map[string]string `json:"values,omitempty"`
}

// MCPCatalogResult responde a mcp.catalog.
type MCPCatalogResult struct {
	Entries []CatalogEntry `json:"entries"`
	// Unavailable son servicios muy pedidos que aún no se pueden conectar,
	// con el motivo (TASK-057). Un motor anterior no lo manda.
	Unavailable []CatalogUnavailable `json:"unavailable"`
}

// CatalogUnavailable es un servicio que aún no se puede conectar.
type CatalogUnavailable struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	Publisher string `json:"publisher"`
	Reason    string `json:"reason"`
	Docs      string `json:"docs,omitempty"`
}

// CatalogEntry es un conector del catálogo revisado (los nombres de campo
// son los de la extensión, ADR-0037).
type CatalogEntry struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Publisher   string   `json:"publisher"`
	Summary     string   `json:"summary"`
	Sees        string   `json:"sees"`
	Docs        string   `json:"docs,omitempty"`
	Kind        string   `json:"kind"`
	Transport   string   `json:"transport,omitempty"`
	URL         string   `json:"url,omitempty"`
	Command     string   `json:"command,omitempty"`
	Args        []string `json:"args,omitempty"`
	Needs       string   `json:"needs"`
	TokenHeader string   `json:"tokenHeader,omitempty"`
	TokenHint   string   `json:"tokenHint,omitempty"`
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
	// AutoApproved: se ejecutó sin preguntar por el modo de permisos del
	// proyecto.
	AutoApproved bool `json:"auto_approved,omitempty"`
	// External nombra la fuente cuando el resultado trae contenido externo
	// (documento, archivo descargado, página web, conector MCP; ADR-0029).
	External string `json:"external,omitempty"`
	// Guard: la acción pide aprobación porque la IA ya había leído contenido
	// externo en la conversación; son esas fuentes (ADR-0029).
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
	// Handoffs son los cambios de conversación del proveedor en el ciclo.
	Handoffs []Handoff `json:"handoffs,omitempty"`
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
	// Trust, al aprobar un comando, guarda una regla para no volver a
	// preguntar por los iguales (TASK-053).
	Trust *TrustParams `json:"trust,omitempty"`
}

// TrustParams pide, al aprobar un comando, permitir los iguales sin
// preguntar en esa carpeta. Match: exact o prefix. Scope: run (hasta
// terminar la tarea) o chat (siempre en el chat; "project" se acepta igual).
type TrustParams struct {
	Match string `json:"match"`
	Scope string `json:"scope"`
}

// DecideAllParams son los parámetros de runs.decide_all: las acciones que el
// usuario aprobó juntas.
type DecideAllParams struct {
	RunID     string   `json:"run_id"`
	ActionIDs []string `json:"action_ids"`
}

// TrustRule es una regla de confianza de un chat.
type TrustRule struct {
	ID string `json:"id"`
	// RunID no vacío: vale solo hasta que termine esa tarea.
	RunID   string `json:"run_id,omitempty"`
	Match   string `json:"match"`
	Command string `json:"command"`
	// Dir es la carpeta absoluta; ShownDir, relativa a la del chat.
	Dir       string `json:"dir"`
	ShownDir  string `json:"shown_dir"`
	CreatedAt int64  `json:"created_at"`
}

// RulesParams son los parámetros de permissions.rules.
type RulesParams struct {
	ChatID string `json:"chat_id"`
}

// RulesResult responde a permissions.rules.
type RulesResult struct {
	Rules []TrustRule `json:"rules"`
}

// RemoveRuleParams son los parámetros de permissions.remove_rule.
type RemoveRuleParams struct {
	ChatID string `json:"chat_id"`
	RuleID string `json:"rule_id"`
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

// MCPServer es un servidor MCP configurado, con su estado en el motor.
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

// MetricsParams pide las métricas (de un chat, o de todos si ChatID es
// vacío).
type MetricsParams struct {
	ChatID string `json:"chat_id,omitempty"`
}

// Metrics son las métricas por tarea (TASK-048, ADR-0040). Solo números,
// estados y códigos: nunca el pedido, respuestas, nombres ni rutas. Text es
// lo mismo en tablas Markdown, listo para copiar.
type Metrics struct {
	Engine   string         `json:"engine"`
	Protocol int            `json:"protocol"`
	Tasks    []TaskMetrics  `json:"tasks"`
	Totals   []MetricsTotal `json:"totals"`
	Text     string         `json:"text"`
}

// MetricsCounts son los números que se suman por tarea y por sitio y plan.
type MetricsCounts struct {
	// Messages son los mensajes al chat que tuvieron respuesta (en modelos
	// locales, las respuestas); TooLong, los que el sitio rechazó por largo.
	Messages   int   `json:"messages"`
	TooLong    int   `json:"too_long"`
	SentBytes  int64 `json:"sent_bytes"`
	ReplyBytes int64 `json:"reply_bytes"`
	// FormatErrors cuenta los errores de formato por código del protocolo
	// ("unknown" en tareas anteriores a las métricas).
	FormatErrors    map[string]int `json:"format_errors"`
	MemoryReminders int            `json:"memory_reminders"`
	Notes           int            `json:"notes"`
	// Resends cuenta los ciclos que reenviaron las instrucciones completas
	// porque la persona había escrito a mano en la conversación (ADR-0044).
	Resends int `json:"resends"`
	// Handoffs cuenta los traspasos a otra conversación por motivo (budget,
	// provider, user, switch).
	Handoffs          map[string]int `json:"handoffs"`
	Actions           int            `json:"actions"`
	AutoApproved      int            `json:"auto_approved"`
	ApprovalsAsked    int            `json:"approvals_asked"`
	ApprovalsRejected int            `json:"approvals_rejected"`
	// ApprovalStops son las veces (pasos) que la tarea esperó al usuario:
	// con "Aprobar todo" una pausa cubre varias aprobaciones (TASK-053).
	ApprovalStops int   `json:"approval_stops"`
	ActiveMs      int64 `json:"active_ms"`
}

// TaskMetrics es una tarea. Site es el sitio de su primer mensaje
// ("chatgpt", "gemini", "ollama"…); Sites, todos en orden si siguió en otro.
// Result es el estado y Reason el código del motivo (p. ej. contract,
// limit_steps), sin el texto. Web: el sitio es un chat web (sesión
// asistida); Paid solo tiene sentido ahí.
type TaskMetrics struct {
	Run       string   `json:"run"`
	StartedAt int64    `json:"started_at"` // milisegundos Unix
	Site      string   `json:"site"`
	Sites     []string `json:"sites"`
	Web       bool     `json:"web"`
	Paid      bool     `json:"paid"`
	Result    string   `json:"result"`
	Reason    string   `json:"reason,omitempty"`
	MetricsCounts
}

// MetricsTotal suma las tareas de un sitio y plan.
type MetricsTotal struct {
	Site      string `json:"site"`
	Web       bool   `json:"web"`
	Paid      bool   `json:"paid"`
	Tasks     int    `json:"tasks"`
	Completed int    `json:"completed"`
	MetricsCounts
}

// SupportReport es la parte del motor del informe para soporte. Nunca lleva
// texto de conversaciones, contenido de archivos, rutas personales ni
// secretos: los registros pasan por la limpieza de internal/support.
type SupportReport struct {
	// License es el estado de la licencia, sin la clave (TASK-076).
	License  string `json:"license,omitempty"`
	Engine   string `json:"engine"`
	Protocol int    `json:"protocol"`
	// Extension es la versión de la extensión que trae la instalación del
	// motor (vacía en desarrollo sin registrar).
	Extension string `json:"extension,omitempty"`
	Go        string `json:"go"`
	OS        string `json:"os"`
	OSVersion string `json:"os_version,omitempty"`
	Arch      string `json:"arch"`
	Schema    int    `json:"schema"`
	UptimeSec int64  `json:"uptime_sec"`
	// RestartPending: el motor se cerrará para actualizarse al terminar la
	// tarea en marcha.
	RestartPending bool   `json:"restart_pending"`
	Keyring        string `json:"keyring"`
	Trash          bool   `json:"trash"`
	Shell          string `json:"shell,omitempty"`
	Chats          int    `json:"chats"`
	// Runs cuenta las ejecuciones por estado; Active, las que el motor está
	// avanzando ahora.
	Runs       map[string]int `json:"runs"`
	Active     int            `json:"active"`
	MCPServers int            `json:"mcp_servers"`
	MCPEnabled int            `json:"mcp_enabled"`
	MCPRunning int            `json:"mcp_running"`
	// Python y Node son el estado del entorno incluido (sin rutas ni salida
	// de uv).
	Python PythonEnvSummary `json:"python"`
	Node   PythonEnvSummary `json:"node"`
	Logs   []SupportLog     `json:"logs"`
}

// PythonEnvSummary es un componente del entorno incluido (Python o Node) en
// el informe para soporte.
type PythonEnvSummary struct {
	State   string `json:"state"`
	Version string `json:"version,omitempty"`
	Error   string `json:"error,omitempty"`
}

// EnvStatus responde a env.status y env.repair.
type EnvStatus struct {
	Python PythonEnv `json:"python"`
	Node   NodeEnv   `json:"node"`
}

// Componentes de EnvRepairRequest.
const (
	EnvPython = "python"
	EnvNode   = "node"
)

// EnvRepairRequest pide rehacer un componente: EnvPython (por defecto) o
// EnvNode.
type EnvRepairRequest struct {
	Component string `json:"component,omitempty"`
}

// NodeEnv es el estado del Node incluido (ADR-0035). State: unavailable
// (esta instalación no lo trae), missing, preparing, ready o error. Mientras
// se prepara, Phase (download, extract, check) es el paso Step de Steps;
// durante la descarga, Downloaded de Total bytes (Total 0 si no se sabe).
// Usable: node ya funciona (listo, o el de una versión anterior mientras se
// descarga el nuevo). Detail amplía el error (puede llevar rutas).
type NodeEnv struct {
	State      string `json:"state"`
	Phase      string `json:"phase,omitempty"`
	Step       int    `json:"step,omitempty"`
	Steps      int    `json:"steps"`
	Downloaded int64  `json:"downloaded,omitempty"`
	Total      int64  `json:"total,omitempty"`
	Usable     bool   `json:"usable"`
	Version    string `json:"version,omitempty"`
	Error      string `json:"error,omitempty"`
	Network    bool   `json:"network,omitempty"`
	Detail     string `json:"detail,omitempty"`
}

// PythonEnv es el estado del Python incluido. State: unavailable (la
// instalación no trae uv), missing, preparing, ready o error. Mientras se
// prepara, Phase (python, venv, packages, check) es el paso Step de Steps.
// Usable: python3 ya funciona (listo, o el entorno de una versión anterior
// mientras se prepara el nuevo). Network: el error parece de falta de red.
// Detail es la cola de la salida de uv (puede llevar rutas del equipo).
type PythonEnv struct {
	State     string   `json:"state"`
	Phase     string   `json:"phase,omitempty"`
	Step      int      `json:"step,omitempty"`
	Steps     int      `json:"steps"`
	Usable    bool     `json:"usable"`
	Version   string   `json:"version,omitempty"`
	Libraries []string `json:"libraries"`
	Error     string   `json:"error,omitempty"`
	Network   bool     `json:"network,omitempty"`
	Detail    string   `json:"detail,omitempty"`
}

// SupportLog son las últimas líneas de error de un registro, ya limpias.
type SupportLog struct {
	File  string   `json:"file"`
	Lines []string `json:"lines"`
	Error string   `json:"error,omitempty"`
}
