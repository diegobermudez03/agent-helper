# TASK-054: Procesos en segundo plano

- Estado: Hecha (banco real en TASK-066)
- Fase: F3-P
- Depende de: TASK-051
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que la IA pueda levantar un servidor, una compilación larga o un proceso que observa archivos, seguir trabajando y pararlo. Hoy `run_command` bloquea hasta terminar o agotar el tiempo.

## Alcance

- `run_command {background: true}`: devuelve enseguida `process_id` y las primeras líneas de salida (espera corta configurable, para ver el puerto o el error de arranque).
- `process_read {process_id, start_line?}`: salida nueva y estado (en marcha, terminó con código N).
- `process_stop {process_id}`: mata el árbol de procesos.
- Aprobación y clase como cualquier comando. Límite de procesos vivos por tarea.
- Ciclo de vida: al terminar, cancelar o fallar la tarea, el motor mata lo que quede vivo; al reiniciar el motor, los procesos huérfanos de tareas anteriores se matan y la tarea lo ve en el siguiente resultado.
- Panel: lista "En marcha" con el comando, el tiempo y "Detener".
- Diseño para los dos sistemas: grupo de procesos en `proc_unix.go`; Job Objects en la ficha de Windows (TASK-043).

## Criterios de aceptación

- [x] `go test -count=1 -timeout 120s ./internal/command/ ./internal/run/`: arrancar un servidor, pedirle por HTTP, pararlo; terminar la tarea con un proceso vivo lo mata; `pgrep` no deja huérfanos.
- [x] E2E (`E2E_ONLY=background`): el panel muestra el proceso y "Detener" lo para con un clic real.
- [ ] Banco de TASK-048, tarea 6, sin comandos a mano para cerrar el servidor: con chats reales en la segunda beta (TASK-066, Juan Diego). El guion simulado `bench-6.json` no puede usar `process_id` (es dinámico) y sigue con `&` y `kill %1`.

## Evidencia

Decisión y detalle en ADR-0021, "Notas de implementación (TASK-054)". Motor: `internal/command/background.go` (`Procs`), `proc_unix.go` (`killOrphan`), `procstart_*.go`; servicio: `onEvent`, `Reap` en `Start`, `Close` en `Wait`, `runs.stop_process`, `RunDetail.processes`; extensión 0.27.0 ("En marcha" en el panel).

- `cd engine && go test -race -count=1 -timeout 120s ./internal/command/ ./internal/run/` (2026-12-06): ok. `TestBackgroundServer` arranca un servidor HTTP (el propio binario de prueba, `commandtest`) con un hijo `sleep 300`, le pide por HTTP, lee la línea nueva con `process_read` y lo para: mueren el servidor y el hijo. `TestBackgroundEndsOnItsOwn` (código de salida en la espera, aviso una sola vez, `wait_seconds`), `TestBackgroundStoppedByUser`, `TestStopRunAndLimit` (cinco vivos por tarea; `StopRun` mata los de una tarea y no los de otra), `TestReapAfterEngineDied` (un motor nuevo mata el grupo que dejó el anterior, olvida los de tareas terminadas y no toca un pid que es de otro programa), `TestLiveOutputIsNotPruned`. `TestBackgroundProcessThroughTheLoop` (internal/run): servidor, HTTP, `process_read`, `process_stop`, aviso de un proceso que salió con código 3 en el siguiente resultado y muerte del que quedó vivo al terminar la tarea. `pgrep -f 'sleep 300'` vacío después.
- `go test -race -count=1 -run BackgroundProcessesOverAPI ./internal/service/`: ok. Por la API: `runs.get` trae `processes`, `runs.stop_process` lo para y la IA recibe "stopped by the user" en `notice`; SIGTERM del motor y arranque otra vez: el proceso muere y la tarea recibe "engine restarted"; terminar y cancelar la tarea los matan; la tarjeta del protocolo del motor real mide 582 bytes (< 600).
- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: ok. `GOOS=windows go build ./internal/command/ ./internal/run/ ./internal/service/`: ok.
- `E2E_ONLY=background node scripts/extension-e2e.mjs` (~30 s): ok. La tarjeta de aprobación dice que queda en marcha, "En marcha" muestra comando, hora y Detener, un clic de script no lo para y uno real sí, la IA recibe `process_id`/`running` y luego el aviso, y el segundo proceso muere al terminar la tarea. `E2E_ONLY=commands` y `E2E_ONLY=batch` siguen en verde, y la batería completa (`node scripts/extension-e2e.mjs`, ~7 min) también.
- `cd desktop && go test -race . && cd frontend && pnpm exec tsc --noEmit` con los bindings regenerados: ok.
- Costo: primer mensaje 10711 bytes (+303, +2,9 %); tarjeta 582 bytes (+28).

## Notas

- Si la IA lee contenido externo con un proceso vivo, la guarda de ADR-0029 aplica a los comandos nuevos, no mata el proceso.
- Los procesos mueren al terminar la tarea, como pide el alcance. Si en la beta la gente quiere dejar un servidor corriendo para mirarlo después de la respuesta final, eso es una decisión nueva (vivir hasta el siguiente mensaje del chat o hasta "Detener").
- Windows: Job Objects y la limpieza al arrancar quedan en TASK-043 (añadido a su ficha).
