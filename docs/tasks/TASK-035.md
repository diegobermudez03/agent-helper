# TASK-035: Conectores MCP remotos (HTTP) con inicio de sesión

- Estado: Hecha (falta la prueba manual con un conector remoto real, de Juan Diego)
- Fase: F3
- Depende de: TASK-023
- Modelo sugerido: Opus, esfuerzo medio (OAuth, seguridad y llavero)

## Objetivo

Que una persona no técnica use un conector sin instalar nada: un servidor MCP remoto (transporte HTTP "streamable") al que se conecta iniciando sesión en el navegador. Hoy solo hay servidores locales (stdio, ADR-0022), que casi siempre necesitan Node (`npx`) o Python (`uvx`).

## Alcance

- Cliente MCP por HTTP (streamable HTTP, con SSE de respaldo si hace falta) en el motor, con las mismas herramientas `mcp_list` y `mcp_call`, la misma aprobación y los mismos plazos.
- OAuth 2.1 con PKCE y descubrimiento de metadatos (y registro dinámico de cliente si el servidor lo ofrece), según la especificación de autorización de MCP. El inicio de sesión se abre en una pestaña de Chrome desde el panel; la redirección vuelve al motor (puerto local o la extensión). Tokens y refresco en el llavero, nunca en la base ni en el panel.
- Panel: añadir un conector por URL, "Conectar" (inicia sesión), estado (conectado, sesión vencida), desconectar (borra los tokens).
- Un conector remoto real como prueba manual de Juan Diego (el que se elija: Google Drive, Notion u otro con MCP remoto oficial).

## Criterios de aceptación

- [x] Pruebas del motor con un servidor MCP HTTP de prueba y un servidor OAuth de prueba: flujo completo, refresco, token vencido o revocado, errores claros.
- [x] E2E en Chrome real: conectar el servidor de prueba desde el panel, iniciar sesión, la IA lo descubre y una llamada se aprueba.
- [x] ADR (amplía ADR-0022): ADR-0036.
- [ ] Prueba manual de Juan Diego con un conector remoto real (no bloquea la tarea; ver Notas).

## Evidencia

2026-12-05, macOS:

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo en verde. Nuevas:
  - `internal/mcp` (`http_test.go`): streamable HTTP con JSON y con flujos de eventos, llamadas en paralelo, cancelación, HTTP+SSE antiguo directo y como respaldo (y el flujo que se cierra), sesión que el servidor olvida (el `Manager` repite con otra), 401 → `AuthError` con los metadatos, refresco ante un token rechazado, token revocado, cabeceras propias, redirección a otro sitio rechazada, errores HTTP y de red, `CheckURL`, `ParseChallenge`.
  - `internal/oauth`: flujo completo (descubrimiento con y sin la pista del 401, registro dinámico, PKCE, `resource`, intercambio), refresco que rota, refresco viejo y revocado → `NeedsLogin`, verificador equivocado, `state` ajeno rechazado y error del servidor entregado, sin registro dinámico, metadatos peligrosos (recurso de otro sitio, `issuer` distinto, http fuera de esta máquina, sin S256, endpoint `javascript:`), comportamiento de 2025-03-26 y un servidor remoto que manda el inicio a `localhost`.
  - `internal/service` (`mcp_remote_test.go`): de punta a punta por la API: la prueba pide iniciar sesión, la IA recibe un error que dice qué hacer, `mcp.connect` → página → tokens en el llavero (no en `mcp.list`), la IA lista y llama con aprobación (`hola (as tester)`), token vencido se refresca solo, revocado → `expired`, segunda conexión reutiliza el cliente registrado, desconectar revoca y borra, cambiar la URL y quitar el conector borran la sesión; rechazo en la página, conector sin inicio de sesión y conector local; validación de remotos y cabeceras secretas.
  - `internal/keyring`: valores largos en partes (9 KB) en un llavero temporal, sin partes sueltas al reemplazar o borrar.
  - `internal/store`: `TestMigrationFromV13AddsRemoteMCP`.
- `E2E_ONLY=mcpremote node scripts/extension-e2e.mjs`: 43 comprobaciones en verde, tres veces seguidas (pegar la URL, la prueba dice que pide sesión, Conectar abre la página del servicio con PKCE y redirección a `127.0.0.1`, Autorizar con un clic, la pestaña confirma, el panel lo muestra conectado y lo prueba solo, sin tokens en el panel ni en `mcp.list`, la IA lo descubre y la llamada se aprueba, Desconectar revoca en el servicio).
- `E2E_ONLY=mcp` (conectores locales) en verde con el formulario nuevo; batería completa `node scripts/extension-e2e.mjs`: 844 comprobaciones en verde. `node scripts/kit-e2e.mjs` en verde (el desinstalador no toca el llavero en la prueba: `AGENT_HELPER_KEEP_KEYCHAIN=1`).
- `cd desktop && go test -race .` y `pnpm exec tsc --noEmit` (con los bindings regenerados) en verde.

## Notas

- Prueba manual pendiente (Juan Diego): actualizar con `scripts/register-host.sh`, recargar la extensión (0.19.0) y en Conectores → Añadir → Remoto pegar la URL de un servidor MCP remoto oficial con registro dinámico (p. ej. Notion: `https://mcp.notion.com/mcp`), Añadir, Conectar, entrar con la cuenta y pedir algo al agente que lo use. macOS puede preguntar si `agentd` acepta conexiones entrantes (el puerto solo escucha en 127.0.0.1): aceptar. Si el servicio no ofrece registro dinámico, el panel lo dice (límite conocido, ADR-0036).
- Se arregló de paso un límite del llavero: los secretos de más de ~2 KB no se podían guardar (`security -i`).
