# TASK-020: Panel lateral de Chrome como chat paralelo

- Estado: Hecha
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

- [x] E2E contra el sitio de pruebas: escribir en el panel, ver pasos, aprobar un cambio y recibir la respuesta final.
- [x] Recargar la pestaña o volver a la conversación reconstruye el chat en el panel.

## Evidencia

Decisiones en [ADR-0019](../adr/0019-panel-lateral.md): el controlador sigue en el script de contenido; el panel (`extension/agent-helper/sidepanel/`) es la vista y habla con él por un puerto; en la página queda un indicador sin controles (`content/indicator.js`); `content/panel.js` (panel flotante) se retiró.

- `node scripts/extension-e2e.mjs` → `extension e2e: passed` (240 comprobaciones, ~5 min, tres corridas, 2026-12-01). Cubre:
  - variantes a, b y c: la pestaña tiene su panel (`sidePanel.getOptions`), crear proyecto (carpeta personal por defecto) y elegir carpeta con el diálogo, escribir en el panel, el mensaje llega al cuadro con la marca, nada se envía sin el clic del usuario, aprobación en el panel (un `.click()` de script no aprueba), respuesta final como mensaje y pasos plegados ("Procesamiento: 2 pasos, 2 acciones");
  - recargar antes de enviar (reinsertar desde el panel) y después de terminar (el chat sigue); la misma conversación en otra pestaña, con los mensajes dibujados 2 s tarde, reconstruye chat y proyecto por las marcas; el siguiente mensaje sigue en el mismo chat con el recordatorio corto; otra conversación sin marcas empieza un chat vacío en el mismo proyecto;
  - mensaje demasiado largo (`runs.message_too_long`), memoria guardada por la respuesta final y memoria propuesta tras una edición del usuario, aceptada desde el panel;
  - interfaz desconocida, sin sesión y límite (no deja enviar), ejecución esperando texto en una página desconocida (no escribe nada; se cancela desde el panel), ruta escrita a mano, diagnóstico sin texto de la conversación;
  - mismo proyecto desde dos chats: historial, "Ver acciones", resumen ofrecido y copiado.
- `E2E_SHOTS=<carpeta>` guarda capturas del panel (revisadas: sin proyecto, aprobación, terminada, reconstruida, memoria propuesta, historial).
- `node scripts/kit-e2e.mjs` → `kit e2e: passed` (el kit lleva `sidepanel/` y todos los scripts de contenido).
- `node scripts/testsite-e2e.mjs` → passed (sitio con `?conv=`, `?script=`, `?render=`).
- Pendiente de revisión manual de Juan Diego: abrir el panel con el ícono de la extensión en Chrome real (headless no muestra paneles laterales).

## Notas

- Sitio de pruebas: `?conv=<id>` guarda la conversación (recargas y otras pestañas), `?script=<nombre>` usa `testsite/scripts/<nombre>.json` (p. ej. `memory`), `?render=<ms>` dibuja tarde la conversación guardada.

- Base de TASK-019 (ADR-0018): cada mensaje del motor empieza con `[agent-helper:2 run=<id> step=<n>]` (regex en el ADR); step=1 es el mensaje del usuario, el resto son pasos intermedios; la respuesta que cierra el ciclo trae `"type":"final"`. Pasar `runs.start {fresh_conversation: true}` si la conversación no tiene marcas (como hace hoy `content.js`). Mostrar `Run.memory_proposal` (memoria que la IA propuso y no se guardó porque el usuario la editó) con opción de aceptarla (`projects.set_memory` con la revisión actual). Tras `runs.message_too_long`, volver a escribir el texto pendiente aunque el paso no cambie (hoy: `tab.insertedStep = null`). El estado de página `too_long` lo dan los adaptadores.
