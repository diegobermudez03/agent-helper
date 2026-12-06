# TASK-058: Memoria por secciones y traspaso con estado del motor

- Estado: Hecha en código (banco con chats reales, tarea 8: Juan Diego)
- Fase: F3-P
- Depende de: TASK-050
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que cambiar de conversación no obligue a releer lo ya leído ni dependa solo del resumen que escribe la IA. La beta lo señaló en las cuatro pruebas. Amplía ADR-0026.

## Alcance

- **Memoria por secciones**: la respuesta final puede traer solo las secciones que cambian (`Goal`, `State`, `Decisions`, `Next steps`); el motor conserva las demás. `Decisions` solo crece o se corrige de forma explícita: una actualización que la deja más corta de lo que estaba pide confirmación en el panel antes de guardarse. Las instrucciones dejan de pedir "menos de 3000 caracteres" y dicen el tope real por sección.
- **Releer sin repetir**: la lista de lo hecho en el traspaso lleva el `action_id` de cada llamada, y las instrucciones dicen que `read_more` (TASK-051) devuelve ese resultado guardado sin volver a ejecutar nada.
- **Estado que mantiene el motor**, incluido en cada traspaso sin pedírselo a la IA: archivos cambiados en la tarea, último comando de verificación con su código de salida, acciones esperando aprobación, procesos en marcha (TASK-054), conectores usados.
- **Extractos**: las notas de la IA pueden citar resultados por `action_id` y rango; el traspaso pega esos extractos (con tope) en vez de obligar a copiarlos a mano.
- El panel muestra la memoria por secciones, con la fecha del último cambio de cada una.

## Criterios de aceptación

- [x] Pruebas del runner: actualizar una sección conserva las otras; una versión más corta de `Decisions` queda como propuesta y no se guarda sola.
- [x] Prueba: tras un traspaso, `read_more` con un `action_id` de la conversación anterior devuelve el resultado guardado y no crea una acción de lectura de archivo.
- [x] E2E (`E2E_ONLY=notes` ampliado): el traspaso lleva archivos cambiados, última verificación y un extracto citado.
- [ ] Banco de TASK-048, tarea 8: llamadas repetidas tras el traspaso bajan frente a la medición anterior. Lo mide Juan Diego con chats reales (no hay medición anterior de v3 todavía: se compara con la de TASK-050 cuando exista).

## Evidencia

2026-12-06, macOS. Diseño en ADR-0026, sección "Memoria por secciones y traspaso con estado del motor".

- Paquete nuevo `engine/internal/memsec` (leer, fusionar y escribir la memoria por secciones; `Decisions` más corta; topes): `cd engine && go test -race ./internal/memsec/` → ok.
- Runner: `go test -race ./internal/run/ -run 'MemorySections|HandoffCarries|HandoffWhen|MemoryReminder'` → ok. `TestMemorySectionsMerge` (una sección conserva las otras, `Decisions` más corta queda como propuesta con el resto guardado, solo `Decisions` más corta no guarda nada, sección por encima de su tope = `memory_too_long`). `TestHandoffCarriesEngineStateAndRereadsWithoutRepeating` (archivos cambiados, último comando con `exit_code 3`, proceso en segundo plano, `action_id` por llamada, extracto citado con números de línea del archivo, cita de un id ajeno; `read_more` con el id de la conversación anterior devuelve el resultado y queda un solo `read_files`).
- Store: esquema 17 (`projects.memory_section_times`); `TestMigrationFromV16AddsMemorySectionTimes` (fechas solo de las secciones que cambian, exportar e importar las conserva) → ok.
- Servicio: `TestMemorySectionsOverSocket` (`projects.get` con `memory_sections` y fechas, `memory_proposal_reason: "decisions"`) → ok. Primer mensaje 11 835 bytes (+184, `TestFirstMessageSize` actualizado); petición de notas 1 136 bytes.
- Motor completo: `cd engine && go test -race ./... && go vet ./... && gofmt -l .` → ok, sin salida de gofmt.
- App: bindings regenerados, `cd desktop/frontend && pnpm exec tsc --noEmit` → ok.
- Chrome real: `E2E_ONLY=notes node scripts/extension-e2e.mjs` → passed (el traspaso trae "State kept by the engine" con `resumen.md` y `echo verificado → exit_code 0`, el `action_id` de cada llamada y el extracto `1\t# Proyecto de prueba` citado por la IA; el panel muestra la memoria en cuatro secciones con "Cambió <fecha>"). Captura revisada. Batería completa (`node scripts/extension-e2e.mjs`): 1240 comprobaciones bien; dos escenarios esperaban lo de antes y se ajustaron: `largo` (el primer mensaje real, ~11,9 KB, ya no cabía en `maxlen=12000`: pasa a 13000) y `v3` (la memoria se guarda en forma canónica); `E2E_ONLY=v3` → passed tras el ajuste.
- Extensión 0.31.0. El sitio de pruebas acepta `{{ACTION:<herramienta>}}` en un guion: el `action_id` del primer resultado de esa herramienta en la conversación.

## Notas

- Si `projfile` exporta la memoria como un solo texto, la forma por secciones exige subir `projfile.Version` y leer la anterior (aprendizaje del 2026-12-05).
