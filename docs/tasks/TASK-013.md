# TASK-013: Sesión asistida en el motor

- Estado: Hecha
- Fase: F2
- Depende de: TASK-010
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que una ejecución avance con la conversación en el chat del proveedor y el usuario enviando cada mensaje (ADR-0011). La extensión implementa `model.Exchange`: recibe el texto a insertar y devuelve la respuesta del chat.

## Alcance

- Proveedor `assisted:<sitio>` (p. ej. `assisted:chatgpt`) en la API de ADR-0008, construido sobre `model.Manual`.
- Estado de ejecución "esperando respuesta del chat" con el texto a insertar; métodos para que la extensión lo lea (`runs.pending` o en `runs.get`) y entregue la respuesta (`runs.reply`). Sobrevive a reinicios (sin estado en memoria que se pierda).
- Prompt inicial pensado para chats web: corto, contrato claro, herramientas base; los siguientes solo traen resultados o corrección (ya lo hace el adaptador manual).
- Resumen del proyecto para empezar en otro chat (texto que se pega como primer mensaje).
- Revisar si conviene una notificación empujada (ADR-0008 lo dejó abierto) o si la extensión consulta.

## Criterios de aceptación

- [x] Prueba por el socket: iniciar una ejecución asistida, leer el texto a insertar, entregar respuestas (incluida una inválida que produce corrección), aprobar un parche y terminar.
- [x] Reiniciar el motor mientras espera respuesta no pierde el texto pendiente.
- [x] Cancelar mientras espera respuesta.

## Evidencia

2026-11-29. Decisiones en [ADR-0012](../adr/0012-sesion-asistida-en-el-motor.md).

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo `ok`, sin avisos. Pruebas nuevas en `internal/service/assisted_test.go`, por el socket real:
  - `TestAssistedRunOverSocket`: texto inicial (contrato, bloque ```json, herramientas en una línea, tarea) → respuesta en prosa → corrección → `list_dir` dentro de un bloque de código → `apply_patch` → aprobación por `runs.decide` (escribe el archivo) → resultado en el siguiente texto → final.
  - `TestAssistedSurvivesRestart`: el mismo texto pendiente tras apagar y arrancar el servicio; una respuesta guardada sin procesar se procesa al arrancar.
  - `TestAssistedCancelWhileAwaitingReply`, `TestAssistedReplyGuards` (paso equivocado, respuesta repetida, vacía, ejecución que no es asistida), `TestProjectSummary`.
  - `internal/store/migrate_test.go`: una base del esquema 1 con ejecución, pasos, acciones y eventos pasa al 2 sin perder filas, con las reglas de la tabla y la cascada intactas. Quitando la cabecera `-- foreign_keys: off` de la migración la prueba falla (`steps = []`): detecta el borrado en cascada.
- Binario real (`agentd serve --dir /tmp/t13s`, cliente por el socket): `chats.create` con `assisted:chatgpt` → `runs.start` → `awaiting_reply` con el prompt (~2,9 KB); SIGTERM y arranque → mismo texto; respuesta en prosa → corrección (paso 1); `read_file` en bloque ```json → resultados (paso 2); final → `completed` "a.txt dice: hola"; repetir la respuesta → `wrong_state`.
- App: bindings regenerados, `go test -race . ./internal/...` y `pnpm exec tsc --noEmit` en verde; la consola muestra "Espera la respuesta del chat".

## Notas

- API para la extensión (TASK-015): leer `Run.PendingPrompt` y `Run.StepCount` con `runs.get` cuando `state` es `awaiting_reply` e insertar el texto; al terminar la respuesta, `runs.reply {run_id, step, text}`. `wrong_state` en `runs.reply` = ya entregada o la ejecución avanzó: volver a leer `runs.get`. `Run.ReplyDelivered` evita reenviar.
- `projects.summary {project_id}` → `{text}` para anteponer a la tarea al empezar en otro chat.
- Notificaciones empujadas: no por ahora; la extensión consulta (ADR-0012).
- El CLI `--model manual` usa ahora el mismo prompt corto con bloque ```json.
