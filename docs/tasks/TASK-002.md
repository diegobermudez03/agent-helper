# TASK-002: Esqueleto del motor y contrato del protocolo de ejecución

- Estado: Hecha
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

- [x] `cd engine && go test ./... && go vet ./...` pasa.
- [x] Pruebas de tabla para: `tool_calls` válido, `final` válido, tipo desconocido, JSON parcial (simula streaming cortado), argumentos inválidos, varios bloques JSON, herramienta no registrada.
- [x] `go run ./cmd/agentd --version` imprime versión.
- [x] Comando de verificación del motor confirmado en CLAUDE.md.

## Evidencia

2026-11-29, desde `engine/`:

- `go test ./... && go vet ./...`: ok en `cmd/agentd`, `internal/protocol`, `internal/tools`. Con `-race -cover`: protocol 95,1 %, tools 77,7 %, agentd 81,8 %.
- `go test -v ./internal/protocol`: 48 subpruebas en verde, entre ellas `tool_calls` válido, `final` válido, tipo desconocido, JSON parcial (cortado dentro de un string y tras una clave, solo y dentro de cerca), argumentos inválidos (tipo, requerido, desconocido, rango, decimales), varios bloques JSON y herramienta no registrada.
- `go run ./cmd/agentd --version` imprime `agentd 0.1.0-dev (protocol 1)`.
- `GOMODCACHE=<vacía> GOTOOLCHAIN=auto go version` imprime `go: downloading go1.26.11 (darwin/arm64)` y luego `go version go1.26.11 darwin/arm64`.

## Notas

- Decisión: validación **propia mínima** de JSON Schema (`internal/tools/schema.go`), sin dependencias. Subconjunto: object (siempre estricto, se serializa con `additionalProperties: false`), string (`enum`, `minLength`, `maxLength`), integer y number (`minimum`, `maximum`; `37.0` cuenta como entero), boolean, array (`items`, `maxItems`). Si una herramienta necesita más, se amplía aquí.
- Contrato en `internal/protocol`: `Parse` (JSON estricto, campos desconocidos rechazados), `ParseText` (tolera texto y cercas, exige un único objeto; un objeto sin cerrar invalida toda la respuesta aunque haya otro completo antes) y `Validate` (para turnos que un adaptador de function calling construye directamente; normaliza `args` ausente o `null` a `{}`).
- Errores: `*ContractError` con `Code` estable y `Message` corto en inglés para el modelo; `Feedback()` añade el formato esperado para pedir la corrección.
- Límites del contrato como constantes: 256 KiB por turno, 8 llamadas por turno, 32 Ki caracteres en `final`.
- `protocol.Version = 1`; `agentd --version` lo imprime. El saludo del IPC lo usará en TASK-008.
- Pendiente consciente: `encoding/json` acepta claves en otra capitalización (`"Type"`) y claves duplicadas (gana la última). No afecta la seguridad porque los argumentos se vuelven a validar contra el esquema al ejecutar; revisar si se migra a `encoding/json/v2`.
