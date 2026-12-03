# TASK-035: Conectores MCP remotos (HTTP) con inicio de sesión

- Estado: Pendiente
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

- [ ] Pruebas del motor con un servidor MCP HTTP de prueba y un servidor OAuth de prueba: flujo completo, refresco, token vencido o revocado, errores claros.
- [ ] E2E en Chrome real: conectar el servidor de prueba desde el panel, iniciar sesión, la IA lo descubre y una llamada se aprueba.
- [ ] ADR (amplía ADR-0022).

## Evidencia

## Notas
