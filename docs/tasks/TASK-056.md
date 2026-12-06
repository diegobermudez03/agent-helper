# TASK-056: MCP completo: recursos, imágenes y binarios como archivos, progreso

- Estado: Hecha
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

- [x] `cd engine && go test -race ./internal/mcp/... ./internal/service/ -run 'MCP|Resource|Binary|Progress'` con el servidor de prueba ampliado (recurso, imagen, progreso).
- [x] La imagen de prueba queda guardada con sus bytes exactos y sin cuarentena en macOS.
- [x] E2E (`E2E_ONLY=mcp` ampliado): el panel muestra el progreso y la IA lee un recurso.
- [x] Juan Diego: el servidor `everything` de ejemplo, recursos e imagen, desde el panel.

## Evidencia

2026-12-06 (ADR-0022, "Actualización 2026-12-06"; extensión 0.29.0):

- `cd engine && go test -race -count=1 ./...` y `go vet ./...` en verde; `gofmt -l .` vacío.
- `go test -race ./internal/mcp/... ./internal/service/ -run 'MCP|Resource|Binary|Progress'`: `TestResourcesFilesProgressStdio` y `TestResourcesFilesProgressHTTP` (JSON, SSE y transporte antiguo) recorren `mcp_list` con recursos, `mcp_read` de texto y de imagen, la imagen de `picture`, `linked`, `structured` y `progress` (tres notificaciones vistas en vivo y el último en el resultado). `TestMCPResourceBinaryProgress` hace lo mismo por la API: tarjeta de `mcp_read`, progreso en `runs.get` mientras corre y limpieza de `files/`.
- La imagen se guarda en `<datos>/files/<tarea>/` con sus bytes exactos (`bytes.Equal` con el PNG del servidor), modo 0600 y sin `com.apple.quarantine` (`xattr -p` falla), en `internal/mcp` y en `internal/service`. `TestBinaryBodySaved` (`internal/httpreq`): un cuerpo de 300 KB y un PNG guardados enteros, nombre de `Content-Disposition`.
- `E2E_ONLY=mcp node scripts/extension-e2e.mjs`: 52 comprobaciones; la IA lee `test://docs/readme` tras aprobar la tarjeta "Leer de un conector", el panel muestra "notas · progress: step N (N de 4)" con barra y el resultado trae `[last progress from the server: 4 of 4: step 4]`. `mcpremote`, `propose` y `catalog` siguen en verde. Capturas revisadas: tarjeta del recurso y tarjeta de progreso.
- Primer mensaje 11651 bytes (+327, `TestFirstMessageSize`); tarjeta del protocolo 586 bytes.

2026-12-06, prueba real de Juan Diego con `@modelcontextprotocol/server-everything` desde el panel, en un chat real con una conversación nueva:

- `mcp_list` listó los recursos (siete documentos Markdown estáticos y una colección JSON dinámica).
- `mcp_read` de texto: un documento Markdown y un recurso dinámico de texto plano, con su contenido.
- `mcp_read` binario: un recurso `application/octet-stream` de 55 bytes guardado como `<datos>/files/<tarea>/<acción>-1-2.bin`.
- `mcp_call get-tiny-image`: PNG de ~1 KB guardado como `<datos>/files/<tarea>/<acción>-1-file.png`.
- `mcp_call trigger-long-running-operation` (2 pasos, 2 s): terminó y el resultado trajo el último progreso ("2 of 2").

## Notas

- Enseñar la imagen a un modelo con visión (subirla al chat) queda fuera: ver "Después" en el roadmap.
