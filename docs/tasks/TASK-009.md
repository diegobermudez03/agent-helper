# TASK-009: UI del prototipo

- Estado: Hecha
- Fase: F1
- Depende de: TASK-004, TASK-005, TASK-008
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Chat, lista de proyectos, selector de proveedor/chat en el encabezado, progreso de la ejecución, diff con aprobación y respuesta final.

## Criterios de aceptación

- [x] Cambiar de chat durante una ejecución no la redirige.
- [x] Aprobar o rechazar un diff desde la UI.
- [x] Cancelar una ejecución en curso.

## Qué se hizo

- **Motor** (ADR-0008): paquete público `engine/api` con los métodos `providers.list`, `projects.list|add`, `chats.list|create`, `runs.list|start|get|decide|resolve|cancel|resume`. `internal/service` los atiende y conduce cada ejecución en una goroutine del motor, no de la conexión. Al arrancar, `agentd serve` reanuda las ejecuciones en `created`/`running`. El proveedor es del chat (`ollama:<modelo>`, o `script:<nombre>` solo con `--scripts`/`$AGENTD_SCRIPTS`); `run.Config.ModelFor` lo resuelve en cada reanudación.
- **App**: `EngineService` reenvía cada método al motor y reconecta si el motor se reinició (las consultas se reintentan; las acciones hacen ping antes y no se reenvían). `PickFolder` abre el selector de carpetas del sistema.
- **UI** (React): barra lateral de proyectos (`+ Agregar carpeta`), encabezado con selector de chat (marca ● y estado de los que tienen ejecución), proveedor del chat y `+ Nuevo chat` con selector de modelo; aviso de ejecuciones activas en otros chats; conversación con mensaje del usuario, estado, pasos y tiempo, acciones con resultado plegable, diff coloreado con `Aprobar y aplicar` / `Rechazar`, tarjeta de acción indeterminada (`Sí se aplicó` / `No se aplicó`), `Cancelar`, `Reintentar` en pausa y respuesta final. El chat se consulta cada 0,5–1,5 s; cada vista va con `key` por chat y descarta respuestas del chat anterior.
- **Vista previa**: `desktop/frontend/preview/` (motor simulado tipado con los bindings + `node preview/shoot.mjs <carpeta>` → capturas claro/oscuro en Chrome headless).

## Evidencia

2026-11-29:

- Motor, desde `engine/`: `go test -race -count=1 ./... && go vet ./... && gofmt -l .` en verde.
  - `internal/service` (por un socket real, modelo simulado):
    - `TestApproveAndSwitchChatsDoesNotRedirect`: la ejecución de A queda en `awaiting_approval` con el diff (`+hola`, archivo nuevo) y sin escribir; se lanza y completa otra en B; A sigue en su chat y estado, `chats.list` la marca activa y un segundo `runs.start` en A da `chat_busy`; `runs.decide` aprueba → A completa en su chat y `notes.txt` existe; decidir otra vez da `wrong_state`.
    - `TestRejectDoesNotWrite`: rechazo → `denied`, archivo no escrito, ejecución completa.
    - `TestCancelRunningRun`: con el modelo "pensando" un minuto, `runs.cancel` deja `cancelled` en menos de 5 s y el driver se detiene; cancelar o reanudar otra vez da `wrong_state`.
    - `TestCancelAwaitingApproval`: cancelar con un diff pendiente; aprobar después da `wrong_state` y no escribe.
    - `TestEngineRestartResumesRunningRun`: apagar el motor a mitad deja `running`; al arrancar otro, la reanuda y completa.
    - `TestModelErrorPausesAndResumeRetries`: Ollama caído → `paused (model_error)`; `runs.resume` reintenta sin contar pasos.
    - `TestValidationErrors`: rutas relativas, archivos, `/`, proveedores desconocidos o con `../`, títulos vacíos, ids inexistentes y parámetros mal tipados dan `invalid`/`not_found`; agregar la misma carpeta devuelve el mismo proyecto.
  - `internal/store`: `ListProjects`, `ListChats` (con ejecución activa) y `RunsInState`.
- App, desde `desktop/`: `go test -race -count=1 . ./internal/...` en verde. `TestServiceAgainstRealEngine` compila el `agentd` real, la app lo lanza y recorre proyecto → dos chats → diff → cambio de chat → aprobación → archivo escrito; tras SIGTERM al motor, `Runs` reconecta a uno nuevo con los mismos datos y `StartRun` con la conexión caída reconecta sin duplicar. `pnpm exec tsc --noEmit` en verde (incluye el motor simulado de la vista previa).
- `wails3 package` → `bin/AgentHelper.app`, firma ad-hoc verificada. Abierta con `AGENT_HELPER_DIR=/tmp/ah-ui/engine AGENTD_SCRIPTS=/tmp/ah-ui/scripts`, la app lanza su `agentd`; por el socket (`nc -U`) se agrega el proyecto, se crea un chat `script:demo`, `runs.start` deja `list_dir` y `read_file` en `ok` y `apply_patch` en `awaiting_approval`; `runs.decide` aprueba → `completed` con "Dejé una nota en notes.txt." y el archivo escrito. Sin procesos sueltos al cerrar.
- Revisión visual con `preview/shoot.mjs` (capturas claro y oscuro a 1100×740): diseño legible, diff coloreado, botones de aprobación visibles al quedar la conversación pegada abajo. Corregidos en la revisión: plural de "respuesta corregida", ancho de tabulaciones del diff y desplazamiento automático.

## Notas

- La revisión en la ventana real y con Ollama queda para Juan Diego (ver STATUS): la sesión no puede ver la ventana de la app.
- El borrador del mensaje se pierde al cambiar de chat (el compositor es por chat). Mejorar si molesta.
- No hay notificaciones empujadas: la UI consulta. Suficiente para un usuario local; revisar en F2 si el puente de Chrome necesita eventos (ADR-0008).
