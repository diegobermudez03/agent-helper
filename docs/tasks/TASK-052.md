# TASK-052: Carpetas grandes: ignorados, buscar por nombre y mapa de la carpeta

- Estado: Hecha (2026-12-06)
- Fase: F3-P
- Depende de: TASK-051
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que orientarse en una carpeta con miles de archivos cueste uno o dos mensajes. En la beta, `list_dir` topó en 500 entradas y las búsquedas entraron en carpetas de artefactos.

## Alcance

- **Ignorados por defecto** en `list_dir`, `search_files` y `find_files`: además de `.git` y `node_modules`, las carpetas de artefactos y entornos más comunes (`dist`, `build`, `out`, `target`, `.next`, `.nuxt`, `.venv`, `venv`, `__pycache__`, `.cache`, `coverage`, `.gradle`, `Pods`, `DerivedData`), y lo que diga el `.gitignore` de la raíz cuando la carpeta es un repositorio. `include_ignored: true` los vuelve a incluir. El resumen dice cuántas carpetas se saltaron.
- **`find_files {pattern, path?}`**: busca por nombre o glob en todo el árbol, sin el tope de profundidad de `list_dir`; devuelve rutas con tamaño.
- **Mapa de la carpeta** en el primer mensaje de cada conversación (y en el traspaso), en menos de 1,5 KB: árbol de dos niveles con conteos, qué tipo de carpeta parece (repositorio, documentos, mixta) y los archivos de reglas presentes (`AGENTS.md`, `CLAUDE.md`, `README*`, `.cursorrules`), con la indicación de leerlos antes de cambiar nada. Es genérico: no interpreta ningún lenguaje (ADR-0021).
- El mapa se guarda por proyecto y se rehace cuando cambia la carpeta o pasa un día.

## Criterios de aceptación

- [x] Pruebas de `internal/workspace`: carpeta con `node_modules`, `dist` y `.venv` llenos; las tres herramientas los saltan y lo dicen; `include_ignored` los incluye; `.gitignore` se respeta.
- [x] `find_files` encuentra un archivo a profundidad 9.
- [x] Prueba del runner: el primer mensaje trae el mapa y cabe en el tope; una carpeta vacía no añade nada.
- [x] Carpeta de prueba con 20 000 archivos: el mapa se calcula en menos de 2 s.

## Evidencia

Decisión y detalles en ADR-0018, "Protocolo v3: carpetas grandes".

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo en verde, sin archivos por formatear.
- Ignorados y `.gitignore` (`internal/workspace/ignore_test.go`): `TestIgnoredFoldersSkippedAndReported` (carpeta con `node_modules`, `dist`, `.venv` y `__pycache__` llenos: `list_dir` de un nivel y de cuatro, `search_files` y `find_files` los saltan y escriben `[skipped 4 ignored folders (…)]`; con `include_ignored` aparecen los 21 archivos), `TestGitignoreRespected` (`*.log` con `!keep.log`, `/generated/` anclado, `tmp/**`, `docs/**/draft-*.md`; sin `.git` el `.gitignore` no cuenta; `.git` nunca se busca) y `TestParseGitignore` (16 casos de la sintaxis).
- `find_files` (`TestFindFilesDeep`): encuentra `a/b/c/d/e/f/g/h/i/objetivo.yaml` (profundidad 9) sin distinguir mayúsculas; `a/**/*.yaml`, `path`, carpetas por nombre y errores. `TestFindFilesSkipsSecretsAndSymlinks`: sin secretos y sin entrar en symlinks.
- Mapa (`internal/workspace/foldermap_test.go`): repositorio con archivos de instrucciones, documentos y mixta, carpeta vacía o solo con ignorados sin mapa, 780 carpetas en menos de 1500 bytes y la carpeta personal sin entrar en sus carpetas. `TestFolderMap20000Files`: 20 000 archivos en 200 carpetas, **~0,4 s con `-race`** (tope 2 s).
- Primer mensaje por la API, como la extensión (`internal/service/foldermap_test.go`): `TestFolderMapInFirstMessage` (el primer mensaje de ChatGPT trae el mapa después del pedido, con `AGENTS.md` señalado y sin `node_modules`, y cabe en `max_message_bytes`; el mensaje siguiente no lo repite; el traspaso pedido por el usuario lo trae; un ciclo en la misma conversación no; una conversación nueva lo trae al día con un archivo nuevo; `with_summary` sigue en falso) y `TestFolderMapEmptyFolder`.
- Costo: `TestFirstMessageSize` mide 10408 bytes (+560 sobre 9848, +5,7 %): `find_files` ~250, `include_ignored` y la nota de ignorados ~150, el mapa de la carpeta de la prueba ~120 y una pista en las instrucciones. En una carpeta grande el mapa suma hasta 1,5 KB. La tarjeta del protocolo pasa a 554 bytes (14 herramientas; tope 600).
- Arreglado de paso: `TestTestsiteScriptsFollowContract` fallaba desde TASK-051 (el guion `command` pasó a cinco respuestas).
- Chrome real headless: `node scripts/extension-e2e.mjs` completo pasa (1143 comprobaciones, incluidos `bench`, `v3`, `commands` y `documents`). Una primera corrida falló una vez en `batch` (el botón "Aprobar todo" no estaba al hacer clic, justo tras aparecer el paso); `E2E_ONLY=batch` y la segunda corrida completa pasan: es intermitente y ese escenario no usa nada de esta tarea.

## Notas

- El mapa vive en una caché en memoria del motor por proyecto (no en la base): se rehace si cambia la fecha de la raíz o de una carpeta de primer nivel, o pasa un día. Lo que vio la IA queda en el contexto guardado de la ejecución.
- En la carpeta personal el mapa solo nombra el primer nivel: entrar en Documentos, Escritorio o Descargas abriría avisos de permisos de macOS antes de que la IA pida nada.
- Solo cuenta el `.gitignore` de la raíz. Medir con el banco (tareas 4 y 5, TASK-066) si el mapa ahorra mensajes de exploración.

- No incluye índice de símbolos ni referencias cruzadas (ADR-0039, decisión 8). Si el banco de TASK-048 muestra que la exploración domina los mensajes de la tarea 4 o la 5, se reabre.
