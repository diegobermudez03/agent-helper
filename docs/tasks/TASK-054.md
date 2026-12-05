# TASK-054: Procesos en segundo plano

- Estado: Pendiente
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

- [ ] `go test -count=1 -timeout 120s ./internal/command/ ./internal/run/`: arrancar un servidor, pedirle por HTTP, pararlo; terminar la tarea con un proceso vivo lo mata; `pgrep` no deja huérfanos.
- [ ] E2E (`E2E_ONLY=background`): el panel muestra el proceso y "Detener" lo para con un clic real.
- [ ] Banco de TASK-048, tarea 6, sin comandos a mano para cerrar el servidor.

## Evidencia

## Notas

- Si la IA lee contenido externo con un proceso vivo, la guarda de ADR-0029 aplica a los comandos nuevos, no mata el proceso.
