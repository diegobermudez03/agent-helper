# TASK-026: Comandos de terminal (run_command) y retiro de run_tests

- Estado: Pendiente
- Fase: F2
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

La IA ejecuta cualquier comando de terminal en el equipo del usuario, como un agente de código: correr, probar, depurar, navegar, usar `curl`. Sin herramientas atadas a un lenguaje (ADR-0021). Surgió en la prueba manual de TASK-021: la IA no pudo ejecutar un `hello.py` porque `run_tests` solo acepta `go test`.

## Alcance

- Herramienta `run_command {command, cwd?, timeout_seconds?}` por la shell del usuario (`$SHELL -c`); la carpeta en que termina cada comando es la `cwd` del siguiente en la misma ejecución.
- Generalizar `internal/testrun` en un ejecutor de procesos: grupo de procesos, muerte del árbol, timeout (120 s, tope 600 s), salida guardada fuera del proyecto y `read_output`, recorte por sitio (ADR-0018).
- Entorno del usuario sin variables con forma de secreto.
- Acción indeterminada tras un corte del motor (no se repite sola).
- Aprobación por comando en el panel, mostrando comando y carpeta (hasta TASK-027 es la regla fija).
- Retirar `run_tests` del catálogo, del protocolo v2 y de las pruebas; actualizar las instrucciones del protocolo y la consola de desarrollo si la usa.

## Criterios de aceptación

- [ ] Pruebas del motor: tuberías, `cd` que persiste, timeout mata el árbol (sin procesos huérfanos), cancelar mata el comando, secretos fuera del entorno, nada corre sin aprobación.
- [ ] Bucle con modelo simulado: la IA corre `python3 hello.py` (o similar) y recibe la salida.
- [ ] E2E de la extensión: el panel muestra el comando por aprobar; aprobado corre y el resultado llega al chat; rechazado no corre.

## Evidencia

## Notas

- Ver el aprendizaje de `internal/testrun` en CLAUDE.md antes de tocar `proc_unix.go`.
