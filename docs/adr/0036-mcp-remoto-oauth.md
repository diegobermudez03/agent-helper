# ADR-0036: Conectores MCP remotos (HTTP) con inicio de sesión OAuth

- Fecha: 2026-12-05
- Estado: Aceptada (diseño de Claude dentro del alcance de TASK-035). Amplía ADR-0022.

## Contexto

ADR-0022 dejó los conectores en servidores locales (stdio), que casi siempre necesitan Node o Python y a veces una clave pegada a mano. Una persona no técnica no hace eso. Los servicios grandes publican servidores MCP **remotos**: una URL a la que el cliente se conecta, y el usuario entra con su cuenta en el navegador (OAuth). Quedaban por decidir: qué transportes, cómo se hace el inicio de sesión desde una extensión de Chrome con el motor en segundo plano, dónde viven los tokens, qué ve la IA cuando falta la sesión y qué se protege.

## Decisión

### Transportes

- **Streamable HTTP** (MCP 2025-03-26 en adelante): cada mensaje es un POST al endpoint con `Accept: application/json, text/event-stream`. La respuesta llega como JSON o como flujo de eventos (que puede traer antes notificaciones o peticiones del servidor, como `ping`). Se respeta la sesión (`Mcp-Session-Id`) y se manda `MCP-Protocol-Version` tras el saludo. Un 404 con sesión = sesión terminada: el cliente queda cerrado y el `Manager` repite **una vez** con una sesión nueva (la petición no llegó a hacerse). Al cerrar se manda `DELETE`.
- **HTTP+SSE antiguo** (2024-11-05) como respaldo: si el POST del saludo recibe 400, 404 o 405, se abre el flujo GET y se espera su evento `endpoint` (que debe ser del mismo origen). `"type": "sse"` en la configuración lo usa directamente.
- El cliente **no** abre el flujo GET de mensajes del servidor en streamable HTTP: lo que el servidor mande fuera de una respuesta (p. ej. `tools/list_changed`) se pierde; la lista se renueva al reabrir el servidor (10 min sin uso, o al probarlo). Mismos plazos, topes de mensaje (16 MB) y cancelación (`notifications/cancelled`, y además se corta la petición HTTP) que en stdio. La descripción de `mcp_list`/`mcp_call` no cambia: el prompt del protocolo v2 tampoco.
- El código separa el cliente (JSON-RPC, peticiones, herramientas) del transporte: `internal/mcp/stdio.go` y `internal/mcp/http.go`.

### Inicio de sesión (especificación de autorización de MCP)

- Un 401 del servidor (o un 403 `insufficient_scope`) es `mcp.AuthError`, con la URL de metadatos y los permisos de `WWW-Authenticate`.
- `internal/oauth` hace el resto: metadatos del recurso protegido (RFC 9728, primero la URL del 401, luego `/.well-known/oauth-protected-resource<ruta>` y sin ruta), metadatos del servidor de autorización (RFC 8414 y OpenID Connect, con las variantes con ruta), **registro dinámico** (RFC 7591) como cliente público (`token_endpoint_auth_method: none`), autorización con **PKCE S256** y `resource` (RFC 8707), intercambio, refresco y revocación (RFC 7009). Sin metadatos del recurso se usa el comportamiento de 2025-03-26 (el origen hace de servidor de autorización, con rutas por defecto si tampoco publica metadatos).
- **La redirección vuelve al motor** en `http://127.0.0.1:<puerto>/callback` (RFC 8252). `mcp.connect` abre el puerto, registra el cliente con esa redirección y devuelve la página de inicio de sesión; **el panel** la abre en una pestaña (`chrome.tabs.create`). El puerto atiende una sola redirección con el `state` correcto (las demás se rechazan), cambia el código por los tokens, muestra una página "Listo" (o el error) y deja de escuchar; si nadie termina, se cierra a los 10 min. El panel pregunta a `mcp.list` cada 1,5 s mientras hay un inicio pendiente y, al terminar, prueba el conector. Se vuelve a usar el puerto del cliente ya registrado si está libre; si no, otro puerto y un registro nuevo.
- Sin registro dinámico, el conector **aún no se puede conectar** (error claro). Los clientes registrados a mano (id y secreto del usuario o de un catálogo) quedan para TASK-036 si un conector lo necesita.
- Alternativa descartada: `chrome.identity.launchWebAuthFlow` con redirección a `https://<id>.chromiumapp.org/`. Pide otro permiso, abre una ventana aparte y deja el código en la extensión, que tendría que pasarlo al motor; la redirección local es lo que esperan los servidores MCP (es lo que hacen los clientes de escritorio).

### Tokens

- La sesión de cada servidor es **un elemento del llavero** (`mcp-oauth/<id del servidor>`): cliente registrado, endpoints, recurso, tokens, vencimiento y la URL del servidor para la que vale. Nunca va a la base, al panel ni al registro. El servicio guarda una copia en memoria para no lanzar `security` en cada petición.
- El transporte pide el token en cada petición (`mcp.TokenSource`): si vence en menos de 1 min se renueva antes; ante un 401 se renueva una vez y se repite. Si el refresco responde `invalid_grant` (o similar), la sesión queda **vencida** (`expired`): se borran los tokens, se conserva el cliente, y el panel pide "Iniciar sesión otra vez". Un fallo de red no vence la sesión.
- El token solo va a la URL del servidor (y al endpoint del transporte antiguo, del mismo origen); el cliente HTTP **rechaza redirecciones a otro origen**. Cambiar la URL de un conector o quitarlo **borra su sesión**; una sesión guardada para otra URL no se usa.
- **Desconectar** pide al servidor que invalide el token de refresco (si publica `revocation_endpoint`) y lo borra.
- `security -i` rechaza líneas de más de ~4 KB, y los tokens suelen pasar de 2 KB: el llavero guarda los valores largos **en partes** (`<clave>`, `<clave>#1`…), lo que también arregla los secretos MCP de más de ~2 KB.

### Qué se comprueba

- URLs de servidores y de servidores de autorización: `https`, o `http` solo en esta máquina (servidores de prueba o locales), sin usuario ni fragmento. Un servidor remoto **no** puede mandar el inicio de sesión ni el intercambio de tokens a `localhost`. El recurso de los metadatos debe ser del mismo origen que el servidor y el `issuer`, el que se pidió. Si el servidor declara métodos PKCE y no incluye S256, se rechaza.
- El panel solo abre páginas `https:` (o `http:` en esta máquina). `mcp.connect` y `mcp.disconnect` solo los acepta el service worker desde el panel (como `mcp.save`).
- El registro del motor cita con `%q` los errores (pueden nombrar el host del servicio) para que el informe de soporte los borre.

### Configuración y vista

- `mcp_servers` gana `transport` (`stdio`, `http`, `sse`), `url` y `headers` (migración 0014). En un remoto, `secret_names` son **cabeceras** secretas (una clave de API en `Authorization`, por ejemplo), en el llavero como los secretos de stdio.
- `api.MCPServer` gana `transport`, `url`, `headers` y el estado de la sesión: `auth` (`required`, `connected`, `expired` o vacío), `auth_server` (host donde se inició), `auth_pending` y `auth_error`. `mcp.test` dice `auth_required`.
- La IA, sin sesión: `mcp_list`/`mcp_call` responden que el usuario debe iniciar sesión en el panel (Conectores, Conectar). Una llamada rechazada por la sesión falla limpia (no queda "¿Se usó el conector?").
- Panel (extensión 0.19.0): el formulario empieza en "Remoto (por URL)" (o "En tu equipo (comando)"); la configuración pegada acepta `url`/`serverUrl`, `type` y `headers` (las cabeceras con forma de secreto pasan a secretas). La tarjeta muestra el estado, Conectar / Iniciar sesión otra vez, Desconectar y dónde se inició la sesión.
- `kit/desinstalar.sh --borrar-datos` borra también los elementos del llavero de Agent Helper.

## Consecuencias

- Migración 0014; extensión 0.19.0; métodos `mcp.connect` y `mcp.disconnect`.
- Un conector remoto no necesita Node ni Python. El catálogo (TASK-036) puede ofrecer primero los remotos oficiales.
- macOS puede preguntar por conexiones entrantes la primera vez que el motor abre el puerto local (solo escucha en 127.0.0.1); queda para la prueba manual de Juan Diego.
- En Windows el llavero aún no existe (TASK-044): `mcp.connect` lo dice y no empieza.
- Límites conocidos: sin flujo GET de mensajes del servidor; sin clientes registrados a mano; los permisos que se piden son los que publica el servidor (o los del 401), sin elegirlos en el panel.
