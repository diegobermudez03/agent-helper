# TASK-090: Motor sin chats

- Estado: Hecha
- Fase: F7
- Depende de: TASK-089
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Quitar del motor la unidad "chat" y todo lo que la sostenía (memoria, traspasos, conversaciones, títulos, adjuntos del chat, reglas de confianza, historial). Una ejecución pasa a ser suelta: nace con el pedido del usuario y su carpeta, y muere con la respuesta final.

## Alcance

**Base de datos**: esquema nuevo desde cero, con una sola migración base (`0001_init.sql`). Tablas: `runs`, `steps`, `actions`, `settings`, `mcp_servers`. Fuera `chats`, `projects`, `handoffs`, `exchanges`, `attachments`, `trust_rules` y la cadena de migraciones anterior. La base de desarrollo que exista se borra; no hay nada que conservar (ADR-0053).

**API (`engine/api`)**
- Fuera: `chats.*`, `runs.new_conversation`, `runs.message_too_long`, `chats.set_memory`, `runs.approve_connector`, `*.export`/`import`, `rules.*`, `attachments.*`, `license.*`, `support.*`, `metrics.*`.
- `runs.start` queda con `goal` (el pedido del usuario), `folder` (raíz de trabajo) y `provider` (el sitio desde el que escribe). Sin `chat_id`, `fresh_conversation`, `paid_plan`, `with_summary`, `messages_left`, `outside_messages`.
- `settings.*` queda con los cuatro ajustes de ADR-0053 más el modo de permisos.
- `runs.get`, `runs.reply`, `runs.decide`, `runs.decide_all`, `runs.cancel`, `runs.files`, `runs.undo*`, `processes.*`, `mcp.*`, `host.*` y `engine.*` siguen.

**`internal/run`**
- Fuera: `handoff.go`, `handoff_state.go`, `memory.go`, `history.go`, `chatdir.go`, el paso `notes`, `@title`, `Run.NewConversation`, `SameConversation`, el recordatorio de memoria y los topes por sitio y plan (`limits.go` queda solo con el tope de lectura).
- `runner.go` pierde los caminos de traspaso, notas, memoria, resumen e intro corta. Una ejecución tiene un solo tipo de primer mensaje: instrucciones completas + pedido.
- `guard.go` (contenido externo, ADR-0029) se conserva; su alcance pasa a ser la ejecución.

**`internal/service`**
- Fuera: `practice.go`, `projfile.go`, `license.go`, `support.go`, `summary.go`, `history.go`, `attachments.go`, `memsec`, y de `service.go` todo lo que resuelva chats.
- La carpeta de trabajo llega en `runs.start`; el servicio la valida (existe, no es la carpeta personal entera, no está en `AppData`) y construye el `workspace` con ella como raíz única.
- El modo de permisos se lee de `settings`, no del chat.

**Herramientas**: se quitan `chat_history` y lo que leía memoria o historial. El resto se conserva.

## Criterios de aceptación

- [x] `cd engine && go test ./... && go vet ./... && gofmt -l .` en verde.
- [x] Una base nueva se crea con la migración base y `agentd serve` arranca sobre ella.
- [x] `go run ./cmd/agentd run --db <tmp> --folder <dir> --script <guion> "<tarea>"` completa un ciclo con el modelo simulado.
- [x] `grep -rn "chat\|memory\|handoff\|conversation" engine/internal/run engine/internal/service engine/internal/store` no devuelve lógica viva de esos conceptos.
- [x] `engine/api/api.go` no declara ningún tipo de chat, memoria, traspaso, licencia, soporte ni métricas.

## Evidencia

Windows 11, 2026-12-12.

1. `cd engine && go build ./... && go vet ./... && gofmt -l .`: sin salida. `go test ./...`: 22 paquetes en verde, salida 0.
2. Base nueva: `go run ./cmd/agentd serve --dir <tmp> --keyring memory` arranca sobre una carpeta vacía y escribe `agentd 0.1.0-dev (protocol 5) listening on …\agentd.sock`. La base creada tiene `user_version = 1` y exactamente las tablas `actions, mcp_servers, run_events, runs, settings, steps`.
3. Ciclo de punta a punta: `go run ./cmd/agentd run --home - --db <tmp>\x.db --folder <dir> --script <guion.json> --approve yes "crea notas.txt"` recorre `created → running → awaiting_approval → running → completed`, aplica el parche y termina con la respuesta final. `agentd status` lista las tres acciones y las cinco transiciones.
4. El grep de los tres paquetes solo devuelve comentarios sobre el chat del usuario (el sitio), que ADR-0053 conserva. No queda lógica de chats, memoria, traspasos ni conversaciones.
5. `engine/api/api.go` no declara ningún tipo de chat, memoria, traspaso, confianza, adjunto, licencia, soporte ni métricas.

Primer mensaje: `TestFirstMessageSize` pasa de 12 539 a **10 395 bytes** (−17 %) al salir `@memory`, `@title`, el recordatorio de memoria y `mcp_search`/`mcp_propose` del catálogo. El techo de 7 KB que pide ADR-0053 queda para TASK-091.

Pruebas que estaban en Unix y ahora corren en Windows (quedaron muertas al salir macOS en TASK-089 y las tocaba esta tarea de todas formas): `internal/run/{approve,background,command,guard,permission}_test.go` e `internal/service/background_test.go`. Los trozos de guion salen de la tabla `snips` de `internal/run/testshell_windows_test.go`. Ya no queda ninguna prueba con `//go:build unix`.

## Notas

- La marca de los mensajes sigue llevando `run` y `step`: es lo que deja a la extensión reconocer sus mensajes y recuperar una ejecución tras recargar la pestaña.
- `read_more` sigue funcionando dentro de la ejecución: por eso `steps` y `actions` se conservan.
- Ajuste nuevo: el envío automático viene activado por defecto (`AutoSend`), porque el ciclo avanza solo y las acciones con efectos ya piden aprobación aparte.
- `ipc.ProtocolVersion` sube a 5: la extensión vieja no habla con este motor (se rehace en TASK-092).
- Ojo con `store/migrations`: al reemplazar la cadena, la prueba `migrate_test.go` deja de tener bases viejas que migrar; se reescribe para comprobar que la base base se crea y es idempotente.
