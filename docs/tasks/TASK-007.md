# TASK-007: Ejecutor de pruebas acotado

- Estado: Hecha
- Fase: F0 (adelantada: el hito F0 corre `go test`)
- Depende de: TASK-005
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Herramienta `run_tests` que ejecuta comandos de una lista permitida (empezando por `go test`) con argumentos estructurados, carpeta autorizada, timeout, salida acotada, cancelación y consulta por ventanas del resto de la salida.

## Criterios de aceptación

- [x] Sin shell: `exec` con argumentos; comandos fuera de la lista se rechazan.
- [x] Timeout y cancelación matan el árbol de procesos.
- [x] Devuelve código de salida y fragmentos acotados; la salida completa queda en el proyecto (carpeta del motor por proyecto, fuera de su raíz: ver ADR-0006).

## Evidencia

2026-11-29, desde `engine/`:

- `go test -race -count=1 ./... && go vet ./... && gofmt -l .` verde; `GOOS=windows go vet ./...` y `GOOS=linux go vet ./...` también.
- `go test -count=1 -v ./internal/testrun/`: 15 pruebas en verde.
  - `TestRealGoTest`: `go test` real sobre un módulo temporal: fallo (`FAILED (exit code 1)`, `--- FAIL: TestAdd` y el mensaje), corrección y `-run=^TestAdd$ -v` (`PASSED`, sin `TestOther`), error de compilación (`undefined: c`, `[build failed]`). Salida guardada con permisos 0600.
  - `TestArgumentValidation` (16 casos): runner no permitido, flag como paquete (`-exec=/bin/sh`), ruta de importación, `..`, ruta absoluta, escape, symlink hacia fuera como carpeta o paquete, secretos, paquete inexistente, archivo como carpeta, demasiados paquetes, timeout fuera de rango, `run` con salto de línea. Ningún error muestra rutas absolutas; escapes y secretos salen como `denied`; el comando nunca se ejecuta.
  - `TestSchemaRejectsOtherCommands`: por el registro, `runner: bash`, propiedad `command` desconocida y tipos erróneos → `ArgsError`.
  - `TestArgvAndWorkingDir`: argv exacto (`test -timeout=5s -v -run=Test X|$(touch y) ./pkg/... .`), cwd en la subcarpeta, nada interpretado por un shell.
  - `TestEnvIsFiltered`, `TestFilterEnv`: pasan PATH, HOME, GOFLAGS, LC_ALL, CGO_*; no pasan GITHUB_TOKEN, AWS_SECRET_ACCESS_KEY, GOOGLE_API_KEY, OPENAI_API_KEY ni SSH_AUTH_SOCK.
  - `TestTimeoutKillsProcessTree` (hijo que ignora SIGINT → SIGKILL en 1,3 s, el nieto `sleep 300` muere), `TestCancelKillsProcessTree` (cancelar ctx → `context.Canceled` en 0,4 s, nieto muerto), `TestBackgroundChildDoesNotHang` (el líder sale dejando un nieto con la tubería: vuelve enseguida y el nieto muere).
  - Prueba de mutación: sin `Setpgid` las tres pruebas anteriores fallan (`process … is still alive`).
  - `TestLargeOutputIsBoundedAndReadable` (3002 líneas: resultado acotado con resumen y cola numerados; `read_test_output` por ventanas de 400 con `start_line` siguiente; ids inválidos, inexistentes y rangos malos rechazados), `TestStoredOutputCap`, `TestLongLinesAreCut` (sin partir UTF-8), `TestOldOutputsArePruned` (quedan 50), `TestMissingGo`.
- `go test ./cmd/agentd/ -run TestRunTestsFlow`: CLI con guion: `run_tests` falla → parche aprobado → `run_tests` pasa → final; las salidas quedan en `<tmp>/outputs/<proyecto>/` y la carpeta del proyecto no cambia.
- Binario real (`go build -o agentd ./cmd/agentd`), proyecto con una prueba que duerme 60 s y lanza `sleep 301` en segundo plano:
  - `timeout_seconds: 5` → `TIMED OUT after 5s`; sin procesos `sleep 301` ni carpetas `go-build` nuevas en `$TMPDIR`. Con `verbose` la salida muestra `=== RUN TestSlow`.
  - SIGINT a `agentd` a los 3 s → salida 130 al instante, árbol muerto, acción `started`; `agentd resume` repite `run_tests` y termina `completed`.
- Demostración de F0 con modelo real: `agentd run --model ollama:qwen3.8:27b --approve yes "Run the Go tests, find why they fail, fix the code with apply_patch, and run the tests again to confirm they pass."` sobre un módulo con `Add` que resta → `list_dir`, `run_tests` (FAILED), `read_file` ×2, `apply_patch` aprobado (`a - b` → `a + b`), `run_tests` (PASSED), respuesta final correcta. 56 s, salida 0.

## Notas

- Diseño y límites conocidos en ADR-0006. Paquete `engine/internal/testrun`; CLI en `cmd/agentd` (`envOpener`).
- `run_tests` no es `SideEffects`: tras un corte del proceso se repite.
- Pendiente para cuando haya proveedores web: decidir si se redactan rutas absolutas de la salida (trazas de pánico).
