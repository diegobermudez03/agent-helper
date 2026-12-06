# TASK-057: Catálogo de conectores para trabajo de oficina

- Estado: Hecha en código (conexión real de las entradas nuevas: Juan Diego)
- Fase: F3-P
- Depende de: TASK-055
- Modelo sugerido: Opus, esfuerzo medio (investigación con búsqueda web)

## Objetivo

Que el catálogo responda a lo que pide un empleado de oficina. La beta preguntó por Canva, Google Drive, correo, mensajería de la empresa y un panel de registros; el catálogo actual (Notion, Linear, Sentry, Context7, Fetch) no cubre ninguno.

## Alcance

- Investigación en `docs/research/conectores-oficina.md`, con fecha y fuentes primarias: qué servidores MCP oficiales existen hoy para correo y calendario (Google, Microsoft), almacenamiento (Drive, OneDrive), diseño (Canva), mensajería (Slack, Teams), tareas (Notion, Asana, Trello) y cuáles cumplen los tres criterios del brief: tarea cotidiana demostrable desde instalación nueva, inicio de sesión que entiende una persona no técnica (OAuth con registro dinámico, sin crear una "app" ni pegar claves), y disponible para cuentas personales o gratuitas.
- Para cada candidato: URL, quién lo publica, qué datos ve, qué pide, términos, y resultado de una conexión real hecha por Juan Diego.
- Entradas nuevas en `sidepanel/catalog.js` solo para los que pasen los tres criterios; el resto queda en el documento con el motivo.
- Cuando un servicio muy pedido no tenga servidor oficial utilizable, decirlo en el catálogo ("aún no disponible") en vez de callarlo, para que la IA no lo prometa.

## Criterios de aceptación

- [x] Documento de investigación con al menos correo, calendario, almacenamiento, diseño y mensajería evaluados.
- [ ] Cada entrada nueva conectada y usada una vez por Juan Diego desde el panel.
- [x] `E2E_ONLY=catalog` en verde con el catálogo ampliado.

## Evidencia

2026-12-06 (ADR-0037, "Actualización 2026-12-06"; extensión 0.30.0, sin cambio de esquema ni de `ipc.ProtocolVersion`):

- Investigación en [docs/research/conectores-oficina.md](../research/conectores-oficina.md): sondeo directo de 21 servidores (metadatos de OAuth, sin registrar nada) y documentación oficial de cada uno. Correo, calendario y almacenamiento de Google y Microsoft, Slack, Asana, Dropbox y Box no cumplen el criterio de inicio de sesión sencillo.
- Catálogo (`engine/internal/connectors/catalog.json`; la lista pasó al motor con TASK-055, no está en `sidepanel/catalog.js`): entradas nuevas para Canva, Trello, Todoist y Miro, todas remotas con inicio de sesión. Sentry suma "logs" y "registros" a sus palabras de búsqueda.
- "Aún no disponible" (`engine/internal/connectors/unavailable.json`): Google (Gmail, Calendar, Drive), Microsoft (Outlook, Teams, OneDrive), Slack, Asana, Dropbox y Box, cada uno con su motivo. `mcp_search` los devuelve marcados `NOT AVAILABLE` con la orden de no prometerlos; `mcp_propose` los rechaza con el motivo; `mcp.catalog` trae `unavailable` y el panel los lista al final del catálogo, sin botón de añadir. Las palabras de menos de tres letras ya no cuentan en la búsqueda del catálogo.
- Panel: los enlaces fuera de las respuestas usan el color de acento (en tema oscuro salían casi invisibles).
- Pruebas: `cd engine && go test -race ./...`, `go vet ./...` y `gofmt -l .` limpios (`TestUnavailable` nuevo; `TestSearchAndProposeFromRegistry` comprueba `unavailable` en `mcp.catalog`). `E2E_ONLY=catalog node scripts/extension-e2e.mjs` pasa: trae los cuatro de oficina, la sección de no disponibles con Google, Microsoft y Slack, sin botón de añadir; capturas `43-catalogo` y `43b-catalogo-no-disponibles` revisadas.
- Todas las URL de documentación del catálogo y de la lista de no disponibles responden 200 (comprobado con curl el 2026-12-06).
- Sin cambio en las instrucciones ni en la tarjeta del protocolo: la descripción de las herramientas no cambia, solo su resultado.

Pendiente de Juan Diego: conectar y usar una vez cada entrada nueva desde el panel (Canva, Trello, Todoist, Miro). Si el servidor rechaza el registro del motor, la entrada pasa a `unavailable.json` con el motivo. Canva es la más dudosa (su guía para desarrolladores habla de crear una app).

## Notas

- Sin búsqueda desde la sesión, no afirmar que un servidor existe: los datos de entrenamiento pueden estar viejos. Verificar cada URL.
- Si casi ninguno cumple el criterio de inicio de sesión sencillo, es un dato para la decisión D8 (a quién se le vende primero): anotarlo.
