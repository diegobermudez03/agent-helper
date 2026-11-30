# ADR-0008: API de proyectos, chats y ejecuciones por IPC

- Fecha: 2026-11-29
- Estado: Aceptada (TASK-009)

## Contexto

TASK-009 necesita que la app cree proyectos y chats, inicie ejecuciones, muestre su progreso y transmita aprobaciones, rechazos, confirmaciones de acciones indeterminadas y cancelaciones. El brief exige que cambiar de chat no redirija una ejecución, y ADR-0007 dejó el canal (socket, `hello`, JSON por línea) sin métodos de ejecuciones.

## Decisión

- **Métodos** en el paquete público `engine/api` (tipos compartidos por motor y clientes; la app genera de ellos los tipos TypeScript): `providers.list`, `projects.list|add`, `chats.list|create`, `runs.list|start|get|decide|resolve|cancel|resume`. Errores con código: `not_found`, `invalid`, `chat_busy`, `wrong_state`. Son métodos nuevos y compatibles: `ipc.ProtocolVersion` sigue en 1.
- **Las ejecuciones las conduce el motor**, en una goroutine por ejecución (`internal/service`), independiente de la conexión que la inició. La app solo inicia, consulta y decide. Cerrar la app, perder la conexión o mirar otro chat no la detiene ni la mueve; la base ya la fija a su chat y proyecto (ADR-0005).
- Si se pide avanzar una ejecución mientras su driver se está deteniendo (p. ej. aprobar justo cuando acaba de pedir aprobación), se repite la pasada al terminar: nunca queda una decisión registrada sin procesar.
- **Arranque**: `agentd serve` reanuda las ejecuciones en `created` o `running` (las que dejó un apagado o un corte). Al recibir SIGTERM espera a que las goroutines guarden su estado antes de cerrar la base.
- **Proveedor por chat**: el chat guarda el proveedor (`chats.transport`): `ollama:<modelo>` o `script:<nombre>`. Cada `Resume` resuelve el modelo con `run.Config.ModelFor`, así que una ejecución usa siempre el proveedor de su chat. El proveedor de un chat no cambia; para otro modelo se crea otro chat.
- **Modelos simulados solo para desarrollo**: `agentd serve --scripts <carpeta>` (o `$AGENTD_SCRIPTS`) publica cada `<nombre>.json` como `script:<nombre>`. Sin la opción no existen. Sirve para pruebas de punta a punta y para revisar la UI sin Ollama.
- **Progreso por consulta**: la UI consulta `runs.get` cada 0,5 s mientras la ejecución avanza y `chats.list`/`runs.list` cada 1–1,5 s. `runs.get` recorta lo que envía (argumentos 4 KiB, salidas 16 KiB, diff 256 KiB); la base guarda todo.
- **Reconexión en la app**: si la conexión se cayó, las consultas se reintentan una vez tras reconectar; las acciones (`start`, `decide`, `cancel`…) hacen `ping` antes de enviarse y, si fallan a mitad, no se reenvían: se le pide al usuario revisar el estado.

## Alternativas

- **Eventos empujados por el socket** (suscripción): menos latencia y menos consultas, pero exige multiplexar respuestas y eventos en la conexión, que hoy es una petición a la vez. Para un usuario local, consultar cada 0,5 s sobre un socket es barato. Se reconsidera si el puente de Chrome (F2) o VS Code lo necesitan. Revisado en ADR-0012 para la sesión asistida: se sigue consultando.
- **Conducir la ejecución desde la app** (como el CLI): más simple, pero la ejecución moriría al cerrar la app y dos clientes podrían pelearse por ella.
- **Proveedor por ejecución o editable en el chat**: más flexible, pero al reanudar tras una aprobación podría continuar con otro modelo distinto al que empezó. El brief define el chat como "proveedor y transporte".

## Consecuencias

- Un motor viejo (sin estos métodos) responde `unknown_method`; mientras no haya actualizaciones automáticas, se reinicia a mano (pendiente de ADR-0007).
- Las ejecuciones siguen avanzando sin ningún cliente conectado; con el motor sin cierre por inactividad (ADR-0007) eso es lo deseado.
- Ollama apagado no impide crear chats: la ejecución queda en pausa con `model_error` y `runs.resume` reintenta.
