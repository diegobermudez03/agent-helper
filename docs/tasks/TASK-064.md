# TASK-064: Pasos y entregables legibles para quien no programa

- Estado: Hecha
- Fase: F3-X
- Depende de: TASK-062, TASK-072
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que alguien que no sabe qué es un parche entienda qué está haciendo la IA y encuentre lo que produjo. Hoy los pasos se ven como `read_file README.md: hecho` en letra monoespaciada y, si la tarea creó un documento, el panel no lo enseña.

## Alcance

- **Pasos en lenguaje llano**: "Leyó 3 archivos", "Buscó 'factura' en la carpeta", "Quiere crear informe.docx", "Ejecutó un programa (terminó bien)". El detalle técnico (herramienta, argumentos, salida) queda plegado en cada paso. La traducción vive en una tabla por herramienta en el panel; una herramienta sin entrada muestra su nombre.
- **Resumen en vivo**: una línea con lo que pasa ahora y cuántos mensajes lleva la tarea, en vez de la lista completa abierta.
- **Entregables**: al terminar, "Archivos de esta tarea" con los creados y cambiados, cada uno con "Abrir" y "Mostrar en la carpeta" (los hace el host, como el diálogo de carpetas; nuevo `host.open_path` limitado a rutas que la tarea tocó dentro de las raíces del proyecto).
- **Tarjetas de aprobación**: primero qué va a pasar en una frase ("Crear un archivo nuevo: notes.txt, 1 línea"), después el diff o el comando. Para un documento generado por un script, decir qué archivo va a aparecer si el comando lo nombra.
- Los textos de los pasos (la tabla por herramienta) van en los cuatro catálogos (ADR-0048).
- **Vista para quien sí programa**: un ajuste "Mostrar detalle técnico" deja los pasos como hoy.

## Criterios de aceptación

- [x] `host.open_path` rechaza rutas fuera de las raíces del proyecto, enlaces simbólicos y archivos que la tarea no tocó (pruebas en `internal/nmhost` y `cmd/agentd-host`); en pruebas se reemplaza por un comando simulado, como el selector.
- [x] E2E (`E2E_ONLY=deliverables`): una tarea crea un archivo y el panel lo lista; "Abrir" llama al host con esa ruta tras un clic real.
- [x] Capturas de una tarea con seis herramientas distintas sin ningún nombre de herramienta visible por defecto.
- [x] El guion de validación con personas (TASK-017) se actualiza con estas pantallas.

## Evidencia

Hecha el 2026-12-08 (extensión 0.38.0; sin cambio de esquema ni de `ipc.ProtocolVersion`; el texto que ve la IA no cambia).

- Motor: `runs.files {run_id}` (`internal/service/taskfiles.go`, `internal/workspace/taskfiles.go`) lista lo creado, cambiado, movido y borrado desde los registros de deshacer, y lo que cambió en las carpetas de los comandos de la tarea mientras corría (hasta 3 niveles, salta ignorados y secretos, solo el primer nivel de la carpeta personal, 30 archivos y 5000 entradas como mucho). Rutas ya resueltas. `cd engine && go test -race ./internal/service/ -run RunFiles` → ok.
- Host: `host.open_path {run_id, path, reveal}` pide `runs.files` al motor y solo abre (`open`/`open -R` en macOS, `explorer` en Windows, `xdg-open` en Linux) una ruta de la lista que la tarea no borró, dentro de su carpeta, sin enlaces en el camino (`EvalSymlinks` igual a la ruta) y que hoy sea un archivo normal. Motivos `open_not_in_task`, `open_missing`, `open_link`, `open_failed`, traducidos en el panel. `AGENT_HELPER_OPENER` (y `register-host.sh --opener`) lo reemplaza en pruebas. `cd engine && go test -race ./internal/nmhost/ ./cmd/agentd-host/` → ok (`TestOpenPathOnlyOpensTheTaskFiles`: fuera de la tarea, borrado, fuera de la raíz, enlace, carpeta enlazada, inexistente, carpeta, relativa, escape léxico y tarea desconocida; `TestOpenerFromEnv`; el host real reenvía el `not_found` del motor).
- Extensión: pasos en palabras con detalle plegado (`STEP_TEXT`), resumen en vivo, "Archivos de esta tarea" con "Abrir" y "Mostrar en la carpeta" (solo el panel puede pedir `host.open_path` y `runs.files`, y solo con clic real), frase de lo que va a pasar en cada tarjeta y archivo nombrado por el comando, ajuste "Mostrar detalle técnico" en Ajustes → Vista. 98 claves nuevas (con sus formas plurales) en los cuatro idiomas: `node scripts/i18n-check.mjs` → sin problemas; `node scripts/css-check.mjs` → ok.
- E2E: `E2E_ONLY=deliverables node scripts/extension-e2e.mjs` → passed (~1 min). Seis acciones distintas (list_dir, read_files, search_files, find_files, apply_patch, run_command); `#chat` sin ningún nombre de herramienta con la lista de pasos abierta; tarjeta "Crear un archivo nuevo: informe.md, 2 líneas" antes del cambio; tarjeta del comando con "salida.docx"; "Archivos de esta tarea" con informe.md (nuevo) y salida.docx (de un programa); un `click()` de script no abre nada; el clic real llama al host con `--open …/informe.md` y `--reveal …/salida.docx`; un archivo borrado da "Ese archivo ya no está ahí". Capturas `70-aprobacion-frase`, `71-pasos-y-archivos`, `72-detalle-tecnico` revisadas.
- Batería completa: `caffeinate -i node scripts/extension-e2e.mjs` → passed (1346 comprobaciones; la de los pasos en curso de las variantes a, b y c ahora espera la lista plegada con "Quiere crear …" en su línea). `cd engine && go test -race ./... && go vet ./... && GOOS=windows go vet ./... && gofmt -l .` → ok y sin salida. `cd desktop && go test -race .` → ok. Tras las pruebas, `launchctl list | grep agenthelper` solo muestra el motor de Juan Diego y `pgrep -f 'sleep 300'` sale vacío.
- Guion de validación (`docs/validacion/guion-sesiones.md`): qué muestran las pantallas en las tareas 1 y 3, qué observar y la pregunta final.

## Notas

- Abrir un archivo lanza un programa del usuario: solo con clic real, nunca por orden de la IA.
- Lo que generó un comando se detecta por fecha de cambio en la carpeta del comando mientras corría la tarea: si la persona edita otro archivo ahí durante la tarea, también sale en la lista (y se puede abrir). Es aceptable: está en la carpeta del chat y la persona lo tocó.
- La detección del archivo que nombra un comando es heurística (redirección, `-o`, `--output`, `.save("…")`, `open("…", "w")`); un script que escribe un nombre que el comando no menciona no se anuncia en la tarjeta, pero sí sale en "Archivos de esta tarea".
- Windows: `explorer.exe` abre el archivo y `/select,` lo muestra; sin probar en un equipo Windows (TASK-044).
