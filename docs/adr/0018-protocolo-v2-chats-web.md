# ADR-0018: Protocolo v2 para chats web

- Fecha: 2026-12-01
- Estado: Aceptada (TASK-019). Detalla la parte "Protocolo y límites" de ADR-0016. ADR-0026 la actualiza: la memoria se exige cuando el ciclo cambió algo (con formato y recordatorio), `"memory": ""` ya no la borra y hay `project_history`.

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
