# TASK-050: Protocolo v3, instrucciones presentes en toda la conversación y presupuestos por plan

- Estado: Hecha (2026-12-06; tarea 8 del banco en ChatGPT gratis real: Juan Diego)
- Fase: F3-P
- Depende de: TASK-049
- Modelo sugerido: Opus, esfuerzo alto

## Objetivo

Que la IA no pierda el protocolo a mitad de una tarea. En la beta, ChatGPT gratis acabó respondiendo en prosa que no tenía herramientas: las instrucciones van una sola vez por conversación y, cuando el chat olvida el principio o cambia de modelo, ya no hay nada que se las recuerde. ADR-0039 (cambia ADR-0018).

## Alcance

- **Tarjeta del protocolo** en cada mensaje del motor (resultados, correcciones, recordatorios): formato de respuesta y nombres de las herramientas, en menos de 600 bytes. Sustituye a `WebCycleReminder`.
- **Catálogo bajo demanda**: herramienta `help` (sin argumentos: todas las herramientas con su firma; con `tool`: su descripción completa). El primer mensaje de una conversación sigue llevando el catálogo completo.
- **Recuperación**: si la respuesta no trae ningún bloque del protocolo o pide una herramienta inexistente, el mensaje siguiente lleva las instrucciones completas en vez de la corrección genérica, una vez por conversación. Si vuelve a fallar, el panel ofrece seguir en una conversación nueva o en otro chat (ya existe) y dice por qué.
- **Presupuestos por sitio y plan**, con los números de TASK-048:
  - Tope de conversación y tamaño de lectura (`MaxReadLines`, resultados de búsqueda, recorte de salidas) según el contexto estimado del sitio y el plan, no un valor único.
  - Presupuesto de mensajes dicho a la IA al abrir el ciclo cuando el sitio tiene cupo conocido ("quedan unos N mensajes en este chat: agrupa llamadas y cierra antes de agotarlos").
  - El panel avisa antes de empezar si la tarea parece mayor que el cupo que queda, con la opción de empezar en otro chat.
- **Quién es la IA**: las instrucciones dejan de decir "coding agent". Es un asistente que trabaja en el equipo del usuario (documentos, archivos, programas, servicios conectados y también código), responde en el idioma del usuario y escribe la respuesta final para alguien que no vio los pasos.
- **Rechazos**: la regla distingue acción rechazada por el usuario (pedir dirección u otra vía, no repetir) de acción fallida por argumentos (corregir y repetir).

## Criterios de aceptación

- [x] Prueba del runner: tras N mensajes, cada texto del motor trae la tarjeta; una respuesta en prosa provoca el reenvío completo una vez y no dos.
- [x] Prueba del servicio: dos sitios con planes distintos reciben topes de lectura y de conversación distintos.
- [x] E2E (`E2E_ONLY=recover`): el guion responde "no tengo herramientas" a mitad de tarea, recibe las instrucciones y termina.
- [ ] Banco de TASK-048 en ChatGPT gratis: la tarea 8 (larga, con cambio de conversación) termina, o queda documentado con métricas que el límite es el cupo y no el protocolo (Juan Diego).

## Evidencia

Hecho (ADR-0018, sección "Protocolo v3: tarjeta, recuperación y presupuestos"; extensión 0.24.0; sin migración ni cambio de `ipc.ProtocolVersion`):

- **Tarjeta** (`run.ProtocolCard`): cada mensaje del motor después del primero de la conversación termina con el formato de respuesta, los nombres de las herramientas y cómo pedir `help`. 576 bytes con 15 herramientas (465 más que la línea de cierre de antes). Sustituye a `WebCycleReminder`; un ciclo nuevo en la misma conversación abre con una línea corta y la tarjeta.
- **`help`**: sin argumentos, cada herramienta con su firma y su primera frase; con `tool`, la descripción y los argumentos (también los anidados). El primer mensaje sigue llevando el catálogo completo.
- **Recuperación** (`run/recover.go`): una respuesta sin bloque del protocolo (`no_json`) o con una herramienta inexistente (`unknown_tool`) recibe las instrucciones completas una vez por conversación del proveedor, contando los ciclos anteriores que siguieron en ella. La segunda vez, la corrección corta. Con dos errores seguidos (`api.Run.format_errors_in_row`) la extensión deja de enviar sola en cualquier modo y el panel dice por qué y ofrece enviar la corrección, una conversación nueva u otro chat. Los modelos locales no la reciben.
- **Presupuestos por sitio y plan** (`service.SiteBudget`, en `run.Limits`): ChatGPT gratis 64 KB de conversación, 250 líneas por lectura, 30 resultados de búsqueda y 20 KB por salida; Gemini gratis 64 KB, 200, 25 y 14 KB; los planes de pago y DeepSeek, sin topes de lectura propios. Llegan a `read_file`, `read_files`, documentos y `search_files` por el contexto (`tools.Budget`).
- **Cupo de mensajes**: la extensión manda los mensajes que le quedan al sitio (`messages_left`) y cada mensaje del motor dice cuántos quedan ("About N more messages are left…", y al llegar a 1 o 0, que cierre). No se dice si la tarea pasó a otro sitio a mitad de ciclo.
- **Aviso de cupo en el panel**: si la tarea parece mayor que el cupo que queda (mediana de mensajes de las últimas tareas del chat, 6 sin historial), el panel avisa antes de empezar y ofrece "Empezar aquí igualmente" o "Empezar en Gemini/DeepSeek".
- **Quién es la IA y rechazos**: las instrucciones (web y nativas) dicen que es un asistente en el equipo del usuario (documentos, hojas de cálculo, archivos, programas, servicios conectados y código), que responde en el idioma del usuario y escribe la respuesta final para quien no vio los pasos. Un rechazo del usuario: no repetir la acción ni una variante, otra vía o preguntar; un error de argumentos: corregir y repetir. Los textos de rechazo del motor dicen lo mismo.
- Primer mensaje: 9581 bytes (TASK-049: 8884, +697). `TestFirstMessageSize` actualizado.
- Costo de la tarjeta en el banco simulado (`E2E_ONLY=bench`, ChatGPT gratis): 31 mensajes en 10 conversaciones, 259,1 KB enviados; 21 tarjetas = 11,8 KB, **4,6 %** (< 5 %, no se recorta). Falta confirmarlo con chats reales.

Comandos y resultados (2026-12-06):

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo en verde, sin archivos sin formato.
- `go test -race ./internal/run/ -run 'Card|Recovery|Help|MessagesLeft|ReadBudget'`: tarjeta en cada mensaje tras varios pasos, prosa → instrucciones completas una vez y no dos (también entre ciclos de la misma conversación y de nuevo tras un traspaso), `help`, cupo en cada mensaje, topes que llegan a las herramientas. Una mutación que quita la comprobación de "ya usada" hace fallar la prueba.
- `go test -race ./internal/service/ -run 'SiteBudgets|ReadBudgetAndMessages|FirstMessageSize'`: ChatGPT y Gemini, gratis y de pago, reciben topes de conversación y lectura distintos; `read_file` corta en la línea 250 por el socket y el mensaje dice cuántos mensajes quedan.
- `cd desktop && go test -race .` y `pnpm exec tsc --noEmit` (bindings regenerados): en verde.
- `E2E_ONLY=recover node scripts/extension-e2e.mjs`: la IA responde "no tengo herramientas" a mitad de tarea, recibe las instrucciones y termina; dos respuestas en prosa seguidas detienen el envío automático, el panel lo explica y la tarea sigue en una conversación nueva; con un mensaje de cupo, el panel avisa y la tarea empieza en Gemini. Capturas 34 a 36 revisadas.
- Batería E2E completa (`caffeinate -i node scripts/extension-e2e.mjs`): 1090 comprobaciones en verde. Se ajustaron dos escenarios: `panelSends` borra el contador de uso (los anteriores gastaban el cupo de ChatGPT gratis y aparecía el aviso nuevo) y el escenario "largo" sube su tope simulado de 9000 a 12000 caracteres (el primer mensaje ya mide 9,6 KB; los sitios reales admiten 16 000 a 24 000).

## Notas

- La tarjeta gasta contexto en cada mensaje: medir su costo total en el banco y recortarla si pasa del 5 % de los bytes enviados.
- El motor no puede saber qué modelo responde. Si un sitio muestra que pasó a un modelo menor, el adaptador puede leer ese aviso (como hace con el de límite) y el panel decirlo: valorar aquí si entra o va aparte. **Decisión**: va aparte. Necesita leer el aviso de cada sitio real (Juan Diego) y no cambia el protocolo; la recuperación ya cubre lo que se ve en el chat cuando un modelo menor pierde el formato.
- Límite conocido: si la tarea pasa a otro sitio a mitad de ciclo (TASK-040), los topes de lectura siguen siendo los del sitio donde empezó hasta el ciclo siguiente; el cupo de mensajes deja de decirse.
- El cupo es una estimación de la extensión (TASK-040), no un dato del sitio: la IA lo recibe como "about".
