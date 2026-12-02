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
