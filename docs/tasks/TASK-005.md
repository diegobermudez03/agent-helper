# TASK-005: Bucle de ejecución y persistencia

- Estado: Hecha
- Fase: F0
- Depende de: TASK-002, TASK-003
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Máquina de estados de una ejecución (creada → en curso → esperando aprobación → terminada / pausada / cancelada / fallida / indeterminada) con transiciones persistidas en SQLite y un adaptador de modelo simulado para pruebas.

## Criterios de aceptación

- [x] Esquema SQLite inicial (proyecto, chat, ejecución, acción) con migraciones.
- [x] Una ejecución activa por conversación; la ejecución queda fijada a proyecto y chat al crearse.
- [x] Límites de pasos, tiempo y tamaño verificados por el motor.
- [x] Cancelación y reinicio del proceso: al reanudar, se recupera el estado y no se repiten acciones confirmadas.
- [x] CLI de desarrollo (`agentd run --project <dir> "<tarea>"`) con modelo simulado guionado.

## Evidencia

2026-11-29, desde `engine/`:

- `go test -race -count=1 -cover ./... && go vet ./... && gofmt -l .`: ok, sin archivos por formatear. Cobertura: run 85,3 %, store 82,6 %, model 90,6 %, agentd 76,7 %, workspace 88,0 %, diff 97,9 %, protocol 95,1 %, tools 79,7 %.
- `go test -count=1 -v ./internal/run/ ./internal/store/ ./internal/model/ ./cmd/agentd/`: 27 pruebas y 18 subpruebas en verde. Las principales:
  - Store: `TestMigrations` (versión 1, reabrir sin repetir, base de versión futura rechazada, archivo 0600), `TestOneActiveRunPerChat` (segunda ejecución en el mismo chat → `ErrChatBusy` con el id de la activa; otro chat sí puede; al terminar, el chat se libera), `TestRunIsPinned` (el trigger impide cambiar chat, objetivo o límites; chat de otro proyecto → `not found`), `TestSaveRunTransitions` (transición no permitida rechazada; CAS: una cancelación ajena no se pisa), `TestStepsAndActions` (paso y acciones atómicos; FK y WAL activos).
  - Bucle: `TestHappyPathWithApproval` (leer → proponer → esperar aprobación sin escribir ni llamar al modelo → aprobar → aplicar → final; transiciones `created,running,awaiting_approval,running,completed`), `TestRejectedPatch`, `TestToolErrorsGoBackToModel`, `TestContractRetriesThenPause` (corrección acotada; 3 respuestas inválidas seguidas → `paused`; reanudar reinicia el contador), `TestNativeTurns`, `TestModelErrorPauses`.
  - Límites (`TestLimits`): pasos → `failed limit_steps`; tiempo activo (100 ms con modelo de 5 s) → `failed limit_time` sin esperar; tiempo acumulado entre reanudaciones; resultado recortado a 1 KiB sin partir UTF-8; historial > 20 KiB → `failed limit_size`; 0 escrituras → parche `denied`; límites fuera de rango rechazados.
  - Cancelación (`TestCancel`): esperando aprobación (la decisión posterior se rechaza y el archivo no cambia), durante la llamada al modelo (corta en ms), desde otro proceso entre dos acciones del mismo turno (la segunda, con efectos, no se ejecuta). `TestInterruptLeavesRunResumable`: Ctrl-C deja `running` y se reanuda. `TestBusy`: dos drivers sobre la misma ejecución → `ErrBusy`.
  - Cortes (`TestCrashRecovery`, Runner nuevo sobre la misma base): acciones confirmadas y turnos del modelo no se repiten; lectura cortada a mitad se repite; efecto con resultado desconocido → `indeterminate` (reanudar no lo repite) y `Resolve` lo cierra en ambos sentidos; parche escrito pero no registrado → se reconoce como aplicado sin reescribir; parche aprobado y no escrito → se aplica sin volver a preguntar; parche cortado y archivo editado a mano → `indeterminate` y la edición manual se conserva; la propuesta sobrevive reinicios mientras espera.
  - CLI: `TestRunApproveResumeStatus` (sin respuesta en stdin queda esperando, chat ocupado, `resume` con "y" aplica, `status`), `TestRejectCancelAndPause`, `TestStepLimitFails`.
- Binario real (`go build -o agentd ./cmd/agentd`), proyecto con `main.go` que resta en vez de sumar y guion de 4 respuestas con `--script-delay 1500ms`:
  - `kill -9` a los 2,4 s → salida 137; `agentd status` muestra `running`, 1 paso y `list_dir done ok`. `agentd resume --approve yes` sigue con `read_file` (no repite `list_dir` ni pide otra vez el primer turno), muestra el diff, aplica y termina: salida 0, `main.go` con `a + b`, transiciones `created, running, awaiting_approval, running, completed`.
  - SIGINT a 1,5 s → salida 130 con el comando para continuar; estado `running`; `resume` termina con salida 0.

## Notas

- Diseño en ADR-0005. Paquetes: `engine/internal/store` (SQLite, migraciones en `store/migrations/`), `engine/internal/model` (interfaz `Model` y `Scripted`), `engine/internal/run` (máquina de estados y bucle).
- CLI: `agentd run --project <dir> --script <guion.json> [--db] [--chat] [--approve ask|yes|no] [--max-steps] [--max-time] [--script-delay] "<tarea>"`, `agentd resume`, `agentd status`, `agentd cancel`, `agentd resolve --action <id> --outcome applied|not_applied`. Base por defecto: `<config del usuario>/agent-helper/agentd.db` (en macOS, `~/Library/Application Support`). Salidas: 0 terminada, 1 fallida, 2 uso, 3 necesita al usuario, 4 cancelada, 130 interrumpida.
- Guion: arreglo JSON; cada elemento es la respuesta cruda del modelo (string, puede no cumplir el contrato) u objeto (se usa su JSON). La posición se deduce del historial, así que un guion sirve igual tras un reinicio.
- `apply_patch` no pasa por el handler del registro: el bucle usa `ProposePatch` → guarda la propuesta → `Decide` → `ApplyPatch`. `tools.Definition.SideEffects` marca herramientas con efectos (hoy solo `apply_patch`); TASK-007 debe decidir si `run_tests` lo es.
- Límites por defecto: 40 pasos, 15 min activos, 32 KiB por resultado, 2 MiB de historial, 2 correcciones seguidas, 20 parches. Los pasos cuentan también las respuestas inválidas.
- Se cambió `go.mod` a `go 1.26.0` (lo normalizó `go get`); el toolchain sigue en `go1.26.11`.
