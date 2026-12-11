# TASK-090: Motor sin chats

- Estado: Pendiente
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

- [ ] `cd engine && go test ./... && go vet ./... && gofmt -l .` en verde.
- [ ] Una base nueva se crea con la migración base y `agentd serve` arranca sobre ella.
- [ ] `go run ./cmd/agentd run --db <tmp> --folder <dir> --script <guion> "<tarea>"` completa un ciclo con el modelo simulado.
- [ ] `grep -rn "chat\|memory\|handoff\|conversation" engine/internal/run engine/internal/service engine/internal/store` no devuelve lógica viva de esos conceptos.
- [ ] `engine/api/api.go` no declara ningún tipo de chat, memoria, traspaso, licencia, soporte ni métricas.

## Evidencia

## Notas

- La marca de los mensajes sigue llevando `run` y `step`: es lo que deja a la extensión reconocer sus mensajes y recuperar una ejecución tras recargar la pestaña.
- `read_more` sigue funcionando dentro de la ejecución: por eso `steps` y `actions` se conservan.
- Ojo con `store/migrations`: al reemplazar la cadena, la prueba `migrate_test.go` deja de tener bases viejas que migrar; se reescribe para comprobar que la base base se crea y es idempotente.
