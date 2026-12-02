# TASK-023: MCP en el motor

- Estado: Hecha
- Fase: F2
- Depende de: TASK-019
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

El motor ejecuta servidores MCP (stdio primero), el usuario los configura desde el panel y la IA los descubre bajo demanda (ADR-0016). Adelantado desde F3.

## Alcance

- Cliente MCP en el motor: `tools/list`, validación por esquema, `tools/call`; servidores stdio con su proceso acotado.
- Herramientas del protocolo para listar servidores y herramientas MCP y llamarlas; llamadas con efectos externos piden aprobación.
- Configuración de servidores desde el panel, guardada por el motor; secretos en el llavero del sistema.
- HTTP con OAuth + PKCE queda para F3.

## Criterios de aceptación

- [x] Con un servidor MCP de prueba, la IA lo descubre, lista sus herramientas y llama una con aprobación.

## Evidencia

Diseño y decisiones en [ADR-0022](../adr/0022-mcp-en-el-motor.md).

- `cd engine && go test -race -count=1 ./...` → todo `ok` (paquetes nuevos `internal/mcp` y `internal/keyring`; `internal/service` y `internal/store` con pruebas nuevas). `go vet ./...` y `gofmt -l .` limpios. Sin procesos `mcp-testserver` huérfanos tras las pruebas (`pgrep -fl mcp-testserver` vacío).
  - `internal/mcp`: saludo, `tools/list`, llamadas (texto, error de herramienta, imagen descrita, herramienta desconocida), basura en stdout ignorada, cancelación con `notifications/cancelled` sin matar el servidor, `Close` mata el proceso, servidor que termina solo, programa que no habla MCP (stderr disponible), lanzamiento por la shell con argumentos con espacios y secreto en el entorno, `Manager` (reutiliza, relanza si cambia la configuración, cierra por inactividad, estado y error del último arranque), `mcp_list`/`mcp_call` en el registro (validación por esquema antes de llamar, plan sin efectos, números grandes sin perder precisión, plazo, servidor quitado tras aprobar, `Status` según `readOnlyHint`), validador y firma de esquemas.
  - `internal/keyring`: llavero en memoria y llavero del sistema real contra un llavero temporal en `/tmp` (comillas, barras, no ASCII, vacío, saltos de línea rechazados, borrar dos veces).
  - `internal/store`: `TestMigrationFromV6AddsMCPServers` (base del esquema 6 con datos → 7; CRUD, nombre único sin distinguir mayúsculas).
  - `internal/service`: `TestMCPOverAPI` (por el socket real: `mcp.save` con un secreto que no vuelve en `mcp.list`, `mcp.test`, guion de la IA `mcp_list` → `mcp_list {server}` → dos `mcp_call` que esperan aprobación con `Action.effect` `kind: mcp`; el servidor recibe su secreto; la nota se escribe solo tras aprobar; en Sin preguntar la llamada se hace sola; apagado, la IA no lo ve; quitado, sus secretos salen del llavero) y `TestMCPSaveValidation`.
- App: `cd desktop && go test -race .` → `ok`; bindings regenerados (`api.Effect` tiene campos nuevos) y `pnpm exec tsc --noEmit` sin errores.
- Chrome real headless: `E2E_ONLY=mcp node scripts/extension-e2e.mjs` → `extension e2e: passed` (39 comprobaciones): se pega la configuración `{"mcpServers": …}` en la pestaña Conectores y el token pasa a secreto (campo de contraseña), se guarda y se prueba (5 herramientas), ni el motor ni el panel devuelven el valor del secreto, la IA recibe en las instrucciones `mcp_list`/`mcp_call`, `mcp_list` le muestra el conector sin aprobación, la tarjeta "Usar un conector: notas" muestra herramienta, datos y la pista de solo consulta, un clic de script no aprueba, el clic real sí y el resultado (con el secreto que recibió el servidor) llega al chat; luego se apaga y se quita desde el panel. Un script de contenido (contexto aislado de la página del chat) que pide `mcp.save` recibe `not_allowed`. Capturas revisadas a ojo (formulario, conector probado, tarjeta de aprobación).
- Prueba completa de la extensión: `node scripts/extension-e2e.mjs` → `extension e2e: passed` (422 comprobaciones, ningún `FAIL`), sin procesos huérfanos.

## Notas

- Compatibilidad con un servidor MCP real (SDK oficial): no se pudo probar desde la sesión (el guard bloquea `npx -y <paquete>`). Prueba manual sugerida para Juan Diego en "Conectores" → pegar `{"mcpServers": {"everything": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-everything"]}}}` → Añadir (la prueba lista sus herramientas) y en el chat: "usa el conector everything para sumar 2 y 3".
- Servidores globales (no por proyecto) y sin HTTP/OAuth: ver ADR-0022.
