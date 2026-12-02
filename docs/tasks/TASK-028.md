# TASK-028: Borrar y mover archivos, y peticiones HTTP

- Estado: Pendiente
- Fase: F2
- Depende de: 027
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Completar las operaciones propias del producto (ADR-0021): borrar y mover/renombrar dentro del directorio, y una petición HTTP con resultado acotado. Son facilidades; la IA también puede usar la terminal.

## Alcance

- `delete_path` y `move_path` con límites de raíz, sin secretos ni zonas sensibles, efecto mostrado antes de aprobar; clase "cambio de archivos".
- `http_request {method, url, headers?, body?}` con timeout, tope de respuesta, salida larga por `read_output`; clase "red".

## Criterios de aceptación

- [ ] Pruebas del motor de las tres herramientas (incluidos escapes por symlink y secretos).
- [ ] E2E: borrar un archivo con aprobación desde el panel.

## Evidencia

## Notas

- De TASK-027: solo `apply_patch` y `run_command` pasan por propuesta (`propose`/`proposeCommand` → `awaitOrApprove` en `internal/run/runner.go`). Una herramienta del registro con efectos y sin camino propio corre **sin aprobación** en cualquier modo. Las tres nuevas necesitan su propuesta (efecto o destino guardado en `actions.proposal`) y pasar por `awaitOrApprove`, que ya decide con su `Class` (`tools.ClassFileChange`, `tools.ClassNetwork`). El panel muestra hoy tarjetas de aprobación solo para `proposal` (parche) y `command`.


