# TASK-038: Deshacer los cambios de una tarea y borrar a la papelera

- Estado: Hecha (macOS; Windows pendiente en TASK-046)
- Fase: F3 (antes de TASK-017)
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que una persona no técnica pueda volver atrás. Hoy `delete_path` borra para siempre y `apply_patch`/`move_path` no guardan el estado anterior. Con "Aceptar cambios" o "Sin preguntar", tarde o temprano se aprueba algo no deseado.

## Alcance

- Antes de cada cambio de archivo hecho por las herramientas del motor (`apply_patch`, `delete_path`, `move_path`), el motor guarda lo necesario para revertirlo (copia del archivo o carpeta anterior) en su carpeta de datos, por tarea, con tope de tamaño y limpieza por antigüedad.
- Panel: "Deshacer los cambios de esta tarea" en cada ciclo terminado, con la lista de lo que se va a revertir; si un archivo cambió después (por el usuario o por otra tarea), se avisa y no se pisa sin confirmar.
- Borrar va a la papelera del sistema (macOS: Papelera; Windows: Papelera de reciclaje) cuando se pueda; si no, la copia del motor permite deshacer.
- Límite claro: lo que haga un comando de terminal (`run_command`) no se puede deshacer; la tarjeta de aprobación de comandos ya lo dice, y el panel lo recuerda al deshacer.

## Criterios de aceptación

- [x] Pruebas del motor: deshacer un parche, un archivo nuevo, un borrado (archivo y carpeta) y un movimiento; conflicto si el archivo cambió después; tope de tamaño; secretos nunca copiados fuera de su sitio.
- [x] E2E: aprobar un cambio y un borrado, deshacer la tarea desde el panel, los archivos vuelven.
- [ ] Funciona en macOS y en Windows: macOS hecho; Windows (papelera con `SHFileOperationW`, enlaces sin permiso) queda en TASK-046.
- [x] ADR: [ADR-0028](../adr/0028-deshacer-y-papelera.md).

## Evidencia

2026-12-03, macOS 26.1 arm64:

- `cd engine && go test -race -count=1 ./... && go vet ./... && gofmt -l .` → todo `ok`, sin salida de vet ni gofmt. `GOOS=windows go vet ./internal/workspace/ ./internal/trash/ ./internal/store/ ./api/` → sin errores.
- Pruebas nuevas del motor:
  - `internal/workspace/undo_test.go`: `TestUndoAllKinds` (dos parches al mismo archivo, archivo nuevo con carpetas, borrado de archivo con permisos 0600, de carpeta con un enlace, movimiento; todo vuelve, sin temporales; repetir deshacer da "ya está como antes"), `TestUndoConflicts` (sin force no pisa; con force pisa, guarda copia en `replaced` y manda a la papelera), `TestUndoChainBrokenByCommand`, `TestUndoFollowsMoves`, `TestUndoTooLarge` (sin copia, en la papelera, "lost"), `TestUndoWithoutTrash`, `TestUndoNeverCopiesSecrets`, `TestUndoNeedsAction`, `TestPruneUndo`.
  - `internal/service/undo_test.go`: `TestUndoTaskOverSocket` (tarea en "Sin preguntar" que parchea, crea, borra y mueve; vista previa, conflicto → código `conflict` sin cambios, `force` → todo vuelve, segunda vez → `wrong_state`, el resumen del proyecto lo dice), `TestUndoNeedsAFinishedTask`.
  - `internal/store/migrate_test.go`: `TestMigrationFromV9AddsUndo` (esquema 9 → 10 con datos; una tarea se marca deshecha una sola vez, una en curso no).
  - `internal/trash`: `AGENTD_TEST_REAL_TRASH=1 go test -run RealTrash ./internal/trash/` → `PASS` con la Papelera real de macOS (`/usr/bin/trash`); el archivo de prueba se quitó luego de `~/.Trash` por nombre.
- Chrome real: `E2E_ONLY=undo node scripts/extension-e2e.mjs` → `extension e2e: passed` (~1 min): se aprueban en el panel un cambio, un archivo nuevo, un borrado y un comando; el usuario edita el archivo nuevo; "Deshacer los cambios de esta tarea" lista los tres cambios (el editado como "cambió después de la tarea"), recuerda que el comando no se deshace y pide "Deshacer de todos modos"; los archivos vuelven, lo del comando se queda y el ciclo dice "Deshiciste los cambios de archivos de esta tarea (3 cambios revertidos)". Un clic de script no abre la tarjeta. `E2E_ONLY=effects` sigue en verde con el aviso nuevo de la tarjeta de borrar.
- App: `cd desktop && go test -race .` → `ok`; bindings regenerados y `pnpm exec tsc --noEmit` sin errores.

## Notas
