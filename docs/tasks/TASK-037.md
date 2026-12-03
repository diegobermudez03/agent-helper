# TASK-037: Adjuntar archivos desde el panel

- Estado: Pendiente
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

- [ ] Pruebas del motor: un adjunto fuera de la carpeta se lee y se cambia con aprobación; otro archivo de esa misma carpeta sigue fuera de alcance; un adjunto que es un secreto o un enlace que sale se rechaza.
- [ ] E2E en Chrome real (selector de archivos simulado como `AGENT_HELPER_PICKER`): adjuntar un PDF de fuera de la carpeta, la IA lo lee y escribe un resumen.
- [ ] ADR con el modelo de permisos de los adjuntos.

## Evidencia

## Notas
