# TASK-023: MCP en el motor

- Estado: Pendiente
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

- [ ] Con un servidor MCP de prueba, la IA lo descubre, lista sus herramientas y llama una con aprobación.

## Evidencia

## Notas

- De TASK-028: una herramienta MCP puede registrarse con `tools.Definition.Effect` (`Prepare` guarda la llamada exacta como plan, `Execute` la hace, `Status` devuelve `EffectUnknown` salvo que el servidor diga que es de solo lectura) y `Class: tools.ClassMCP`: el runner ya la pasa por propuesta y modo de permisos. Para la tarjeta del panel, añadir un `kind` a `api.Effect` (`service.EffectView`) y su vista en `sidepanel/panel.js`.
