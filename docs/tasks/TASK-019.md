# TASK-019: Protocolo v2 para chats web

- Estado: Hecha (2026-12-01). El criterio 3 (medición en ChatGPT real) pasa a TASK-025.
- Fase: F2
- Depende de: TASK-018
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Protocolo de ciclo de iteración pensado para los límites de los planes gratuitos (ADR-0016, [límites](../research/limites-planes-gratuitos.md)). Decisiones en [ADR-0018](../adr/0018-protocolo-v2-chats-web.md).

## Alcance

- Marcas: inicio de ciclo en el mensaje enviado y bloque final marcado (respuesta al usuario + actualización de memoria del proyecto), reconocibles al volver a una conversación.
- Herramientas que hacen más por llamada: leer varios archivos, buscar y leer, listar con filtro; resultados compactos.
- Tope de tamaño por sitio y partición de resultados grandes; detección del error "mensaje demasiado largo" por adaptador.
- Límite de pasos por ciclo alto y configurable.
- Prompt inicial corto que menciona que hay MCP disponibles y cómo consultarlos (la herramienta llega en TASK-023).

## Criterios de aceptación

- [x] Prueba con modelo simulado: un ciclo con varias herramientas por mensaje termina con respuesta y memoria actualizada en un solo mensaje final.
- [x] Un resultado más grande que el tope se parte y la IA lo recibe completo en pasos.
- [ ] Medición en ChatGPT gratis: mensajes gastados en una tarea de referencia, antes y después. **Trasladado a TASK-025**: necesita a Juan Diego con su cuenta en el sitio real; no bloquea TASK-020.

## Evidencia

Hecho:
- Marca `[agent-helper:2 run=<id> step=<n>]` en cada mensaje del motor (`protocol.Marker`/`ParseMarker`); instrucciones completas solo en el primer ciclo de la conversación (~4,1 KB), recordatorio en los siguientes (357 caracteres en el E2E).
- `"memory"` en el bloque final, guardada en la misma transacción que el paso final sobre la revisión que vio el ciclo; si el usuario la editó, queda como `memory_proposal`.
- `read_files`, `list_dir {depth, glob}`, `search_files {context}`; 16 llamadas por mensaje; 100 pasos por ciclo (configurable con `runs.start {max_steps}`, hasta 500).
- Tope por sitio (ChatGPT/DeepSeek 24000, Gemini 16000 bytes), recorte con aviso y `read_output`; `runs.message_too_long` y detección del rechazo en los adaptadores de la extensión (`tooLong()`), con `?maxlen=` en el sitio de pruebas.
- Línea de MCP en el prompt solo si hay herramientas `mcp_*`.
- `ipc.ProtocolVersion` 2; esquema 5 (migración probada desde el esquema 4).

Comandos (2026-12-01, todos en verde):
- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`
  - Criterio 1: `internal/run` `TestCycleManyToolsThenFinalWithMemory`: 4 herramientas en un mensaje, final con memoria en el segundo; 2 mensajes al chat; la memoria queda en el proyecto (rev 1) y el ciclo siguiente parte de ella. Por el socket: `internal/service` `TestCyclesInOneChatOverSocket`.
  - Criterio 2: `internal/run` `TestLargeResultArrivesInParts`: "resultado de 17217 bytes entregado en 4 mensajes de hasta 8000 bytes"; lo recibido por partes es idéntico al resultado guardado.
  - Rechazo por largo: `TestMessageTooLongShrinksPendingPrompt` (run) y `TestMessageTooLongOverSocket` (service). Conflicto de memoria: `TestCycleMemoryConflictKeepsUserEdit`. Migración: `internal/store` `TestMigrationFromV4AddsCycleFields`. Recorte: `internal/model` `TestManualPromptMarksAndFitsResults`.
- `cd desktop && go test -race . && cd frontend && pnpm exec tsc --noEmit` (bindings regenerados).
- `node scripts/extension-e2e.mjs`: passed, con el escenario nuevo "largo": el sitio rechaza el mensaje de 15272 caracteres (tope 9000), la extensión lo detecta, el motor lo rehace en 7635 con el aviso de `read_output` y la tarea termina; el segundo ciclo en la misma conversación lleva la marca y solo el recordatorio.
- `node scripts/host-e2e.mjs`, `node scripts/testsite-e2e.mjs`, `node scripts/kit-e2e.mjs`: passed (protocolo 2).

## Notas

- `ErrMemoryChanged` no se reintenta: la IA no vio la edición del usuario (ADR-0018).
- El texto real del error "demasiado largo" de ChatGPT y los topes por sitio son provisionales hasta TASK-025.
- La extensión actual pide `fresh_conversation` si la conversación visible no tiene marcas v2 (cuesta texto, no mensajes). El panel lateral (TASK-020) debe hacer lo mismo y mostrar `memory_proposal`.
