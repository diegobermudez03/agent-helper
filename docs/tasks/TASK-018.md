# TASK-018: Proyecto separado del directorio, con memoria

- Estado: Hecha
- Fase: F2
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Separar el proyecto (contexto, memoria, historial, chats de cualquier proveedor) del directorio de trabajo del agente (ADR-0016). Directorio por defecto: la carpeta personal del usuario.

## Alcance

- Migración: `projects` deja de identificarse por `root_path`; el directorio pasa a ser un dato del proyecto (o del chat) que se puede cambiar. Migrar los proyectos existentes sin perder historial.
- Memoria del proyecto: texto editable guardado por el motor; métodos para leerla, actualizarla (desde el bloque final del protocolo, TASK-019) y editarla a mano.
- Directorio por defecto: `os.UserHomeDir()`; el diálogo de carpetas (ADR-0015) lo cambia.
- Revisar protecciones con la carpeta personal como raíz: exclusión de secretos, rutas sensibles (`~/.ssh`, `~/Library`, llaveros, configuración de navegadores), límites de lectura y búsqueda para que no recorra todo el disco.

## Criterios de aceptación

- [x] Un proyecto sin elegir carpeta trabaja desde la carpeta personal y no puede leer rutas sensibles.
- [x] Cambiar el directorio no cambia el proyecto ni su memoria.
- [x] Los proyectos y ejecuciones existentes siguen accesibles tras la migración.

## Evidencia

Diseño en [ADR-0017](../adr/0017-proyecto-carpeta-memoria.md). 2026-12-01:

- Criterio 1: `cd engine && go test -race -count=1 -run TestProjectWithoutFolderWorksFromHomeWithoutSecrets -v ./internal/service/`. Por el socket, `projects.create {name}` sin carpeta da `workdir_is_home: true` y la ejecución queda fijada a la carpeta personal (falsa, en `/tmp`). El modelo simulado lista `.` (ve `.ssh`, `.zsh_history` y `Library` como `[excluded: secret]`), no puede leer `~/.ssh/id_ed25519`, `~/Library/Keychains/…` ni `~/.zsh_history` (`denied`), sí lee `code/app/main.go`, y `search_files` no devuelve ningún secreto. Además, `TestSensitiveFoldersAreRejected` (no se puede elegir `~/.ssh`, `~/Library`, `~/.config/gh`, la carpeta que contiene la personal ni `/`), y en `internal/workspace`: `TestHomeRootHidesSensitiveAreas` (incluido un symlink hacia `~/.ssh`), `TestCheckRoot`, `TestAnchoredSecretPatterns` y `TestSearchStopsAfterMaxDirs` (topes de 5000 carpetas y 10 s).
- Criterio 2: `TestChangingFolderKeepsProjectAndMemory`. Tras `set_memory`, `projects.update {workdir}` conserva id, nombre, memoria y revisión. La ejecución anterior sigue en la carpeta personal y la nueva usa la carpeta elegida. El historial ve las dos. Renombrar o volver a la carpeta personal tampoco toca la memoria. Una escritura con `base_rev` viejo responde `conflict`. `TestSummaryCarriesMemory`: la memoria viaja en el resumen para otro chat.
- Criterio 3: `TestMigrationFromV3SeparatesProjectAndFolder` y `TestMigrationFromV1KeepsData` (`internal/store`). Migración real: se compiló `agentd` de `176c757` (antes del cambio) y con él se creó una base (esquema 3) con una tarea. El `agentd` nuevo la abrió con `agentd status --db … <run>`: esquema 4, proyecto `proj` con `workdir=/private/tmp/ah018/proj` y la ejecución completada con sus acciones. Una tarea nueva con `--project` en la misma carpeta reutilizó el mismo proyecto (1 proyecto, 2 ejecuciones).
- Suite: `cd engine && go test -race ./... && go vet ./... && gofmt -l .` en verde. `cd desktop && go test -race .` y `cd frontend && pnpm exec tsc --noEmit` en verde (bindings regenerados, mock actualizado). `node scripts/extension-e2e.mjs`: passed (la extensión sigue usando `projects.add` sin cambios).

## Notas

- La carpeta vive en el proyecto y se fija en cada ejecución (`runs.workdir`). Ver ADR-0017 para la alternativa de carpeta por chat.
- La API es aditiva (`projects.create|get|update|set_memory`) y `ipc.ProtocolVersion` no cambia. La extensión sigue usando `projects.add` hasta TASK-020.
- Pendiente para la prueba manual de TASK-020: el aviso de privacidad de macOS (TCC) al leer `~/Documents`/`~/Desktop` desde la carpeta personal.
