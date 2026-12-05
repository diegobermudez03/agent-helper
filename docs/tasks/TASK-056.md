# TASK-056: MCP completo: recursos, imágenes y binarios como archivos, progreso

- Estado: Pendiente
- Fase: F3-P
- Depende de: TASK-055
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Cubrir lo que la beta encontró a medias en los conectores: un recurso llegó como enlace que no se podía abrir, una imagen como descripción, y el progreso de una operación larga se perdió.

## Alcance

- **Recursos**: `mcp_list` muestra si un servidor tiene recursos; `mcp_read {server, uri}` lee uno (`resources/read`). Los enlaces a recursos que devuelve una herramienta dicen cómo leerlos.
- **Imágenes y binarios**: el contenido que no es texto (de un conector o de `http_request`) se guarda en `<carpeta de datos>/files/<tarea>/` y el resultado trae tipo, tamaño y una ruta que la IA puede usar con `run_command` o mover a la carpeta del proyecto con aprobación. Entran en la limpieza de datos de la tarea.
- **Progreso**: las notificaciones de progreso del servidor se ven en el panel mientras la llamada corre y el resultado incluye la última.
- **Resultados estructurados**: `structuredContent` llega como JSON aparte del texto.
- Todo resultado de conector sigue marcado como externo (ADR-0029).

## Criterios de aceptación

- [ ] `cd engine && go test -race ./internal/mcp/... ./internal/service/ -run 'MCP|Resource|Binary|Progress'` con el servidor de prueba ampliado (recurso, imagen, progreso).
- [ ] La imagen de prueba queda guardada con sus bytes exactos y sin cuarentena en macOS.
- [ ] E2E (`E2E_ONLY=mcp` ampliado): el panel muestra el progreso y la IA lee un recurso.
- [ ] Juan Diego: el servidor `everything` de ejemplo, recursos e imagen, desde el panel.

## Evidencia

## Notas

- Enseñar la imagen a un modelo con visión (subirla al chat) queda fuera: ver "Después" en el roadmap.
