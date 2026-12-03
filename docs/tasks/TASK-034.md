# TASK-034: Contexto entre conversaciones escrito por la IA y conversaciones más largas

- Estado: Hecha
- Fase: F3
- Depende de: TASK-022
- Modelo sugerido: Opus, esfuerzo medio (cambia el protocolo v2)

## Objetivo

Pedido de Juan Diego tras la prueba de TASK-029 (2026-12-02): que el paso a otra conversación no dependa de un resumen corto armado por el motor, y que las conversaciones no se corten tan pronto.

Hoy (ADR-0018, ADR-0023):

- El motor pasa a otra conversación cuando la actual suma 64 KB enviados y recibidos en ChatGPT y Gemini (160 KB en DeepSeek). Los valores siguen el contexto de los planes gratuitos (Gemini gratis ~32k tokens; ChatGPT gratis, aún menos), sin medir (TASK-025).
- El traspaso lo arma el motor: el mensaje del usuario, el contexto del proyecto (su memoria y las **últimas 10 tareas**, con su objetivo y respuesta recortados) y la lista de llamadas del ciclo. La IA no escribe nada para la conversación siguiente.
- La memoria del proyecto la escribe la IA (`"memory"` en la respuesta final), pero solo "si algo cambió": no es obligatoria.

## Alcance (a diseñar en un ADR)

1. **Notas de traspaso escritas por la IA**: cuando la conversación llega a su tope, el motor pide a la IA, en la conversación que se cierra, unas notas para la siguiente (qué se pidió, qué se hizo, qué falta, decisiones y datos clave). Cuesta un mensaje por traspaso; si la IA no responde bien o el sitio ya no acepta mensajes (aviso de conversación llena), se usa el traspaso actual.
2. **Memoria exigida**: el protocolo exige `"memory"` cuando el ciclo cambió algo que vale la pena guardar, con un formato (objetivo, estado, decisiones, próximos pasos) y un tope, y el motor recuerda a la IA si lo omite tras cambios en archivos. Medir el costo en texto.
3. **Historial bajo demanda**: herramienta de solo lectura (p. ej. `project_history`) para que la IA pida tareas anteriores del proyecto (todas, no solo las 10 últimas): objetivo, respuesta final y acciones, con paginado. El contexto inicial sigue corto.
4. **Tamaño de conversación por plan**: ajuste en el panel ("uso el plan de pago de este sitio") que sube el tope de ese sitio, y los valores por defecto revisados con TASK-025.

## Criterios de aceptación

- [x] Pruebas del runner: el traspaso por tamaño pide las notas en la conversación vieja y las lleva a la nueva; si falla, cae al traspaso actual; la herramienta de historial pagina y no muestra otros proyectos.
- [x] E2E (`E2E_ONLY=handoff`) con notas de la IA en el traspaso.
- [x] ADR (actualiza ADR-0018 y ADR-0023) con el costo en mensajes y texto: [ADR-0026](../adr/0026-contexto-entre-conversaciones.md).

## Evidencia

2026-12-03 (ADR-0026):

- `cd engine && go test -race -count=1 ./... && go vet ./... && gofmt -l .`: todo en verde, sin `sleep` huérfanos.
  - `internal/run/handoff_test.go`: con tope de 3000 bytes, el paso 2 pide notas en la misma conversación (marca `step=2`, "Engine message (same conversation)", sin los resultados ni las instrucciones); el paso 3 es el traspaso con instrucciones, `project_history` en la lista, el mensaje del usuario, "Your notes, written at the end of the previous conversation" con las notas, la memoria, lo hecho y los resultados del paso 1; el 4 sigue normal en la conversación nueva; el 5 vuelve a pedir notas, la respuesta trae `tool_calls` en vez de notas y el 6 es el traspaso sin notas, con el archivo cambiado y los resultados del paso 4. Traspasos registrados `[{2, notas}, {5, sin notas}]`, pasos `notes` en 2 y 5. Caídas: con la petición de notas pendiente, `runs.new_conversation` (provider y user) y `runs.message_too_long` dan el traspaso sin notas, sin bajar el tope de mensaje. Tras una corrección del contrato no se piden notas.
  - `internal/run/memory_test.go`: un ciclo que cambia `a.go` y cierra sin memoria recibe el recordatorio (nombra `a.go`, las secciones y `"memory": ""`); la final repetida guarda la memoria (revisión 2). Con `"memory": "  "` y luego `""`, el ciclo cierra y la memoria no se borra; un ciclo de solo lectura no recibe recordatorio; un modelo simulado (no chat web) tampoco.
  - `internal/run/history_test.go`: con 13 tareas anteriores, `project_history` lista 1-10 de la más nueva a la más vieja con la siguiente página indicada, la segunda página 11-13 (con "changed: a.go"), `query` sin distinguir mayúsculas, el detalle de la tarea 1 con mensaje, respuesta, llamadas y archivos, error para la tarea en curso y para un número que no existe; nunca aparece la tarea de otro proyecto; no pasa por aprobación.
  - `internal/protocol/notes_test.go`: `ParseNotes` acepta el objeto en bloque o con texto alrededor y la prosa sin JSON; rechaza `tool_calls`, `final`, notas vacías, JSON mal formado y dos objetos; `notes` fuera de la petición es `unknown_type`.
  - `internal/store/migrate_test.go`: una base del esquema 8 con pasos y acciones pasa al 9 (se reconstruye `steps` sin perderlos), admite pasos `notes` y `memory_reminder` y registra `notes_bytes` del traspaso.
  - `internal/service`: el recorrido asistido por el socket recibe el recordatorio tras crear `notes.txt` y guarda la memoria al repetir la final; `paid_plan` da 128000 en ChatGPT, 320000 en Gemini, 160000 en DeepSeek (sin plan de pago) y 0 en un modelo simulado; `--conversation-bytes` manda sobre el plan.
  - `cmd/agentd`: el CLI manual muestra el recordatorio y termina con la final con memoria.
- `E2E_ONLY=notes node scripts/extension-e2e.mjs` (también corre con `E2E_ONLY=handoff`), Chrome real headless con el motor real, modo automático, ~25 s: dos respuestas largas del guion `notes.json` llenan los 64 KB de ChatGPT gratis (traspaso registrado con `prev_bytes` 74 515); el tercer envío pide las notas en la misma conversación (`step=3`, sin los resultados nuevos ni las instrucciones) y el panel lo muestra ("la IA anota cómo va la tarea"); el cuarto, en otra conversación del sitio, lleva instrucciones, las notas de la IA y los resultados del paso 2; el motor registra `[{step 3, conversación 2, budget, notes_bytes 215}]` y el panel dice "con notas que la IA escribió antes de pasar". Plan de pago: un clic de script no cambia el ajuste; con un clic real, el resumen dice "· plan de pago" y el ciclo siguiente usa 128 000 bytes; se puede desactivar.
- `caffeinate -i node scripts/extension-e2e.mjs` completo: 591 comprobaciones en verde, sin fallos, ~11 min (los guiones que cambian archivos traen memoria en su respuesta final). Dos corridas anteriores fallaron solo en el escenario de notas: una porque el contador compartido del sitio de pruebas era por página (el escenario de traspaso ya había gastado respuestas en `/a/`; ahora es por guion) y otra porque el portátil entró en reposo a mitad de la prueba.
- Desde `desktop/`: bindings regenerados (`api.Run` y `api.Handoff` con campos nuevos), `go test -race .` y `pnpm exec tsc --noEmit` en verde.
- Costo medido (ver ADR-0026): primer mensaje de 6487 a 6960 bytes; petición de notas ~790 bytes; recordatorio ~470 bytes; el traspaso con notas no crece en el peor caso.

## Notas

- Los topes de pago (ChatGPT 128 000, Gemini 320 000 bytes) son provisionales, como los gratuitos: se revisan con TASK-025.
- Falta la prueba en los sitios reales: una tarea larga en Gemini o ChatGPT hasta que cambie de conversación (queda en la lista de pruebas de Juan Diego en `docs/STATUS.md`).
