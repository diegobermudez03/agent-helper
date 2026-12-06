# ADR-0026: Contexto entre conversaciones escrito por la IA y conversaciones más largas

- Fecha: 2026-12-03
- Estado: Aceptada (TASK-034). Actualiza ADR-0018 (memoria del proyecto, herramientas) y ADR-0023 (qué lleva el traspaso y cuándo se cambia de conversación). Ampliada el 2026-12-06 con TASK-058 (sección "Memoria por secciones y traspaso con estado del motor"): el punto 2 deja de pedir la memoria entera en 3000 caracteres.

## Contexto

Tras probar TASK-029 en Gemini, Juan Diego pidió dos cosas: que el paso a otra conversación no dependa de un resumen corto armado por el motor, y que las conversaciones no se corten tan pronto.

Hasta ahora (ADR-0018, ADR-0023):

- El traspaso lo armaba el motor: mensaje del usuario, contexto del proyecto (memoria y **últimas 10 tareas**, recortadas) y una línea por llamada del ciclo. La IA no escribía nada para la conversación siguiente: lo que había entendido (por qué hizo cada cosa, qué le faltaba, datos que ya había buscado) se perdía.
- La memoria del proyecto era opcional ("si algo cambió"): una IA que la olvidaba dejaba al siguiente chat sin contexto.
- Las tareas más viejas que las 10 últimas no llegaban a la IA de ninguna forma.
- Los topes de conversación (64 KB en ChatGPT y Gemini, 160 KB en DeepSeek) siguen el contexto de los planes gratuitos, aunque el usuario pague un plan con mucho más.

Datos de contexto por plan (2026-12, fuentes secundarias salvo Google; sin medir, TASK-025): ChatGPT gratis ~16-27k tokens, Plus ~32-54k, Pro 128k; Gemini sin plan 32k, Google AI Plus 128k, Pro y Ultra 1M ([ayuda de Gemini](https://support.google.com/gemini/answer/16275805)); DeepSeek ~128k, sin plan de pago del chat web.

## Decisión

### 1. Notas de traspaso escritas por la IA

- Cuando la conversación llega a su tope **a mitad de un ciclo** y la última respuesta de la IA llamó herramientas, el siguiente mensaje no es el traspaso: es una **petición de notas** en la misma conversación (`Run.NotesStep`, `api.Run.notes_request`). Pide qué quiere el usuario, qué está hecho, qué falta, decisiones y datos que habría que volver a buscar, en unos 4000 caracteres, como `{"type":"notes","text":"…"}` en un bloque ```json. **No lleva los resultados nuevos**: esos van en el traspaso (la conversación vieja está llena; no se gasta texto ahí).
- La respuesta es un paso `notes` (cuenta para el límite de pasos). `protocol.ParseNotes` acepta el objeto `notes` o, si la respuesta no trae ningún JSON, el texto entero (unas notas en prosa sirven). Se guardan recortadas a 6 KiB (`protocol.MaxNotesBytes`) en `runs.handoff_notes`.
- El siguiente mensaje es el traspaso (ADR-0023) con una sección "Your notes, written at the end of the previous conversation". Con notas, el contexto del proyecto y la lista de llamadas bajan de 6 a 3 KiB cada uno: el traspaso no crece en el peor caso.
- **Caídas al traspaso de antes** (sin notas, sin insistir): la respuesta no trae notas (otro JSON, JSON mal formado); el chat avisa que la conversación está llena o rechaza la petición por larga (`runs.new_conversation {reason: provider}` o `runs.message_too_long` sobre la petición: el texto pasa a ser el traspaso y el tope de mensaje no baja); el usuario pide "Seguir en una conversación nueva"; o la última respuesta fue una corrección o un recordatorio (la IA no está trabajando).
- `"notes"` no es un turno del contrato: fuera de la petición, `Validate` lo rechaza como `unknown_type`.
- Al **empezar un ciclo** en una conversación que ya pasó del tope no se piden notas: el ciclo anterior cerró con su respuesta final y la memoria (punto 2), que cumplen ese papel.
- Se registra en `handoffs.notes_bytes` (`api.Handoff.notes_bytes`); el panel dice "con notas que la IA escribió antes de pasar".

### 2. Memoria exigida

- El prompt del chat web pide `"memory"` **siempre que el ciclo cambió archivos o fijó algo que vale la pena guardar** (se omite solo si nada cambió), con las secciones Goal, State, Decisions y Next steps, en menos de unos 3000 caracteres. El tope duro sigue en 16 KiB (`protocol.MaxMemoryBytes`).
- Si una respuesta final **sin memoria** cierra un ciclo que cambió archivos con éxito (`apply_patch`, `delete_path`, `move_path`), el motor la guarda como paso `memory_reminder` y envía un **recordatorio** (una vez por ciclo): repetir la respuesta final con la memoria, o con `"memory": ""` si no hay nada que guardar. La siguiente respuesta final cierra el ciclo con o sin memoria.
- `"memory": ""` (o solo espacios) ya **no borra** la memoria: es "sin cambios". Para vaciarla, el usuario la edita en el panel.
- Solo para modelos que reciben el prompt del chat web (adaptador manual y sesión asistida, `*model.Manual`); Ollama y los simulados no conocen `memory`.
- No cuentan los comandos (`run_command`): el motor no sabe si cambiaron algo, y recordar tras cada `ls` gastaría mensajes.

### 3. Historial bajo demanda: `project_history`

- Herramienta de solo lectura, registrada en toda ejecución (como `read_output`): `{task, offset, limit, query}`.
  - Sin `task`: una página (10 por defecto, 20 como mucho) de las tareas del proyecto, de la más nueva a la más vieja, con número (1 = la más vieja; estable), fecha, proveedor, estado, archivos cambiados, mensaje (240 bytes) y respuesta (400 bytes); `query` deja las que contienen todas sus palabras en el mensaje o la respuesta. Dice cómo pedir la página siguiente.
  - Con `task`: esa tarea entera (mensaje y respuesta hasta 8 KiB cada uno, una línea por llamada hasta 16 KiB, archivos cambiados).
- Solo lee las tareas del proyecto de la ejecución y nunca la tarea en curso. El contexto inicial no crece: con más de 10 tareas, dice que `project_history` las lista todas.

### 4. Tamaño de conversación por plan

- Ajuste por sitio en el panel ("Uso un plan de pago de ChatGPT/Gemini", `sendPrefs[site].paid`), solo en sitios con plan de pago (`PAID_SITES`: ChatGPT y Gemini). La extensión lo manda en `runs.start {paid_plan: true}`; el motor fija el tope al crear la ejecución (`api.Run.conversation_budget`), así que vale desde la siguiente tarea.
- Topes: ChatGPT 64 000 gratis / **128 000** de pago (~32-40k tokens, dentro de Plus); Gemini 64 000 / **320 000** (~80-100k tokens, dentro de AI Plus); DeepSeek 160 000 sin plan de pago. `--conversation-bytes` sigue mandando sobre todos (desarrollo).
- Los topes gratuitos no cambian hasta medirlos (TASK-025). El tope de cada mensaje tampoco: se ajusta solo con los rechazos por largo (ADR-0018).

### Costo

Medido con las herramientas reales del motor:

| Qué | Antes | Ahora |
|---|---|---|
| Primer mensaje de cada conversación (instrucciones y herramientas) | 6 487 bytes | 6 960 bytes (+473: reglas de memoria y `project_history`) |
| Traspaso por tamaño | reemplaza al mensaje que tocaba | +1 mensaje: la petición de notas (~790 bytes) y su respuesta (≤ 6 KiB, se piden ~4 000 caracteres) en la conversación que se cierra |
| Traspaso con notas | ≤ 4 + 6 + 6 KiB (mensaje, contexto, llamadas) | ≤ 4 + 6 + 3 + 3 KiB (mensaje, notas, contexto, llamadas): igual en el peor caso |
| Ciclo que cambia archivos | memoria opcional | +1 mensaje (~470 bytes) solo si la IA olvida la memoria |
| Historial | 10 tareas en el contexto | igual; más, solo si la IA llama `project_history` (una llamada, sin mensaje extra si va con otras) |

En ChatGPT gratis (~10 mensajes cada 5 h) el traspaso con notas cuesta un mensaje de esos; a cambio, la conversación nueva no rehace lo que la IA ya sabía. Con plan de pago, los traspasos son raros.

### Versiones

- Esquema 9: `steps.kind` admite `notes` y `memory_reminder` (se reconstruye la tabla con las claves foráneas apagadas), `runs.notes_step`, `runs.handoff_notes`, `handoffs.notes_bytes`.
- No sube `ipc.ProtocolVersion`: los campos son nuevos y opcionales. Una extensión vieja con un motor nuevo envía la petición de notas como cualquier mensaje (va en la misma conversación); una extensión nueva con un motor viejo manda `paid_plan`, que el motor viejo ignora.
- Extensión 0.11.0.
- Las reglas nuevas del prompt y `project_history` llegan a un chat abierto solo con `fresh_conversation` o un traspaso (ADR-0018).

## Memoria por secciones y traspaso con estado del motor (TASK-058, 2026-12-06)

La beta mostró en las cuatro pruebas que cambiar de conversación obligaba a releer lo ya leído y dependía solo del resumen de la IA. Se decide:

### 5. Memoria por secciones

- La memoria sigue siendo **un texto Markdown** (contexto, archivo exportado, edición a mano), con cuatro secciones bajo `## `: Goal, State, Decisions, Next steps; el texto fuera de ellas es la parte libre (Other), que va delante sin título. Lo lee y escribe `internal/memsec`, que acepta también `Goal:`, `**Goal**` o `# goal` y los deja en la forma canónica.
- La IA manda **solo las secciones que cambian**; el motor las pone sobre la memoria guardada (`memsec.Merge`) y conserva las demás. Una sección con título y sin texto se vacía. Un `@memory` sin títulos reemplaza la parte libre (o la memoria entera, si la guardada no tiene secciones, como antes).
- **Decisions solo crece**: una versión con menos líneas o con menos del 90 % de los bytes (`memsec.Shrinks`) no se guarda sola. El resto de la actualización sí se guarda y la memoria con la Decisions nueva queda en `Run.MemoryProposal`, con `memory_proposal_reason: "decisions"` en la vista; el panel la ofrece con "Usar esta memoria". El caso de antes (el usuario editó la memoria durante el ciclo) sigue igual, con motivo `conflict` y la actualización ya fusionada sobre la edición.
- Topes por sección (`memsec.Limits`): Other 2 KiB, Goal 1 KiB, State 4 KiB, Decisions 6 KiB, Next steps 2 KiB; su suma cabe en los 16 KiB de `protocol.MaxMemoryBytes`. Una sección más larga es un error de formato (`memory_too_long`, nombra la sección). Las instrucciones dicen esos topes en vez de "menos de unos 3000 caracteres".
- Fecha por sección: `projects.memory_section_times` (esquema 17, JSON `{sección: ms}`), que `SetMemory` actualiza comparando secciones, también en las ediciones a mano. `projects.get` da `memory_sections` (nombre, texto, `updated_at`) y el panel muestra cada sección con "Cambió <fecha>". El archivo exportado lleva `memory_section_times` opcional: los lectores anteriores lo ignoran, así que `projfile.Version` no sube.

### 6. Traspaso con estado del motor

- Cada línea de "Done so far" lleva el `action_id` de la llamada y el traspaso dice que `read_more {"id":"<action_id>"}` devuelve el resultado guardado **sin volver a ejecutar nada** (ya lo hacía desde TASK-051; ahora la IA lo sabe). El historial de otras tareas (`project_history`) no lleva ids: `read_more` solo lee la tarea en curso.
- "State kept by the engine", sin pedírselo a la IA: archivos cambiados en la tarea, último comando terminado (no los de segundo plano) con su código de salida y su `action_id`, acciones que esperan aprobación, procesos en segundo plano vivos (`Env.Background`, de `command.Procs.Running`) y conectores usados (`mcp_call`, `mcp_read`). Las líneas que no aplican no salen.
- **Extractos**: en sus notas, la IA puede escribir una línea `@excerpt <action_id> <desde>-<hasta>`; el traspaso la reemplaza por esas líneas del resultado guardado (si el resultado tiene líneas numeradas, como un archivo leído, el rango son esos números). Tope: 3 KiB por extracto y, en total, 6 KiB o un sexto del tope de mensaje del sitio si es menor (~2,6 KiB en Gemini gratis, ~4 KiB en ChatGPT gratis: el traspaso ya lleva las instrucciones completas); pasado el tope, el traspaso dice que se lea con `read_more`. Un `action_id` que no es de la tarea sale como tal, sin texto.

### Costo de TASK-058

| Qué | Antes | Ahora |
|---|---|---|
| Primer mensaje | 11 651 bytes | 11 835 (+184: secciones, Decisions solo crece y topes) |
| Petición de notas | ~790 bytes | ~1 150 (+360: qué lleva el traspaso y cómo citar extractos) |
| Traspaso | ≤ 4 + 6 + 3 + 3 KiB | + ~25 bytes por llamada (el `action_id`), el estado del motor (~100-600 bytes) y los extractos citados (≤ 6 KiB, menos en sitios con mensajes cortos) |
| Mensajes | — | ninguno más; a cambio, releer un resultado tras el traspaso es una llamada a `read_more` en vez de repetir la herramienta, y suele ir junto con otras |

Ninguna de estas reglas cambia `ipc.ProtocolVersion`; el texto nuevo llega a un chat abierto solo con una conversación nueva (ADR-0018). Extensión 0.31.0.

## Alternativas

- **Notas en el mismo mensaje del traspaso** (pedirlas al final del ciclo anterior o con cada respuesta): obligaría a la IA a mantener notas en cada mensaje, con más texto en todos; o llegarían tarde.
- **Notas con los resultados nuevos**: la IA las escribiría con todo al día, pero el texto va a una conversación que ya está llena, que puede olvidar el principio o rechazarlo.
- **Corregir una respuesta sin notas**: otro mensaje en una conversación llena; el traspaso del motor ya basta como respaldo.
- **Recordar la memoria en cada ciclo sin ella**: gastaría mensajes en ciclos de solo lectura o de preguntas; los cambios de archivos son la señal más clara de que algo cambió.
- **Todas las tareas en el contexto inicial**: crece sin tope con el proyecto y casi nunca hace falta; bajo demanda cuesta solo cuando sirve.
- **Memoria en una tabla por secciones** (TASK-058): exigiría cambiar el archivo exportado, el contexto y la edición a mano; con el texto Markdown en forma canónica basta una columna de fechas.
- **Decisions que se guarda siempre y se puede deshacer**: una decisión perdida no se nota hasta que la IA la contradice; preguntar antes cuesta un clic y solo cuando acorta.
- **Detectar el plan del usuario**: los sitios no lo muestran de forma estable y dependería de leer más de la página; el usuario sabe qué paga.

## Consecuencias

- Un traspaso por tamaño gasta un mensaje más; los avisos de conversación llena y los traspasos pedidos por el usuario no (sin notas).
- Los guiones del sitio de pruebas que cambian archivos traen memoria en su respuesta final (si no, recibirían el recordatorio).
- Los topes de pago son provisionales, como los gratuitos (TASK-025). Si un sitio olvida el principio antes, se bajan.
- El sitio de pruebas transmite las respuestas largas en 25 trozos como mucho (el escenario de notas usa respuestas de ~33 KB).
