# TASK-020: Panel lateral de Chrome como chat paralelo

- Estado: Pendiente
- Fase: F2
- Depende de: TASK-019
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Mover la interfaz a `chrome.sidePanel`: el usuario escribe ahí, ve los pasos intermedios como procesamiento plegable, aprueba cambios y recibe la respuesta final (ADR-0016).

## Alcance

- Panel por pestaña del proveedor; proyecto y directorio elegibles desde el panel.
- Compositor que lleva el mensaje al chat del proveedor con las instrucciones del protocolo.
- Pasos intermedios plegables bajo la respuesta final; diffs con aprobar/rechazar en el panel.
- Reconocer una conversación compatible por sus marcas y volver a mostrarla.
- Retirar el panel flotante de ADR-0014/0015 (o dejarlo solo como indicador mínimo en la página).

## Criterios de aceptación

- [ ] E2E contra el sitio de pruebas: escribir en el panel, ver pasos, aprobar un cambio y recibir la respuesta final.
- [ ] Recargar la pestaña o volver a la conversación reconstruye el chat en el panel.

## Evidencia

## Notas

- Base de TASK-019 (ADR-0018): cada mensaje del motor empieza con `[agent-helper:2 run=<id> step=<n>]` (regex en el ADR); step=1 es el mensaje del usuario, el resto son pasos intermedios; la respuesta que cierra el ciclo trae `"type":"final"`. Pasar `runs.start {fresh_conversation: true}` si la conversación no tiene marcas (como hace hoy `content.js`). Mostrar `Run.memory_proposal` (memoria que la IA propuso y no se guardó porque el usuario la editó) con opción de aceptarla (`projects.set_memory` con la revisión actual). Tras `runs.message_too_long`, volver a escribir el texto pendiente aunque el paso no cambie (hoy: `tab.insertedStep = null`). El estado de página `too_long` lo dan los adaptadores.
