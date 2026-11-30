# TASK-002: Esqueleto del motor y contrato del protocolo de ejecución

- Estado: Pendiente
- Fase: F0
- Depende de: TASK-001
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Crear el módulo Go del motor y el contrato común entre adaptadores de modelo y motor, con validación estricta. Es la base de todo lo demás.

## Alcance

- `go.work` en la raíz y `engine/go.mod` (`go 1.26` + `toolchain`, ver ADR-0001). Comprobar que `GOTOOLCHAIN=auto` descarga la versión.
- Paquetes iniciales (nombres orientativos): `engine/internal/protocol` (tipos `ModelTurn` = `tool_calls` | `final`, `ToolCall`, `ToolResult`, errores de contrato), `engine/internal/tools` (registro de herramientas con esquema JSON de argumentos), `engine/cmd/agentd` (binario vacío con `--version`).
- Parser que acepta JSON del modelo, rechaza tipos desconocidos, llamadas sin herramienta, argumentos que no cumplen el esquema, y produce un error de contrato con un mensaje corto que se pueda devolver al modelo para pedir corrección.
- Tolerancia acotada para texto estructurado: extraer un único bloque JSON rodeado de texto o de una cerca ```json; más de un bloque o JSON incompleto = error de contrato.
- Versionado del protocolo (`protocol_version`) para el IPC futuro.

## Criterios de aceptación

- [ ] `cd engine && go test ./... && go vet ./...` pasa.
- [ ] Pruebas de tabla para: `tool_calls` válido, `final` válido, tipo desconocido, JSON parcial (simula streaming cortado), argumentos inválidos, varios bloques JSON, herramienta no registrada.
- [ ] `go run ./cmd/agentd --version` imprime versión.
- [ ] Comando de verificación del motor confirmado en CLAUDE.md.

## Evidencia

## Notas

Usar una librería de JSON Schema mantenida o validación propia mínima; decidir en la tarea y anotarlo aquí.
