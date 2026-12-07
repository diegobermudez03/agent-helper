# TASK-068: Motor: el chat como única unidad

- Estado: Hecha (2026-12-06)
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

- [x] `cd engine && go test -race ./... && go vet ./... && gofmt -l .` sin fallos ni archivos.
- [x] Prueba de migración desde el esquema 17.
- [x] Prueba del servicio: un `runs.start` sin chat crea uno con su carpeta en `Agent Helper/` de la carpeta personal falsa; cambiar el modo global afecta solo a los chats sin modo propio.
- [x] Exportar un chat e importarlo en otro motor; importar un archivo de la versión 2 da un chat por cada chat del proyecto.
- [x] `desktop`: `go test -race .` y `tsc`.

## Evidencia

- `cd engine && go test -race -count=1 ./... && go vet ./... && gofmt -l .`: todo `ok`, sin archivos sin formato.
- Migración: `TestMigrationFromV17MovesProjectsIntoChats` (`internal/store/migrate_test.go`) parte de una base del esquema 17 con un proyecto de dos chats, adjuntos, una regla "siempre" y una de tarea: cada chat queda con su copia de la memoria, la carpeta y el modo, los adjuntos y la regla "siempre" se copian a los dos, la regla de tarea va al chat de esa tarea y `foreign_key_check` queda limpio.
- Servicio (`internal/service/chat_test.go`, `permission_test.go`):
  - `TestStartWithoutChatCreatesChatAndFolder`: `runs.start` sin chat crea uno con el nombre del primer mensaje (`title_source: first_message`) y su carpeta `<home falsa>/Agent Helper/Organiza mis fotos- viaje-2026`; otro con el mismo nombre recibe `… 2`; un chat creado sin carpeta dice cuál tendrá (`workdir_planned`) y la crea su primera tarea.
  - `TestGlobalPermissionMode`: cambiar `settings.permission_mode` a `no_ask` cambia el modo efectivo y el comportamiento de los chats sin modo propio y no el de un chat con modo `ask`; `""` lo devuelve al global.
  - `TestChangingFolderKeepsChatAndMemory`: cambiar la carpeta no toca la memoria; `workdir: ""` vuelve a la carpeta propia del chat (la misma, no una nueva).
- Exportar e importar (`internal/service/projfile_test.go`): `TestExportImportChat` exporta un chat (sin rutas, ids ni el otro chat) y lo importa con otro nombre y carpeta, y sin carpeta en una carpeta propia nueva; `TestImportV1ProjectGivesOneChatPerChat` importa un archivo de proyecto de la versión 1 con dos chats y da dos chats, cada uno con la memoria del proyecto y su carpeta. La importación entre dos motores es el mismo camino que la prueba (el archivo no lleva nada del motor que lo exporta).
- `desktop`: `go test -race .` `ok` y `cd frontend && pnpm exec tsc --noEmit` sin errores; captura de la vista previa revisada (barra lateral con chats y su carpeta).
- Primer mensaje: 11837 bytes (+2 sobre TASK-058: `chat_history` y "chat memory"); tarjeta del protocolo 3 bytes más corta.

## Notas

- `projfile.Version` pasa a **2**, no a 3: la versión vigente era 1 (la ficha suponía 2). Lee la 1 (proyecto con chats: `Decode` copia la memoria del proyecto a cada chat) y la 2 (un chat).
- `runs.project_id` y `chats.project_id` se quitan ya en la 0018 (la clave foránea compuesta obligaba a reconstruir `runs`); la tabla `projects` queda sin uso hasta una migración posterior (nota en ADR-0043).
- `chats.workdir`: `''` = aún sin carpeta (la crea el runner), `'~'` = la carpeta personal (lo que valía `''` en un proyecto), si no la ruta. `chats.own_workdir` recuerda la carpeta propia para "volver a la carpeta del chat".
- Un proyecto migrado en `ask` deja al chat en `''` (sigue al global, que empieza en `ask`).
- `project_history` pasa a `chat_history`; el nombre viejo queda oculto como alias para conversaciones abiertas.
- El historial (`chats.history`) da el proveedor actual del chat en todas sus tareas, no el de cada tarea (era así para un chat que cambiaba de sitio).
- Quedan textos del protocolo que dicen "project folder" (descripciones de `run_command`, `move_path`, mapa de la carpeta): no se tocaron para no mover el primer mensaje; se revisan con el banco.

- La extensión deja de funcionar con este motor hasta TASK-070 (cambio de versión del protocolo IPC): hacer TASK-068 y TASK-070 seguidas, sin pedir a Juan Diego que actualice entre medio.
