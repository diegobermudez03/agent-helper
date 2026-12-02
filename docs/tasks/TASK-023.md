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
