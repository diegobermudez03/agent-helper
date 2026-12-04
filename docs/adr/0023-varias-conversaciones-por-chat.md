# ADR-0023: Varias conversaciones del proveedor por chat lógico

- Fecha: 2026-12-02
- Estado: Aceptada (TASK-022). Detalla "Varias sesiones por chat lógico" de ADR-0016 sobre el protocolo v2 (ADR-0018) y el panel lateral (ADR-0019). ADR-0026 la actualiza: el traspaso por tamaño lleva notas que la IA escribe antes, en la conversación que se cierra (un mensaje más), y el tope depende del plan del usuario. ADR-0034 la amplía: un traspaso puede seguir la tarea en otro sitio (motivo `switch`), y el chat cambia de proveedor cuando ese sitio responde.

## Contexto

Un ciclo largo en un chat web acumula mensajes en la misma conversación del proveedor. En los planes gratuitos el contexto es corto (Gemini gratis: ~32k tokens; ChatGPT gratis no publica el suyo): cuando se llena, el sitio olvida el principio (las instrucciones del protocolo y el mensaje del usuario) o rechaza seguir ("You've reached the maximum length for this conversation…"). ADR-0016 pide que la extensión abra entonces una conversación nueva y le pase un traspaso, y que para el usuario siga siendo el mismo chat. Falta decidir quién decide el cambio, qué lleva el traspaso, cómo se registra y cómo se abre la conversación nueva.

## Decisión

### Modelo

- El **chat del motor** (`chats`) es el chat lógico que ve el usuario. Lleva la **conversación actual** del proveedor (`chats.conversation`, desde 1) y su **tamaño** (`chats.conversation_bytes`: texto enviado y recibido en ella).
- El tamaño se suma en `store.SetReply`, en la misma transacción que la respuesta: el texto pendiente más la respuesta. Solo cuenta lo que el chat respondió: un mensaje rechazado o cancelado no suma.
- Una ejecución puede tener un **paso de traspaso** (`runs.handoff_step`, `-1` = ninguno; `runs.handoff_reason`). `Run.NewConversation()` es `handoff_step == step_count`: el texto pendiente de ese paso va a una conversación nueva. Al avanzar el paso deja de valer sin borrar nada, y un rechazo por largo (`runs.message_too_long`) rehace el mismo traspaso más corto.
- El traspaso **existe cuando el chat responde** al texto del traspaso: entonces `SetReply` pasa el chat a la conversación siguiente, reinicia su tamaño con ese intercambio y guarda una fila en `handoffs` (paso, conversación nueva, motivo, tamaño de la anterior). Si el usuario cancela antes, el chat sigue en la conversación de antes.
- Esquema 8. No sube `ipc.ProtocolVersion`: los campos son nuevos y opcionales, y `runs.new_conversation` es un método nuevo. Una extensión vieja con un motor nuevo escribe el traspaso en la conversación de siempre (el texto se entiende solo); una extensión nueva con un motor viejo nunca ve `new_conversation`.

### Cuándo se cambia de conversación

1. **Tamaño (`budget`)**: lo decide el motor. Cada sitio tiene un tope de conversación (`Providers.ConversationBytes`: ChatGPT 64 000, Gemini 64 000, DeepSeek 160 000 bytes; provisionales, se miden en TASK-025). Los modelos locales y simulados no tienen (reciben el historial completo en cada llamada).
   - A mitad de un ciclo, antes de armar el siguiente texto: si el chat pasó de su tope, ese paso es traspaso. Nunca dos traspasos seguidos: con un tope menor que el propio traspaso, cada mensaje abriría otra conversación.
   - Al empezar un ciclo (`runs.start`): si el chat pasó de su tope, el primer mensaje va a una conversación nueva con todo lo de un primer ciclo (instrucciones completas, memoria y tareas anteriores; si no caben con el mensaje, solo la memoria).
2. **Aviso del proveedor (`provider`)**: el adaptador reconoce el aviso de conversación llena (`conversationFull()`, estado de página `conv_full`) y la extensión llama `runs.new_conversation {run_id, step, reason: "provider"}`, antes de escribir el texto o después de enviarlo sin respuesta. El texto exacto de ChatGPT no está confirmado: se reconoce por palabras (inglés y español) y se verifica en TASK-025.
3. **Lo pide el usuario (`user`)**: botón "Seguir en una conversación nueva" en el panel mientras el texto del paso no llegó al chat o el chat dio error. Sirve para lo que no se detecta solo, como que el chat pase a un modelo más pequeño ("mini") al agotar el principal.
   - Por qué no se detecta el cambio a "mini": ningún sitio lo marca de forma estable en la página y cambiar de conversación no devuelve el modelo principal (el límite es de la cuenta). Queda a criterio del usuario.

### Qué lleva el traspaso

El mensaje que abre la conversación nueva a mitad de un ciclo (`model.Request.Handoff`, `run/handoff.go`):

- La marca del paso y las **instrucciones completas** del protocolo, como un primer ciclo.
- Por qué hay una conversación nueva y que la IA no vio la anterior.
- El **mensaje del usuario** que abrió el ciclo.
- El **contexto del proyecto**: la memoria actual y las tareas anteriores (de este y otros chats del proyecto), sin la ejecución en curso (`Config.HandoffContext`, el mismo texto que `projects.summary`).
- **Lo hecho en el ciclo**: una línea por llamada (herramienta, argumentos recortados, resultado), de la más vieja a la más nueva, omitiendo las más viejas si no caben (6 KiB); los archivos cambiados; la carpeta de la terminal.
- Los **resultados nuevos** (o la corrección del contrato), recortados al tope del mensaje como cualquier otro paso (`read_output` lee el resto).
- "Continúa la tarea donde está; no rehagas lo terminado."

El traspaso **reemplaza** al mensaje que tocaba: no gasta un mensaje más del plan.

### Extensión

- Si la ejecución dice `new_conversation`, antes de escribir el texto la extensión abre una conversación nueva del sitio (`newConversationTarget()`: la raíz en ChatGPT; otro `conv` en el sitio de pruebas) con `location.assign` y recuerda en el estado de la pestaña cuál abrió (`handoff {runId, step, key, from, tries}`). Escribe el texto solo en esa conversación y vacía; si no carga en 8 s, lo intenta otra vez (3 veces) y luego acepta una conversación vacía que abra el usuario.
- **Abrir una conversación no es enviar**: se hace en todos los modos. El traspaso se envía según el modo del sitio como cualquier mensaje: en "aprobar y enviar" se aprueba (salvo si es el primer mensaje del ciclo, que escribió el usuario); en automático se envía tras el intervalo.
- Al terminar el ciclo, la pestaña muestra la conversación nueva: sus marcas llevan al mismo chat del motor (ADR-0019), así que el panel sigue mostrando un solo chat. Los pasos del ciclo muestran "Siguió en una conversación nueva del chat (motivo)".

## Alternativas

- **Que la extensión decida por tamaño**: la extensión no ve lo que se mandó desde otra pestaña ni tras una recarga; el motor ya tiene cada texto y cada respuesta.
- **Resumen del ciclo escrito por la IA antes de cambiar**: gasta un mensaje más y depende de que el modelo resuma bien con el contexto ya lleno. El motor tiene el registro exacto de lo hecho.
- **Reenviar todo el historial del ciclo**: no cabe en un mensaje con tope y es justo lo que llenó la conversación.
- **Un chat del motor por conversación del proveedor**: el usuario vería chats partidos y la memoria de lo hecho en el ciclo se perdería entre ejecuciones.
- **Contar tokens**: cada sitio usa su tokenizador y no lo publica; los bytes son una medida estable y el tope ya es conservador.

## Consecuencias

- Los topes de conversación y el aviso de "conversación llena" son provisionales hasta medirlos en los sitios reales (TASK-025). Si ChatGPT gratis tiene un contexto más corto, se baja su tope.
- Cada traspaso deja una conversación más en el historial del sitio del usuario.
- `agentd serve --conversation-bytes N` (o `$AGENTD_CONVERSATION_BYTES`) fija el tope de todos los sitios: solo para desarrollo y pruebas.
- El sitio de pruebas admite `?convmax=<n>` (aviso de conversación llena tras n mensajes) y `?shared_count=1` (el guion sigue entre conversaciones).
- Gemini y DeepSeek (TASK-024) necesitan `conversationFull()` y la dirección de una conversación nueva en sus adaptadores.
