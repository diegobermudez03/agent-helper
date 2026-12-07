# ADR-0018: Protocolo v2 para chats web

- Fecha: 2026-12-01
- Estado: Aceptada (TASK-019). Detalla la parte "Protocolo y límites" de ADR-0016. ADR-0026 la actualiza: la memoria se exige cuando el ciclo cambió algo (con formato y recordatorio), `"memory": ""` ya no la borra y hay `project_history`. TASK-049 (2026-12-05) añade el formato de respuesta del protocolo v3: ver "Protocolo v3: bloques" al final. TASK-050 (2026-12-06) cambia "instrucciones una sola vez por conversación": ver "Protocolo v3: tarjeta, recuperación y presupuestos". TASK-052 (2026-12-06) añade ignorados, `find_files` y el mapa de la carpeta: ver "Protocolo v3: carpetas grandes".

## Contexto

En los planes gratuitos el recurso escaso son los mensajes (ChatGPT gratis: ~10 cada 5 h con el modelo principal; Gemini gratis: ~32k tokens de contexto), según la [investigación de límites](../research/limites-planes-gratuitos.md). ADR-0016 pide un ciclo con marcas, la memoria del proyecto dentro del mensaje final, herramientas que hagan más por llamada, un tope de tamaño por sitio y un límite de pasos alto. El protocolo v1 (ADR-0012) repetía las instrucciones completas en cada tarea del mismo chat, permitía 8 llamadas por mensaje, leía un archivo por llamada y no tenía tope de tamaño: un resultado grande iba entero, aunque el sitio lo rechazara.

## Decisión

### Ciclo y marcas

- **Un mensaje del usuario abre un ciclo** (una ejecución). Los mensajes intermedios son llamadas a herramientas y resultados. El ciclo se cierra con `{"type":"final","text":…,"memory":…}`.
- **Cada mensaje del motor empieza con una marca** en su primera línea: `[agent-helper:2 run=<id> step=<n>]`. `step=1` es el mensaje que abre el ciclo. Se genera y se lee con `protocol.Marker` / `protocol.ParseMarker`; en JS, `/^\[agent-helper:2 run=([A-Za-z0-9_]{1,64}) step=([1-9]\d{0,5})\]/m`. Con ella, el panel (TASK-020) reconoce una conversación compatible, separa el mensaje del usuario (step=1) de los intermedios y asocia cada respuesta del chat a su ejecución.
- **La respuesta que cierra el ciclo** es la que trae el bloque JSON con `"type":"final"`. No se pide a la IA que copie identificadores: la marca va en nuestro mensaje y la respuesta se asocia por posición (la siguiente del asistente).
- **Instrucciones una sola vez por conversación**: el primer ciclo de un chat lleva las instrucciones completas (`intro = full`, ~4 KB con todas las herramientas). Los siguientes, un recordatorio de una línea (`intro = short`). `runs.start {fresh_conversation: true}` vuelve a mandar todo cuando la conversación del proveedor es nueva (por ejemplo, el usuario abrió otro chat en el sitio o TASK-022 hace un traspaso).

### Memoria

- `"memory"` es opcional en el bloque final: el texto completo y actualizado de la memoria del proyecto (hasta 16 KiB). Si falta, la memoria no cambia. En `tool_calls` es un error de contrato.
- Se guarda **en la misma transacción que el paso final**, con `store.Tx.SetMemory` sobre la revisión que vio el ciclo (`runs.memory_base_rev`, fijada al crear la ejecución). Si el usuario la editó durante el ciclo (`ErrMemoryChanged`), no se pisa: la propuesta queda en `runs.memory_proposal` (`api.Run.MemoryProposal`) y el panel ofrece aceptarla con `projects.set_memory` sobre la revisión actual.
  - Por qué no reintentar sobre la revisión nueva: la IA no vio la edición del usuario; reintentar la borraría en silencio, que es justo lo que la revisión existe para evitar (ADR-0017).
- **Entrega**: el primer ciclo de un chat lleva la memoria. Los siguientes la llevan solo si cambió desde la que el chat vio (la que entregó o guardó el último ciclo). `with_summary` añade las tareas anteriores del proyecto en el primer ciclo.

### Gastar pocos mensajes

- Hasta **16 llamadas por mensaje** (antes 8).
- Herramientas que hacen más por llamada: `read_files {paths}` (hasta 10 archivos, 96 KiB), `list_dir {depth, glob}` (árbol hasta 6 niveles o solo archivos que coinciden), `search_files {context}` (líneas alrededor de cada coincidencia: buscar y leer a la vez).
- **Límite de pasos por ciclo: 100 por defecto**, configurable por ciclo con `runs.start {max_steps}` (hasta 500).

### Tope de tamaño por mensaje

- Cada ejecución en un chat web tiene `max_message_bytes`: 24000 para ChatGPT y DeepSeek, 16000 para Gemini (contexto pequeño). Ningún sitio publica su tope: son valores conservadores. Modelos locales y simulados: sin tope.
- Si los resultados no caben, el motor recorta las salidas más largas por igual (las cortas quedan enteras) y a cada recorte le añade un aviso: `[cut to fit the chat: showing bytes 0-N of M; read the rest with read_output {"action_id":"…","offset":N}]`. **`read_output`** devuelve el resto del resultado ya guardado (no repite la herramienta), en partes que caben en un mensaje.
  - Por qué una herramienta y no un tipo de turno "continúa": el desplazamiento va explícito en los argumentos, así que el texto pendiente se puede rehacer en cualquier momento (con otro tope) sin perder la cuenta, la IA puede pedir el resto junto con otras llamadas en el mismo mensaje, y puede no pedirlo si no lo necesita.
- **Rechazo por largo**: si el sitio rechaza un mensaje, la extensión lo detecta por adaptador (aviso de error tras el último mensaje con "too long" / "demasiado largo") y llama `runs.message_too_long {run_id, step}`. El motor baja el tope a la mitad del menor entre el tope y el texto rechazado (mínimo 4000 bytes), vuelve a armar el texto y la extensión lo escribe otra vez. El primer mensaje de un ciclo no se puede partir: `runs.start` rechaza un mensaje del usuario más contexto que no quepa, y `runs.message_too_long` responde `wrong_state`.
- El texto exacto del error de ChatGPT no está confirmado. Se verifica en el sitio real (TASK-025); si difiere, se ajusta `TOO_LONG` en `extension/agent-helper/content/adapters.js`.

### MCP

- Si el motor ofrece herramientas `mcp_*` (TASK-023), el prompt añade una línea: hay herramientas externas, consúltalas con `mcp_list` antes de decir que algo no se puede. No se listan los servidores en el prompt.

### Versión

- `ipc.ProtocolVersion` pasa a **2**: cambian el contrato de turnos (`memory`), los mensajes (marcas) y la API (`runs.message_too_long`, campos nuevos). Extensión, host de prueba y kit hablan 2; un motor o una extensión viejos responden `protocol_mismatch` con el mensaje de actualizar el que está atrás.
- Esquema 5: `runs.intro`, `max_message_bytes`, `memory_base_rev`, `memory_saved_rev`, `memory_proposal`. `intro` y `memory_base_rev` quedan fijados por el trigger `runs_pinned`; `max_message_bytes` puede bajar.

## Alternativas

- **Partir el resultado en mensajes seguidos con un turno "continúa"**: la IA recibe todo sin decidir, pero gasta un mensaje por parte aunque no lo necesite y la numeración de partes se rompe si el tope cambia a mitad.
- **Marca también en la respuesta de la IA** (pedirle que copie el id): más reconocible, pero los modelos copian mal identificadores largos y cada error de copia costaría un mensaje de corrección.
- **Memoria por partes (añadir/borrar líneas)**: menos texto en el bloque final, pero más reglas que la IA puede aplicar mal. Se reemplaza entera; el tope de 16 KiB la mantiene corta.
- **Subir archivos nativos del sitio en vez de pegar texto**: descartado como canal principal por la investigación de límites (ChatGPT gratis: ~3 subidas al día).

## Consecuencias

- La extensión actual (panel en la página) funciona con v2 sin cambios de flujo: el texto pendiente trae la marca y el rechazo por largo se maneja solo (E2E). Mostrar la memoria propuesta, pasar `fresh_conversation` y reconstruir el chat por las marcas queda para el panel lateral (TASK-020).
- Los topes por sitio y el texto del error son provisionales hasta medirlos en los sitios reales (TASK-025).
- Una ejecución muy larga sigue gastando un mensaje por paso: el traspaso a una conversación nueva cuando el chat crece es TASK-022.

## Protocolo v3: bloques (TASK-049, 2026-12-05)

### Contexto

En la beta (ADR-0039), cerrar una tarea con una respuesta larga dentro de `{"type":"final","text":"…"}` falló tres pasos seguidos en Gemini (comillas y saltos de línea sin escapar), y ChatGPT gratis mandó dos objetos JSON en una respuesta. Cada error de formato cuesta un mensaje del cupo del chat. Escribir un archivo entero como cadena JSON tiene el mismo problema.

### Decisión

- **JSON solo para las llamadas**: un bloque ` ```json ` con `{"type":"tool_calls","calls":[…]}`, como en v2.
- **Textos largos en bloques**: entre dos líneas de cuatro tildes, con la etiqueta en la primera línea de dentro. Nada se escapa y las cercas ` ``` ` de dentro no cierran el bloque (son otro carácter):
  - `@final`: la respuesta final en Markdown. Cierra el ciclo.
  - `@memory`: la memoria del proyecto, opcional, solo con la respuesta final. Vacío = sin cambios.
  - `@<nombre>` (p. ej. `@b1`): un texto que una llamada usa con `"<campo>_block":"<nombre>"`. En apply_patch: `content_block`, `old_text_block`, `new_text_block` (también dentro de `edits`). El motor cambia el campo por el texto antes de validar los argumentos. El texto de `content` conserva el salto de línea final (un archivo de texto termina en uno); el de los demás campos no, para que un bloque y una cadena JSON en la misma edición se comporten igual.
  - `@notes`: las notas de traspaso (ADR-0026), en vez de `{"type":"notes",…}`.
- **La etiqueta va dentro del bloque, no en la cerca.** Es lo que sobrevive en todos los chats: un sitio puede mostrar el bloque sin conservar su lenguaje. La cerca con etiqueta (`~~~~final`) también se acepta para final, memory y notes, como llega cuando el texto es el que escribió el modelo (adaptador manual, modelos locales).
- **Lector tolerante** (`protocol.ParseText`), sin gastar un mensaje:
  - Varios objetos `tool_calls` se unen en orden (con el máximo de 16 llamadas en total).
  - Reparaciones de JSON sin ambigüedad: saltos de línea y tabuladores sin escapar dentro de una cadena, una barra invertida que no forma un escape (`C:\Users`, `\d`) y la coma antes de `}` o `]`. Las comillas sin escapar no se reparan.
  - Texto alrededor de los bloques se ignora. Una cerca ` ```json ` sin cerrar con el objeto completo vale.
  - Una respuesta con llamadas y además una respuesta final cuenta como llamadas: la final llega después, con los resultados a la vista.
  - Un bloque `@final` sin cerrar al final de la respuesta vale (es texto para la persona). Desde el 2026-12-06 (TASK-058, prueba real en ChatGPT gratis) también vale `@final` como línea suelta, sin ninguna cerca, y lo mismo `@memory`: ChatGPT mostró la respuesta final como texto normal y la extensión no vio las tildes; el motor rechazó once respuestas finales correctas seguidas. Los bloques con nombre de `apply_patch` siguen necesitando sus cercas. Siguen siendo error: un objeto JSON cortado y un bloque con nombre sin cerrar que una llamada usa (sería escribir un archivo a medias). Nada se ejecuta.
  - Dentro de un bloque con etiqueta, una cerca del mismo carácter con lenguaje (` ```python `) abre uno anidado: una respuesta escrita con ` ``` ` por fuera y por dentro no se corta en la primera cerca de dentro.
  - Los bloques con etiqueta se separan antes de buscar JSON: un JSON de ejemplo dentro de la respuesta final o de un archivo nunca se toma por una llamada.
- **Recordatorio de memoria más barato**: tras el recordatorio de ADR-0026 basta responder con el bloque `@memory`; la respuesta final que ya llegó se conserva. Repetirla entera también vale.
- **v2 se sigue aceptando**: el objeto `final`, las notas en JSON y las marcas `[agent-helper:2 …]` de conversaciones ya empezadas.
- **Marcas `[agent-helper:3 run=… step=…]`** y `ipc.ProtocolVersion` **3**: una extensión anterior no reconoce las marcas `:3` ni conserva los bloques al leer la página, así que un motor y una extensión de versiones distintas responden `protocol_mismatch`. TASK-050 y TASK-051 completan el protocolo v3 sin otro cambio de versión salvo que cambie la API.
- **Extensión** (0.23.0): `messageText` vuelve a escribir cada bloque de código de la página entre tildes, más que cualquier fila de tildes de dentro, con su texto exacto; la limpieza de la prosa ya no junta las líneas vacías seguidas del código (un archivo con dos líneas vacías llegaba cambiado). El sitio de pruebas reconoce cercas de ` y ~ de cualquier largo, como CommonMark.
- **Costo**: el primer mensaje de cada conversación pasa de 8110 a 8884 bytes (+774, ~190 tokens): el contrato con un ejemplo de bloque con nombre y uno de respuesta final con memoria.

### Alternativas

- **La etiqueta en la cerca (`~~~~final`) como única forma**: más corto, pero depende de que cada sitio conserve el lenguaje del bloque en la página, y eso no se puede garantizar.
- **Cuatro acentos graves (` ```` `) en vez de tildes**: más conocido por los modelos, pero si el modelo escribe tres por costumbre, la primera cerca de dentro cierra el bloque. Con tildes no pasa nunca. El lector acepta los dos; la elección se confirma en los sitios reales (Juan Diego, `docs/validacion/protocolo-v3-sitios.md`).
- **Ejecutar los fragmentos de una respuesta cortada que estén completos**: más avance por mensaje, pero una respuesta cortada no dice qué más quería hacer la IA. Se mantiene: los fragmentos nunca se ejecutan.
- **Reparar comillas sin escapar**: no se sabe dónde acaba la cadena; una reparación equivocada ejecutaría otra cosa.

## Protocolo v3: tarjeta, recuperación y presupuestos (TASK-050, 2026-12-06)

### Contexto

En la beta (ADR-0039), ChatGPT gratis acabó respondiendo en prosa que no tenía herramientas. Las instrucciones iban una vez por conversación y los mensajes siguientes solo cerraban con una línea de formato: cuando el chat olvida el principio de la conversación o pasa a un modelo menor, nada le recuerda que trabaja con herramientas. Además todos los sitios recibían los mismos topes de lectura, aunque el contexto de Gemini gratis es una fracción del de un plan de pago.

### Decisión

- **Tarjeta del protocolo** (`run.ProtocolCard`, 576 bytes con las 15 herramientas): cierra cada mensaje del motor después del primero de la conversación (resultados, correcciones, recordatorio de memoria y el primero de un ciclo con intro corta). Dice el formato de las dos respuestas, nombra todas las herramientas y que `help` da sus argumentos. Sustituye a la línea de cierre y a `WebCycleReminder`; un ciclo en la misma conversación empieza con `WebCycleIntro` ("New cycle in this conversation: same protocol, same tools.") y la tarjeta. No la llevan el primer mensaje de una conversación ni un traspaso (llevan las instrucciones completas) ni la petición de notas (pide otro formato).
- **`help`**: herramienta de lectura, sin efectos, registrada por el runner como `read_output`. Sin argumentos lista cada herramienta con su firma y su primera frase; con `tool`, su descripción completa y cada argumento (también los de objetos anidados). El primer mensaje sigue llevando el catálogo completo.
- **Recuperación**: si la respuesta a un chat web no trae ningún bloque del protocolo (`no_json`) o pide una herramienta que no existe (`unknown_tool`), la corrección lleva las instrucciones completas (`run.RecoveryFeedback`, empieza con "Your last reply did not follow the agent-helper protocol"), **una vez por conversación del proveedor**: la ejecución desde su último traspaso y, si empezó con intro corta, las ejecuciones anteriores del chat que siguieron en esa conversación (como la guarda de ADR-0029). Las demás correcciones son las cortas de siempre. Los modelos que no son chats web no la reciben.
- **Si vuelve a fallar**: `api.Run.format_errors_in_row` (respuestas seguidas sin protocolo, en `awaiting_reply`). Desde 2, la extensión no envía la corrección sola en ningún modo de envío: el panel dice "La IA no siguió el formato del protocolo dos veces seguidas" y ofrece enviar la corrección, seguir en una conversación nueva (traspaso `user`, con las instrucciones completas) o en otro chat (TASK-040). A la tercera seguida, el motor pausa como antes (`MaxContractRetries`).
- **Presupuesto por sitio y plan** (`service.SiteBudget`): tamaño de conversación, líneas por lectura, coincidencias por búsqueda y bytes por resultado. Van en los límites de la ejecución (`run.Limits`: `max_read_lines`, `max_search_results`, `max_tool_output_bytes`, JSON ya guardado con la ejecución, sin cambio de esquema) y llegan a las herramientas en el contexto (`tools.Budget`): solo bajan los topes de cada herramienta. Valores provisionales hasta medirlos con el banco (TASK-048); los de pago y DeepSeek son los topes propios de las herramientas:

  | Sitio y plan | Conversación | Líneas | Coincidencias | Bytes por resultado |
  |---|---|---|---|---|
  | ChatGPT gratis | 64000 | 250 | 30 | 20 KiB |
  | ChatGPT de pago | 128000 | 400 | 50 (hasta 100) | 96 KiB |
  | Gemini gratis | 64000 | 200 | 25 | 14 KiB |
  | Gemini de pago | 320000 | 400 | 50 (hasta 100) | 96 KiB |
  | DeepSeek | 160000 | 400 | 50 (hasta 100) | 96 KiB |

  En los planes gratis, un resultado cabe en un mensaje (24000 y 16000 bytes) con el texto del motor: leer más no sirve (se recortaría para el chat y la IA gastaría otro mensaje en `read_output`) y llena antes la conversación.
- **Cupo de mensajes** (retirado por ADR-0042: el producto no supone cupos; reacciona al aviso de la página): `runs.start {messages_left}` (la extensión lo estima con `SITE_QUOTA`; hoy solo ChatGPT gratis, 10 cada 5 h) va en los límites. Cada mensaje dice a la IA cuántos quedan después de él ("About N more messages are left in this chat's usage window: group calls and finish before they run out"; con 1, cerrar en la respuesta siguiente; con 0, cerrar ya). Deja de decirse si la tarea pasa a otro sitio a mitad del ciclo.
- **Aviso antes de empezar** (retirado por ADR-0042): si la tarea parece mayor que el cupo que queda (mediana de mensajes de las últimas cinco tareas terminadas del chat, 6 sin historial), Enviar pregunta primero y ofrece "Empezar aquí igualmente" o "Empezar en Gemini/DeepSeek": el motor empieza el ciclo para ese sitio (`runs.start {provider}`) y una pestaña suya se queda con la tarea, como al seguir en otro chat.
- **Quién es la IA**: las instrucciones ya no dicen "coding agent": un asistente que trabaja en el equipo del usuario (documentos, hojas de cálculo, archivos, programas, servicios conectados y también código), responde en el idioma del usuario y escribe la respuesta final para alguien que no vio los pasos.
- **Rechazos**: una acción rechazada por el usuario no se repite ni en una variante (otra vía clara o preguntar en la respuesta final); una llamada fallida (`status "error"`) se corrige y se repite. Los textos de rechazo del motor dicen lo mismo.
- **Sin cambio de versión**: `ipc.ProtocolVersion` sigue en 3. `messages_left` y `format_errors_in_row` son campos opcionales; extensión 0.24.0.
- **Costo**: el primer mensaje pasa de 8884 a 9581 bytes (+697: quién es la IA, la regla de rechazos, la línea de la tarjeta y `help`). Cada mensaje siguiente, +465 bytes (la tarjeta, 576, en lugar de la línea de cierre, 111). La recuperación cuesta las instrucciones completas (~9,5 KB) una vez, en vez de un mensaje perdido.

### Alternativas

- **Instrucciones completas en cada mensaje**: ~9,5 KB por mensaje en un contexto de 64 KB (descartada en ADR-0039).
- **Tarjeta solo cada N mensajes**: más barata, pero el olvido llega cuando llega; la tarjeta corta en todos es predecible y fácil de medir.
- **Reenviar las instrucciones en cada error de formato**: un error de comillas no es haber olvidado el protocolo; costaría ~9,5 KB por descuido.
- **Pausar tras la segunda pérdida**: obliga a reanudar a mano para poder elegir; quedarse esperando con la corrección lista deja elegir en un clic y no gasta mensajes.
- **Leer el aviso de "modelo menor" de cada sitio**: el motor no sabe qué modelo responde; un adaptador podría leer el aviso como lee el de límite. Va aparte: hay que observarlo en cada sitio real y la recuperación ya cubre la consecuencia.
- **Topes de lectura por proveedor también al cambiar de sitio a mitad del ciclo**: los límites se fijan al crear la ejecución; al pasar a otro sitio se ajusta el tamaño de conversación y el de mensaje, no los de lectura (límite conocido, menor).

## Protocolo v3: estado explícito y herramientas unificadas (TASK-051, 2026-12-06)

### Contexto

En la beta (ADR-0039) fallaron llamadas por estado implícito: un comando buscó `fixture/fixture` porque la terminal seguía en la carpeta donde había terminado el comando anterior y las herramientas de archivos parten de la raíz del proyecto; y `status: ok` llegaba con código de salida 1 o con el tiempo agotado, escrito solo dentro del texto. Además había tres formas de leer más (`read_file` con `start_line`, `read_output` y `read_command_output`), cada una con su aviso dentro del texto cortado.

### Decisión

- **Terminal sin estado**: cada `run_command` empieza en la carpeta del proyecto, o en su `cwd` (relativa a la carpeta del proyecto, absoluta o `~/…`). Un `cd` no pasa al comando siguiente. Se retiran el `trap` que guardaba la carpeta final, `Plan.EndDir` y la línea del traspaso que anunciaba la carpeta de la terminal; `api.Command.end_dir` desaparece y entra `duration_ms`.
- **Resultado estructurado** de un comando: `exit_code` (-1 si lo mató una señal; ausente si venció o se detuvo), `timed_out`, `duration_ms`, `cwd` (como la ve la IA) y `output_id` son campos del resultado, antes de `output`. `status` describe la llamada: `ok` (el comando corrió, aunque saliera con error o vencido), `error` (no se pudo correr) o `denied`. El texto es solo la salida (primeras y últimas líneas, con "[lines A-B of N omitted]" donde faltan); ya no repite el comando ni la carpeta.
- **Recorte en su campo**: el aviso de que un resultado se cortó va en `more`, que son los argumentos de `read_more`: `{id, offset}` (resultado recortado para caber en el mensaje del chat), `{id, start_line}` (líneas omitidas de la salida guardada de un comando) o `{path, start_line}` (un archivo que se leyó hasta su tope). Nunca dentro del texto cortado. En `read_files`, la cabecera de cada archivo dice además "more from start_line N" (puede haber varios archivos a medias; `more` lleva el primero). Leer por partes un resultado recortado devuelve en la última parte el `more` del resultado original.
- **`read_more`** reemplaza a `read_output` y `read_command_output`: con un `id` de salida de comando (`c<fecha>-<hora>-<hex>`) lee por líneas; con otro `id`, el resultado guardado de esa acción por bytes; con `path`, sigue el archivo con `read_files`. Lo registra el runner, como `help`.
- **`read_files {files:[{path, start_line?, end_line?}]}`** es la única herramienta de lectura de archivos, con un intervalo por archivo (hasta 10 por llamada). `paths` deja de existir.
- **Alias ocultos**: `read_file`, `read_output` y `read_command_output` se siguen aceptando y ejecutando, pero no salen en las instrucciones, la tarjeta, `help` ni la lista de un error de herramienta desconocida (`tools.Definition.Hidden`). La clase de permiso y los efectos de una herramienta se buscan con `Registry.Get`, que también ve las ocultas.
- **Rechazo con motivo**: en la tarjeta de aprobación, el primer clic en "Rechazar" muestra una línea opcional ("Motivo para la IA (opcional)") y el segundo clic (o Enter) rechaza. `runs.decide {reason}` (hasta 500 caracteres, en una línea; se ignora al aprobar) llega a la IA en el resultado (`status: "denied"`, `reason`). Las instrucciones dicen que siga el motivo al buscar otra vía. El panel muestra el motivo en los pasos.
- **Sin cambio de versión**: `ipc.ProtocolVersion` sigue en 3 (TASK-049 a 051 forman la misma versión, para que un chat abierto cambie de instrucciones una sola vez). Extensión 0.25.0.
- **Costo**: el primer mensaje pasa de 9581 a 9591 bytes (+10). La tarjeta baja de 576 a ~542 bytes (13 herramientas en lugar de 15). Un resultado de comando ya no repite el comando: sus campos (~80 bytes) ocupan menos que la cabecera de texto que reemplazan (~90 bytes más el comando).

### Alternativas

- **Mantener la carpeta de la terminal y anunciarla en cada resultado**: el error de la beta vino de que la IA no lo tuvo en cuenta; sin estado no hay nada que recordar, y `cwd` cubre trabajar en una subcarpeta.
- **`status: error` para un código de salida distinto de 0**: mezclaría "la llamada falló" (corregir los argumentos) con "el programa falló" (leer su salida); la regla de rechazos y correcciones depende de esa diferencia.
- **Un `more` por archivo en `read_files`**: una lista complicaría el contrato para un caso raro; la cabecera de cada archivo ya dice desde dónde seguir.
- **Quitar los alias de golpe**: un chat que guardó en su contexto las instrucciones de TASK-049 o 050 gastaría un mensaje en un error; aceptarlos ocultos no cuesta bytes.

## Protocolo v3: carpetas grandes (TASK-052, 2026-12-06)

### Contexto

En la beta (ADR-0039) `list_dir` topó en 500 entradas y las búsquedas entraron en carpetas de artefactos (`node_modules`, `dist`, entornos de Python). Orientarse en una carpeta con miles de archivos costaba varios mensajes del cupo del chat, y la IA no sabía si había archivos de instrucciones del proyecto (`AGENTS.md`, `README`) hasta que listaba.

### Decisión

- **Ignorados por defecto** en `list_dir`, `search_files`, `find_files` y el mapa: `.git`, `node_modules`, `dist`, `build`, `out`, `target`, `.next`, `.nuxt`, `.venv`, `venv`, `__pycache__`, `.cache`, `coverage`, `.gradle`, `Pods` y `DerivedData`, por nombre de carpeta a cualquier profundidad y sin distinguir mayúsculas (`workspace.DefaultSkipDirs`). Si la raíz es un repositorio (tiene `.git`), también lo que diga su `.gitignore` (comentarios, `!`, `/` final y anclado, `*`, `?`, `[...]`, `**`; sin distinguir mayúsculas, como git en macOS y Windows). Solo el `.gitignore` de la raíz: los de subcarpetas y `.git/info/exclude` no cuentan.
- **`include_ignored: true`** los vuelve a incluir en las tres herramientas. `.git` nunca se recorre (ni con `include_ignored`); en un `list_dir` de un nivel con `include_ignored` sí aparece. Pedir una carpeta ignorada por su ruta la lista o la busca.
- **El resultado lo dice**: una línea `[skipped N ignored folders (node_modules, dist, …) and M files in .gitignore; include_ignored: true to …]`. Lo ignorado no ocupa líneas en el listado.
- **`find_files {pattern, path?, include_ignored?}`**: busca archivos y carpetas por nombre a cualquier profundidad (sin el tope de 6 niveles de `list_dir`). Sin `/` el patrón se compara con el nombre; con `/`, con la ruta desde la carpeta buscada, y `**` cruza carpetas. Devuelve una ruta por línea con el tamaño. Topes: 200 rutas, 20 000 carpetas, 10 s y el tope de salida del sitio.
- **Mapa de la carpeta** en el primer mensaje de cada conversación del proveedor (ciclo con instrucciones completas, conversación nueva pedida y traspaso), después del pedido y antes del contexto del proyecto: qué tipo de carpeta parece (repositorio de git, documentos si al menos el 70 % de los archivos son documentos, imágenes o medios, o mixta), un árbol de dos niveles con el número de archivos y carpetas debajo de cada una, los archivos de la raíz y los archivos de instrucciones presentes (`AGENTS.md`, `CLAUDE.md`, `README*`, `.cursorrules`) con la indicación de leerlos antes de cambiar nada. Cabe en 1500 bytes: el árbol se achica (menos subcarpetas, carpetas y archivos nombrados) hasta caber. Es genérico: no interpreta ningún lenguaje (ADR-0021). Una carpeta vacía, o con solo ignorados, no añade nada. Si el mapa no cabe con el pedido en el tope del chat, no va.
- **Carpeta personal**: si el proyecto es la carpeta personal, el mapa solo nombra sus carpetas de primer nivel, sin entrar: en macOS, leer Documentos, Escritorio o Descargas abre un aviso de permisos a nombre de `agentd`, y eso no debe pasar antes de que la IA lo pida.
- **Caché por proyecto** en memoria del motor (`service.folderMaps`): el mapa se rehace cuando cambia la huella de la carpeta (fecha de cambio de la raíz y de sus carpetas de primer nivel) o pasa un día. Recorrido acotado a 1,5 s y 200 000 entradas; pasado eso, los conteos llevan `+`. Medido: 20 000 archivos en ~0,4 s.
- **`runs.get` `with_summary`** pasa a decir si el contexto trae trabajo anterior (memoria o tareas), no solo si hay contexto: el mapa no es un resumen.
- **Costo**: el primer mensaje pasa de 9848 a 10408 bytes (+560) en la carpeta de la prueba, de un archivo: `find_files` ~250, `include_ignored` y la nota de ignorados ~150, el mapa ~120 y una pista en las instrucciones. En una carpeta grande el mapa suma hasta 1,5 KB más. La tarjeta pasa a 554 bytes (14 herramientas). Sin cambio de versión: `ipc.ProtocolVersion` sigue en 3 y la API no cambia.

### Alternativas

- **Listar las carpetas ignoradas con una marca** (`node_modules/ [ignored]`): una línea por carpeta en cada nivel de un árbol; la línea de resumen dice lo mismo y nombra las primeras.
- **Guardar el mapa en la base**: exigía migración y pasar el campo por exportar e importar (ADR-0038) para algo que se rehace en menos de medio segundo; la caché en memoria basta y el texto que vio la IA queda guardado en el contexto de la ejecución.
- **Respetar todos los `.gitignore` y `.git/info/exclude`**: más lecturas y reglas por carpeta para un caso que el de la raíz casi siempre cubre; queda para cuando el banco lo pida.
- **Índice de símbolos o resumen del contenido**: fuera de alcance (ADR-0039, decisión 8) y contrario a no interpretar lenguajes (ADR-0021).

