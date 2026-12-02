# TASK-026: Comandos de terminal (run_command) y retiro de run_tests

- Estado: Hecha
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

- [x] Pruebas del motor: tuberías, `cd` que persiste, timeout mata el árbol (sin procesos huérfanos), cancelar mata el comando, secretos fuera del entorno, nada corre sin aprobación.
- [x] Bucle con modelo simulado: la IA corre `python3 hello.py` (o similar) y recibe la salida.
- [x] E2E de la extensión: el panel muestra el comando por aprobar; aprobado corre y el resultado llega al chat; rechazado no corre.

## Evidencia

2026-12-02:

- `cd engine && go test -race -count=1 ./... && go vet ./... && gofmt -l .`: todo en verde; `pgrep -f 'sleep 300'` vacío después.
  - `internal/command` (sale de `internal/testrun`): tuberías, redirecciones y código de salida; `cd` que persiste (también tras `exit`) y `cwd` relativa, `~` y absoluta; secretos fuera del entorno (`GITHUB_TOKEN`, `*_API_KEY`, `AWS_*`…); stdin vacío; timeout y cancelación matan el árbol (hijo que ignora SIGINT incluido); un hijo en segundo plano no cuelga; salida larga con primeras y últimas líneas y `read_command_output`; tope de lo guardado, líneas largas, poda de salidas; zsh con perfil (`-l`).
  - `internal/run/command_test.go`: nada corre antes de aprobar; el segundo comando espera su propia aprobación en la carpeta donde terminó el primero; rechazado no corre y el modelo recibe `denied`; muerte del motor con el comando en marcha → indeterminada, no se repite; cancelar mata el comando (y su hijo) y deja la salida parcial (`STOPPED`).
  - `cmd/agentd`: `TestRunCommandFlow` (modelo simulado): `python3 hello.py` falla con `NameError`, la IA lo corrige con un parche, `cd sub && python3 ../hello.py | tr a-z A-Z` da `HOLA MUNDO` y `pwd` corre en `sub`; `TestRejectedCommandDoesNotRun`.
- `E2E_ONLY=commands node scripts/extension-e2e.mjs`: 30 comprobaciones en verde (tarjeta con texto exacto, carpeta y aviso; un clic de script no aprueba; aprobado corre y el resultado con salida, código y carpeta nueva llega al chat; el segundo comando en `sub`; rechazado no corre y la IA recibe el rechazo). Capturas revisadas.
- `node scripts/extension-e2e.mjs` completo: 316 comprobaciones en verde, sin fallos (todas las secciones anteriores siguen pasando con el prompt nuevo).
- Desde `desktop/`: `go test -race .` y `pnpm exec tsc --noEmit` en verde tras regenerar los bindings.
- `run_tests` y `read_test_output` retirados del catálogo, de las pruebas y de la consola de desarrollo. Detalles de implementación en ADR-0021 ("Notas de implementación").

## Notas

- Ver el aprendizaje de `internal/testrun` en CLAUDE.md antes de tocar `proc_unix.go`.
