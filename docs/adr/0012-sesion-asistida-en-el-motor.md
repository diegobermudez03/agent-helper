# ADR-0012: Sesión asistida en el motor

- Fecha: 2026-11-29
- Estado: Aceptada (TASK-013)

## Contexto

ADR-0011 pone la conversación en el chat web del proveedor: la extensión inserta cada texto, el usuario pulsa enviar y la extensión devuelve la respuesta visible. El motor necesita esperar esa respuesta sin perderla con un reinicio, sin gastar el límite de tiempo activo mientras la persona tarda, y sin confundir una respuesta repetida con la del paso siguiente. ADR-0008 dejó abierto si hacían falta notificaciones empujadas.

## Decisión

- **Proveedor `assisted:<sitio>`** (`chatgpt`, `gemini`, `deepseek`; Claude fuera por ADR-0010). Su modelo es el adaptador manual (TASK-010) con un intercambio diferido: en vez de esperar, `Next` devuelve `model.ReplyPending` con el texto a enviar.
- **Estado `awaiting_reply`**. El bucle guarda el texto en `runs.pending_prompt` y deja la ejecución en `awaiting_reply` (no cuenta tiempo activo). `runs.get`/`runs.list` lo exponen completo en `Run.PendingPrompt`.
- **`runs.reply {run_id, step, text}`** guarda la respuesta en `runs.reply` solo si la ejecución sigue en `awaiting_reply`, en el paso `step` (`Run.StepCount` leído con el texto) y sin otra respuesta entregada (`UPDATE` condicional). Si no, `wrong_state`: un reintento de la extensión no se toma como respuesta del paso siguiente. El motor procesa la respuesta con el mismo contrato que cualquier modelo y la borra en la misma transacción que guarda el paso; si es inválida, el siguiente texto pendiente es la corrección.
- **Reinicios**: el texto pendiente está en la base; una respuesta entregada y no procesada también, y el arranque la procesa (la ejecución quedó en `running`). Cancelar desde `awaiting_reply` limpia ambos campos.
- **Prompt para chats web** (`run.WebSystemPrompt`): contrato con un ejemplo y una línea por herramienta (`read_file {path*: string, …}`), ~2,9 KB frente a ~4,5 KB del prompt con esquemas JSON. Pide la respuesta **en un bloque ```json**: el chat muestra Markdown y fuera de un bloque de código los `_` o `*` de los argumentos se mostrarían como formato. El adaptador manual del CLI usa el mismo prompt (también va a un chat web).
- **Resumen de proyecto** (`projects.summary`): tareas recientes del proyecto (de cualquier chat), su resultado y los archivos cambiados, en inglés y corto. La extensión lo antepone a la tarea al empezar en otro chat o con otro proveedor.
- **Sin notificaciones empujadas por ahora**: la extensión consulta `runs.get` (o `chats.list`, que ya trae `active_run_state`). El ritmo lo marca una persona que pulsa enviar; consultar cada 0,5–1 s un socket local es barato, y el puente de Native Messaging (TASK-012) se mantiene como petición-respuesta. Se reconsidera si el puente necesita más de un mensaje en vuelo.

## Alternativas

- **Esperar dentro de `Next` con un canal en memoria**: más simple, pero la ejecución quedaría en `running` horas consumiendo el límite de tiempo activo, y un reinicio perdería la espera.
- **Reusar `paused` con un motivo**: evita reconstruir la tabla, pero mezcla "el modelo falló" con "esperando a la persona" y `runs.resume` pediría el texto otra vez.
- **Recalcular el texto pendiente desde el historial en cada consulta**: no necesita columna, pero exige abrir el proyecto (herramientas) en cada `runs.get`.

## Consecuencias

- Esquema 2: la migración reconstruye `runs` (SQLite no cambia un `CHECK`). Las migraciones con la cabecera `-- foreign_keys: off` se aplican con las claves foráneas apagadas y se confirman solo si `foreign_key_check` sale limpio; sin eso, borrar la tabla vieja borraría en cascada pasos y acciones.
- La consola Wails muestra el estado nuevo pero no tiene caja de respuesta: las ejecuciones asistidas se prueban por el socket o con la extensión.
