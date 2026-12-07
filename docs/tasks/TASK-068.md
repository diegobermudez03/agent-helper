# TASK-068: Motor: el chat como única unidad

- Estado: Pendiente
- Fase: F3-X
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que el motor guarde y sirva chats sin proyectos (ADR-0043): cada chat tiene su memoria, su carpeta, sus adjuntos, sus reglas y su modo de permisos (o el global).

## Alcance

- Migración 0018: columnas de chat `workdir`, `memory`, `memory_rev`, `memory_updated_at`, `memory_section_times`, `permission_mode` (vacío = global) y `title_source` (`ai`, `user`, `first_message`); copia desde el proyecto de cada chat; adjuntos y reglas de confianza pasan a `chat_id`. Prueba desde una base del esquema 17 con datos (dos chats en un proyecto: cada uno con su copia).
- Ajuste global del modo de permisos (tabla de ajustes del motor).
- Carpeta por defecto de un chat nuevo: `<carpeta personal>/Agent Helper/<nombre saneado>` creada al primer uso por el runner (nombre único si existe). Con `Home` de pruebas (`service.Config.Home`).
- API: `chats.list|get|create|update|rename|set_memory|summary|history|attachments|detach|check_files|export|export_chunk|upload|import`, `settings.get|update`. `runs.start {chat_id?}` (sin chat crea uno). Fuera `projects.*`. `ipc.ProtocolVersion` 4.
- Runner, traspaso, `project_history`, métricas (`agentd stats --chat`), exportar/importar (`projfile.Version` 3, leer 1 y 2) y limpieza: todo por chat.
- Bindings de la app de escritorio y `desktop` adaptados (es consola de desarrollo: lo mínimo para compilar y pasar sus pruebas).

## Criterios de aceptación

- [ ] `cd engine && go test -race ./... && go vet ./... && gofmt -l .` sin fallos ni archivos.
- [ ] Prueba de migración desde el esquema 17.
- [ ] Prueba del servicio: un `runs.start` sin chat crea uno con su carpeta en `Agent Helper/` de la carpeta personal falsa; cambiar el modo global afecta solo a los chats sin modo propio.
- [ ] Exportar un chat e importarlo en otro motor; importar un archivo de la versión 2 da un chat por cada chat del proyecto.
- [ ] `desktop`: `go test -race .` y `tsc`.

## Evidencia

## Notas

- La extensión deja de funcionar con este motor hasta TASK-070 (cambio de versión del protocolo IPC): hacer TASK-068 y TASK-070 seguidas, sin pedir a Juan Diego que actualice entre medio.
