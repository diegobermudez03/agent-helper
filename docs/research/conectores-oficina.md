# Conectores para trabajo de oficina (TASK-057)

Consultado el 2026-12-06. Dos fuentes por servicio:

1. **Sondeo directo del servidor** desde la sesión: un `initialize` sin credenciales y la lectura de los metadatos públicos de OAuth (recurso protegido, RFC 9728, y servidor de autorización, RFC 8414). Así se ve si el servidor existe y si anuncia **registro dinámico de cliente** (`registration_endpoint`, RFC 7591), que es lo que usa el motor para iniciar sesión sin que nadie cree una "app" (ADR-0036). Solo peticiones de lectura; no se registró ningún cliente.
2. **Documentación oficial del publicador**, enlazada en cada fila. Donde no se pudo leer, se dice.

## Criterios (brief de la ficha)

1. Tarea cotidiana demostrable desde una instalación nueva.
2. Inicio de sesión que entiende una persona no técnica: OAuth con registro dinámico, sin crear una "app" ni pegar claves.
3. Disponible para cuentas personales o gratuitas.

**Que un servidor anuncie registro dinámico no garantiza que lo acepte.** Dropbox lo anuncia, pero su ayuda dice que solo vale "para un conjunto de clientes de confianza". Asana tuvo quejas en su foro por URI de redirección rechazadas. El motor se registra con una redirección a `127.0.0.1`. Lo que de verdad decide el criterio 2 es la conexión real de Juan Diego desde el panel (pendiente en cada entrada nueva).

## Resultado

### Entran al catálogo (pendientes de la conexión real)

| Servicio | URL del servidor | Publica | Sondeo | Cuentas gratuitas | Documentación |
|---|---|---|---|---|---|
| Canva | `https://mcp.canva.com/mcp` | Canva | Registro dinámico y CIMD en `mcp.canva.com` | No confirmado (la ayuda para usuarios devolvió 403 desde la sesión) | [canva.dev/docs/mcp](https://www.canva.dev/docs/mcp/). Ojo: la guía para desarrolladores habla de crear una app en el portal de Canva y también da como obsoleto el registro dinámico a favor de CIMD. Si la conexión real falla, Canva sale del catálogo y pasa a "aún no disponible". |
| Trello | `https://mcp.trello.com/v1` | Atlassian | Registro dinámico en `auth.atlassian.com` y CIMD | Sí: "Trello MCP works with all Trello plans" | [support.atlassian.com](https://support.atlassian.com/trello/docs/connect-trello-to-ai-assistants-with-trello-mcp/). Permite añadir la URL a mano en cualquier cliente. El administrador de una organización puede bloquear dominios de clientes. |
| Todoist | `https://ai.todoist.net/mcp` | Doist | Registro dinámico y CIMD en `todoist.com` | No lo dice | [GitHub Doist/todoist-ai](https://github.com/Doist/todoist-ai): servidor alojado por Todoist, inicio de sesión en el navegador, "no API key". |
| Miro | `https://mcp.miro.com/` | Miro | Registro dinámico | Sí: "works for all Miro plans, even free teams" | [developers.miro.com](https://developers.miro.com/docs/miro-mcp). El conector ve un solo equipo, elegido al iniciar sesión. Tiene límites de uso diarios. |

Notion ya estaba en el catálogo (registro dinámico y CIMD confirmados en el sondeo).

### No pasan: "aún no disponible" en el catálogo

Se muestran en el panel con el motivo, y `mcp_search` los devuelve marcados `NOT AVAILABLE` para que la IA no los prometa.

| Servicio | Por qué no | Fuente |
|---|---|---|
| Gmail, Google Calendar, Google Drive (y Docs, Sheets, Slides, Chat, Tasks) | Hay servidores oficiales de Google (`gmailmcp.googleapis.com/mcp/v1`, `drivemcp…`, `calendarmcp…`), pero Google "doesn't expose an RFC 7591 Dynamic Client Registration endpoint": hay que crear un cliente OAuth en un proyecto de Google Cloud. El sondeo lo confirma: `accounts.google.com` no tiene `registration_endpoint`. Falla el criterio 2. | [developers.google.com](https://developers.google.com/workspace/guides/configure-mcp-servers) |
| Outlook, Teams, OneDrive | Los servidores oficiales de Microsoft (Agent 365) están en vista previa y los aprueba el administrador del tenant de Microsoft 365. Los servidores por producto (Mail, Calendar, OneDrive, Teams…) figuran como heredados. No hay vía para una cuenta personal. Fallan los criterios 2 y 3. | [learn.microsoft.com](https://learn.microsoft.com/en-us/microsoft-agent-365/tooling-servers-overview) |
| Slack | `https://mcp.slack.com/mcp`: "We do not support … Dynamic Client Registration". Además, "Only directory-published apps or internal apps may use MCP". El sondeo lo confirma. | [docs.slack.dev](https://docs.slack.dev/ai/mcp-server/) |
| Asana | `https://mcp.asana.com/v2/mcp`: la V2 no admite registro dinámico, hay que crear una app en la consola de desarrolladores. El sondeo lo confirma. | [developers.asana.com](https://developers.asana.com/docs/integrating-with-asanas-mcp-server) |
| Dropbox | `https://mcp.dropbox.com/mcp`: anuncia registro dinámico, pero solo para clientes de confianza (Claude, ChatGPT, Cursor…). Los demás necesitan una app de Dropbox. | [help.dropbox.com](https://help.dropbox.com/integrations/connect-dropbox-mcp-server) |
| Box | `https://mcp.box.com`: su servidor de autorización (`api.box.com`) no anuncia registro dinámico. | [developer.box.com](https://developer.box.com/guides/box-mcp/) y el sondeo |

### Candidatos para una revisión siguiente (no entran todavía)

Anuncian registro dinámico en el sondeo, pero no se leyó su documentación oficial (bloqueada desde la sesión o no encontrada). No entran hasta revisar sus términos.

| Servicio | URL | Nota |
|---|---|---|
| monday.com | `https://mcp.monday.com/mcp` | Registro dinámico y CIMD. Gestión de tareas muy usada en oficinas. |
| Airtable | `https://mcp.airtable.com/mcp` | Registro dinámico y CIMD. |
| Atlassian Rovo (Jira, Confluence) | `https://mcp.atlassian.com/v1/mcp` | Registro dinámico. Más de equipos técnicos que de oficina. |
| Figma | `https://mcp.figma.com/mcp` | Anuncia registro en `api.figma.com/v1/oauth/mcp/register`; no se encontró qué clientes acepta. |
| Gamma (presentaciones) | `https://mcp.gamma.app/mcp` | Registro dinámico. |
| **Zapier** | `https://mcp.zapier.com` | Registro dinámico. Es **la única vía encontrada a Gmail, Google Calendar, Outlook y Slack con una cuenta personal**: Zapier conecta esos servicios con sus propias apps aprobadas. Pero los datos pasan por un tercero, y la página de Zapier dice que desde el 5 de enero de 2027 cada llamada gasta una tarea del plan (gratis hasta entonces). Es una decisión de Juan Diego (cuenta externa y costo para el usuario), no de catálogo. |

Sin registro dinámico según el sondeo: HubSpot (`mcp.hubspot.com`) y Zoom (`mcp.zoom.us`). ClickUp (`mcp.clickup.com`) no respondió.

### "Panel de registros"

La beta pidió un panel de registros. Sentry ya está en el catálogo (errores y eventos de aplicaciones; se le añadieron las palabras "logs" y "registros" para que `mcp_search` lo encuentre). Grafana y Datadog no se evaluaron: son de equipos técnicos con una organización propia, no de un empleado de oficina.

## Para la decisión D8 (a quién se le vende primero)

De lo que pidió la beta (Canva, Google Drive, correo, mensajería de la empresa, panel de registros), **solo Canva (por confirmar) y Sentry se pueden conectar con un inicio de sesión sencillo**. Correo, calendario, almacenamiento de Google o Microsoft y mensajería de empresa (Slack, Teams) no se pueden hoy:

- Google y Microsoft exigen un cliente propio o un administrador.
- Slack y Dropbox solo aceptan clientes de una lista.

Esto pesa a favor de la recomendación de D8 (primero quien ya paga un plan y trabaja con archivos de su equipo). Para un empleado de oficina, el valor está en los archivos locales (Word, Excel, PDF, que ya se manejan) más que en los conectores. Abrir el correo exigiría una de estas vías:

- **CIMD** (Client ID Metadata Document): el `client_id` es una URL https con un JSON que describe la app. Lo anuncian Canva, Trello, Todoist, monday, Airtable y Notion; Google y Slack no. Solo serviría si un servicio de correo lo adopta, y exige publicar ese JSON en una dirección fija (p. ej. GitHub Pages; revisar contra ADR-0003).
- **Zapier como intermediario** (decisión de Juan Diego, ver arriba).
- **Pedir a Google la verificación de una app propia**: proceso largo, con auditoría de seguridad para los permisos de Gmail. No se recomienda ahora.
