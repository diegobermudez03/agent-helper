# ADR-0017: Proyecto con carpeta cambiable, memoria versionada y protecciones de la carpeta personal

- Fecha: 2026-12-01
- Estado: Aceptada (TASK-018). Detalla la parte "Proyecto y directorio" de ADR-0016.

## Contexto

ADR-0016 separa el proyecto (nombre, memoria, historial, chats) del directorio donde trabaja el agente, y pone la carpeta personal como directorio por defecto. Hasta ahora `projects.root_path` era único e identificaba al proyecto (ADR-0015), y el motor abría siempre la carpeta del proyecto al reanudar una ejecución.

## Decisión

### Modelo de datos (esquema 4)

- `projects`: `root_path` pasa a `workdir`, **sin `UNIQUE`**. `''` significa "carpeta personal". Columnas nuevas: `memory`, `memory_rev` (sube en cada cambio) y `memory_updated_at`. La migración 0004 reconstruye la tabla con las claves foráneas apagadas y copia cada `root_path` en `workdir`.
- `runs.workdir`: ruta absoluta y resuelta con la que empezó la ejecución, **fijada** por el trigger `runs_pinned`, como el objetivo. La migración la llena con la carpeta del proyecto.
  - Por qué fijarla: si el usuario cambia la carpeta con una ejecución a medias, las rutas relativas de sus lecturas y de un parche pendiente de aprobación pasarían a apuntar a otra carpeta. Fijada, la carpeta nueva vale solo para las ejecuciones que empiecen después.
- El motor abre las herramientas con `run.Workdir` (`run.Config.OpenEnv` recibe la ejecución, no el proyecto).

### Memoria

- Texto libre, hasta 16 KiB. Se reemplaza entera con `projects.set_memory {project_id, memory, base_rev}`. Si `memory_rev` ya no es `base_rev`, responde `conflict` y no escribe.
  - Por qué una revisión: la memoria la escriben dos actores, la IA (bloque final del protocolo, TASK-019) y el usuario a mano. Sin la revisión, una edición abierta en el panel pisaría en silencio lo que la IA guardó entretanto. TASK-019 usa `store.SetMemory` con la misma regla.
- `projects.summary` y `runs.start {with_summary}` incluyen la memoria. Con memoria y sin ejecuciones anteriores, el resumen ya se adjunta.

### API (aditiva, `ipc.ProtocolVersion` no cambia)

- `projects.create {name, workdir?}`, `projects.get {project_id}` (con memoria), `projects.update {project_id, name?, workdir?}` (`workdir: ""` vuelve a la carpeta personal) y `projects.set_memory`.
- `api.Project` trae `workdir` (efectiva, ya resuelta), `workdir_is_home`, `memory_rev` y `memory_updated_at`. `root` se mantiene igual a `workdir` para la extensión y la consola actuales. `api.Run` trae `workdir`.
- `projects.add {root}` se mantiene: devuelve el proyecto más antiguo con esa carpeta o crea uno. Lo siguen usando la extensión y `agentd run --project` hasta TASK-020.
- La versión del protocolo no sube porque nada existente cambia de forma. Un motor viejo responde `method_not_found` a los métodos nuevos. TASK-019, que sí cambia mensajes, sube la versión.

### Carpeta personal como raíz

- **Zonas sensibles excluidas** cuando la raíz es la carpeta personal (`workspace.HomeSecretPatterns`, ancladas a la raíz): todo lo oculto de primer nivel (`/.*`: `.ssh`, `.config`, `.aws`, `.gnupg`, historiales de la terminal, perfiles de navegadores en Linux…), `/Library` (llaveros, cookies y perfiles de navegadores, correo, mensajes en macOS) y `/AppData` (Windows). Más abajo, `.github`, `.gitignore` o una carpeta `Library` dentro de un proyecto siguen visibles. Para esto, la lista de secretos acepta un `/` inicial que ancla el patrón a la raíz (como `.gitignore`). La lista general de secretos sigue aplicando en todas partes.
  - Por qué todo lo oculto de primer nivel y no una lista de nombres: casi toda herramienta guarda credenciales en un punto oculto de la carpeta personal (`~/.config/gh`, `~/.docker`, `~/.npmrc`, `~/.netrc`…). Una lista de nombres siempre se quedaría corta. Quien necesite trabajar en un punto oculto puede elegir esa carpeta explícitamente.
- **Carpetas que no pueden ser directorio** (`workspace.CheckRoot`, al crear, actualizar o abrir): la raíz del disco, las que contienen la carpeta personal (p. ej. `/Users`, que expone las de otros usuarios) y, dentro de la personal, `Library`, `AppData`, `.config`, `.local` y las carpetas de la lista general de secretos (`.ssh`, `.aws`, `.gnupg`, `.kube`…). Elegir la carpeta personal explícitamente equivale a no elegir.
- **Búsquedas acotadas**: `search_files` se detiene a las 5000 carpetas recorridas o a los 10 s, además de los topes que ya tenía (5000 archivos, 64 KiB de salida). Desde la carpeta personal, una búsqueda en `.` no recorre el disco entero y devuelve el aviso de truncado.

## Alternativas

- **Carpeta en el chat y no en el proyecto**: permite que dos chats del mismo proyecto trabajen en carpetas distintas. Pero la persona piensa en "mi proyecto está en tal carpeta", y la ejecución ya fija la suya. Se puede añadir más adelante como valor del chat que sobrescribe el del proyecto.
- **Mantener `root_path UNIQUE`**: obligaría a una carpeta por proyecto. Con la carpeta personal por defecto, todos los proyectos nuevos chocarían.
- **Memoria con historial de versiones**: útil para deshacer, pero no lo pide ningún criterio. La revisión deja la puerta abierta (se puede añadir una tabla `project_memory_versions`).
- **Lista de nombres sensibles en lugar de `/.*`**: ver arriba.

## Consecuencias y riesgos

- La base pasa al esquema 4. Una base de los esquemas 1 a 3 migra sola. Verificado con una base creada por el motor anterior (TASK-018, evidencia).
- **TCC de macOS**: un motor que lee `~/Documents`, `~/Desktop` o `~/Downloads` puede hacer que macOS pida permiso la primera vez, y el aviso puede salir a nombre de Chrome o del motor. Desde la sesión no se puede comprobar. Juan Diego lo verifica en la prueba manual de TASK-020. Si el aviso confunde, se documenta en el instalador o se pide el permiso al instalar.
- Un proyecto migrado cuya carpeta esté en una zona prohibida deja de abrir sus ejecuciones, con un error claro. Hasta hoy los proyectos se creaban con el diálogo de carpetas, así que no se espera ninguno.
- El panel (TASK-020) debe mostrar la carpeta efectiva y permitir cambiarla y editar la memoria con `base_rev`.
