# TASK-016: Panel lateral y proyectos entre proveedores

- Estado: Hecha
- Fase: F2
- Depende de: TASK-015
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Panel lateral de la extensión con el proyecto activo, sus carpetas autorizadas, el historial de acciones y aprobaciones, y el resumen para continuar el trabajo en otro chat (ADR-0011).

## Alcance

- Agregar carpeta: el host o el motor abre el diálogo del sistema y devuelve la ruta.
- Elegir proyecto por pestaña de chat; historial sin llenar el chat de mensajes intermedios.
- Botón "continuar en otro chat": copia o inserta el resumen del proyecto.

## Criterios de aceptación

- [x] Agregar una carpeta desde el panel sin escribir rutas (con el diálogo simulado del host en la prueba E2E).
- [x] El mismo proyecto usado desde dos chats distintos conserva su historial.
- [x] Prueba manual de Juan Diego: "Agregar carpeta…" abre el diálogo de macOS al frente, y la carpeta elegida queda en el panel.

## Evidencia

2026-11-30. Decisiones en [ADR-0015](../adr/0015-panel-proyectos-entre-proveedores.md).

- Motor:
  - `projects.history` (ejecuciones de todos los chats del proyecto, de la más nueva a la más vieja, con proveedor y recuento de acciones y cambios).
  - `runs.start {with_summary}`: el primer mensaje lleva el resumen después de la tarea. El resumen se guarda en `runs.context` (migración 0003, fijado por trigger).
  - `cd engine && go test -race ./... && go vet ./... && gofmt -l .` en verde. Pruebas nuevas: `TestProjectHistoryAcrossChats` (dos proveedores, orden, recuentos, cambio rechazado, límite, sin resumen si no hay tareas anteriores), migración v1→v3 y `context` fijado en `TestRunIsPinned`.
- Host: `host.pick_folder` en `agentd-host` (osascript en macOS; zenity o kdialog en Linux; `AGENT_HELPER_PICKER` en pruebas).
  - `TestPickFolderDoesNotBlockThePort`: con el diálogo abierto el puerto sigue respondiendo; un segundo diálogo da `busy`; cubre cancelar, ruta relativa, error y `unsupported`.
  - `TestPickFolderClosesWithThePort`: el diálogo se cierra por tiempo límite y al cerrarse el puerto.
  - `TestRunPicker` y `TestPickerFromEnv`. `TestHostLaunchesEngineAndSurvivesChrome` lo recorre con el binario real.
- Extensión: vistas Tarea e Historial, "Agregar carpeta…", "Escribir la ruta" como alternativa, casilla del resumen, "Copiar resumen para otro chat", "Ver acciones" y minimizar.
  - `node scripts/extension-e2e.mjs`: `extension e2e: passed`, 134 comprobaciones, tres corridas seguidas. Nuevas:
    - Cancelar el diálogo no agrega nada ni muestra error. Elegir la carpeta con el diálogo en las variantes A, B y C conserva la tarea ya escrita. Agregar escribiendo la ruta sigue funcionando.
    - Chat 1 (`/a/`): tarea completa. Su historial la muestra terminada con "1 cambio aprobado".
    - Chat 2 (`/b/`), mismo proyecto: la casilla del resumen aparece marcada y el historial muestra la tarea del chat 1, sin "este chat".
    - Tarea completa en el chat 2. Su primer mensaje trae la tarea nueva, "Context from earlier work" y "Task: Crea notes.txt con un saludo".
    - El chat 1 ve las dos tareas, la más nueva primero, con chats distintos y "empezó con el resumen".
    - "Ver acciones" lista `read_file README.md: hecho` y `apply_patch notes.txt (+1 −0): aprobado y aplicado`. "Copiar resumen" incluye las dos tareas.
    - Minimizar se conserva al recargar.
  - `E2E_SHOTS=<carpeta>` guarda capturas del panel. Se revisaron a ojo (idle con resumen, historial con acciones, minimizado).
- 2026-12-01, prueba manual de Juan Diego en su Chrome con chatgpt.com, tras reinstalar con `scripts/register-host.sh`, cerrar el motor viejo y recargar la extensión: "Agregar carpeta…" abrió el diálogo de macOS al frente y la carpeta elegida quedó en el panel. El primer intento falló con `unknown method "host.pick_folder"`: seguían instalados y en marcha el host y el motor del 29/11.
- Sin regresiones: `node scripts/host-e2e.mjs` → `host e2e: passed`. Desde `desktop/`: `go test -race .` → ok, bindings regenerados, `pnpm exec tsc --noEmit` sin errores.

## Notas

- El diálogo real (`osascript` lanzado por Chrome a través del host) no se puede probar desde la sesión. Para probarlo: `scripts/register-host.sh`, recargar la extensión en `chrome://extensions`, abrir chatgpt.com y pulsar "Agregar carpeta…" en el panel. Si el diálogo sale detrás de Chrome o no sale, el registro `~/Library/Application Support/agent-helper/agentd-host.log` (o el `AGENT_HELPER_DIR` usado) dice qué falló.
- El panel sigue dentro de la página, no en `chrome.sidePanel` (ver ADR-0015). Se revisa con lo que salga de TASK-017.
