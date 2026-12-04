# TASK-037: Adjuntar archivos desde el panel

- Estado: Hecha en macOS (Windows: diálogo en TASK-044, E2E en TASK-045)
- Fase: F3
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio (permisos fuera de la carpeta del proyecto)

## Objetivo

Pedido de Juan Diego (2026-12-03): que el usuario elija un archivo con un botón en el panel en vez de escribir su ruta, y que al chat llegue la referencia para que la IA lo lea con sus herramientas. Una persona no técnica no sabe escribir `Downloads/tesis.pdf`.

## Alcance

- Botón "Adjuntar archivo" junto al cuadro del panel: abre el diálogo de archivos de macOS desde el host (como `host.pick_folder`, ADR-0015) y devuelve la ruta real. Varios archivos por mensaje. El panel los muestra como fichas que se pueden quitar antes de enviar.
- El mensaje al chat lleva la referencia de cada adjunto (ruta tal como la ve la IA, tipo y tamaño); la IA lo lee con `read_file`. No se usa la subida nativa del sitio (ADR-0018: pocas subidas al día en los planes gratis).
- Si el archivo está dentro de la carpeta del proyecto: su ruta relativa. Si está fuera: el motor autoriza **solo ese archivo** (no su carpeta) para la tarea y el proyecto, con lectura libre y escritura con aprobación como cualquier cambio; la lista de secretos y las zonas sensibles siguen aplicando. Quitar el adjunto quita el permiso.
- Arrastrar y soltar en el panel: Chrome no da la ruta del archivo soltado; queda fuera o, si se hace, como copia en una carpeta del proyecto (decidir en el ADR).

## Criterios de aceptación

- [x] Pruebas del motor: un adjunto fuera de la carpeta se lee y se cambia con aprobación; otro archivo de esa misma carpeta sigue fuera de alcance; un adjunto que es un secreto o un enlace que sale se rechaza.
- [x] E2E en Chrome real (selector de archivos simulado como `AGENT_HELPER_PICKER`): adjuntar un PDF de fuera de la carpeta, la IA lo lee y escribe un resumen.
- [x] ADR con el modelo de permisos de los adjuntos (ADR-0033).

## Evidencia

2026-12-03, macOS 26.1:

- `cd engine && go test -race ./internal/workspace/ ./internal/store/ ./internal/service/ ./internal/nmhost/ ./cmd/agentd-host/ -run 'Attach|V11|Pick'` → ok. Cubre:
  - `TestAttachedReadAndPatch`: `@attached/notas.txt` se lee (sin ruta absoluta en la salida), se busca, se parchea y se deshace; sin restos junto al archivo.
  - `TestAttachedOnlyThatFile`: el vecino, `..`, subrutas, `list_dir`, crear un hermano, borrar y mover se rechazan; si el adjunto pasa a ser un enlace (a un vecino o al proyecto), `outside_root`. Mutación: sin la regla de `resolve`, la prueba falla.
  - `TestCheckAttachment`: secretos (`*.key`, `.aws`, `.config`, `~/Library/Cookies`, `.env` en iCloud), enlaces, carpetas, rutas relativas o con salto de línea se rechazan; iCloud Drive y archivos fuera de la personal se aceptan; dentro del proyecto da la ruta relativa.
  - `TestAttachmentsOverAPI` (motor por socket): `check_files` no autoriza; un secreto o un enlace hacen fallar `runs.start` sin dejar permisos; con `notas.txt` de fuera y `main.go` del proyecto, el objetivo para la IA lleva la lista sin rutas reales, `api.Run` la separa, la IA lee el adjunto, no el vecino, el parche espera aprobación y escribe al aprobar, `run_command` lee `$ATTACHED_1`; `projects.detach` quita el permiso en la tarea siguiente.
  - `TestMigrationFromV11AddsAttachments`, `TestPickFiles`, `TestPickFilesFromEnv`.
- `cd engine && go test -race ./... && go vet ./... && gofmt -l .` → ok. `desktop`: `go test -race .` y `tsc --noEmit` → ok (bindings regenerados).
- `E2E_ONLY=attach node scripts/extension-e2e.mjs` → passed (~30 s): fichas desde el diálogo simulado, `clave.pem` rechazada, quitar una ficha, mensaje con `- "@attached/tesis.pdf" (PDF, …` y sin la ruta real, la IA lee el PDF y no el vecino, `resumen.md` escrito tras aprobar, ficha bajo el mensaje enviado, lista en Permisos y "Quitar", y un script de contenido no puede adjuntar un archivo no elegido ni abrir el diálogo (`not_allowed`). Capturas revisadas (fichas y Permisos).
- Batería completa `caffeinate -i node scripts/extension-e2e.mjs` → passed (737 comprobaciones), sin regresiones.

## Notas

- Falta la prueba en el Chrome de Juan Diego: el diálogo real de `osascript` (`choose file` con selección múltiple) al frente, y un adjunto de Descargas o iCloud Drive.
