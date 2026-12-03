# ADR-0028: Deshacer los cambios de una tarea y borrar a la papelera

- Fecha: 2026-12-03
- Estado: Aceptada (TASK-038). Actualiza ADR-0021 (delete_path ya no borra para siempre).

## Contexto

Con los modos "Aceptar cambios" y "Sin preguntar" (ADR-0021), tarde o temprano una persona aprueba algo que no quería. Hasta ahora no había vuelta atrás: `delete_path` borraba para siempre y `apply_patch`/`move_path` no guardaban el estado anterior. Para la validación con personas no técnicas (TASK-017) hace falta un "deshacer" que se entienda y que nunca pise trabajo del usuario sin preguntar.

## Decisión

### 1. Copia antes de cada cambio, junto a la acción

- Antes de cada cambio de `apply_patch`, `delete_path` y `move_path`, el motor guarda lo necesario para revertirlo en `<carpeta de datos>/undo/<tarea>/<acción>/`: `record.json` (qué se hizo: operación, rutas, versiones antes y después, carpetas creadas, huella de lo borrado) y, si hace falta, `data` (copia del archivo o la carpeta anterior, con enlaces como enlaces, permisos y fechas).
  - Parche: copia del archivo anterior (≤ 16 MB, el tope de `apply_patch`). Archivo nuevo: sin copia, solo la versión creada y las carpetas que faltaban. Movimiento: sin copia (deshacer es moverlo de vuelta). Borrado: copia de lo borrado.
- El bucle pone la acción en el contexto (`tools.WithAction`) al ejecutar; la herramienta escribe el registro **antes** del cambio. Tras un corte, el registro existe aunque el cambio no haya ocurrido y deshacer lo ve como "ya está como antes". Sin acción en el contexto (CLI, pruebas) o sin carpeta de deshacer, no se guarda nada.
- Si la copia falla por E/S, el cambio no se hace y la IA recibe el error. Si no cabe (más de 256 MB por acción, `DefaultMaxUndoBytes`) o hay archivos especiales (FIFO, socket; en Windows también enlaces sin permiso), el cambio sigue sin copia y deshacer lo muestra como "no se puede".
- **Secretos**: las herramientas ya los rechazan (ni se parchean, ni se borran ni se mueven carpetas que los contengan); la copia vuelve a comprobar cada entrada y aborta si encuentra uno. Nunca salen de su sitio.
- **Limpieza**: al arrancar el motor y al empezar una tarea (como mucho cada hora) se borran las copias de tareas de más de 30 días y, si el total pasa de 2 GB, las más viejas. Nunca las de una tarea en curso.

### 2. Borrar va a la papelera del sistema

- `delete_path` copia (punto 1) y luego manda la entrada a la papelera del sistema; si no hay papelera para esa ruta, la borra. La copia del motor permite deshacer en los dos casos; lo que no cupo en la copia sigue en la papelera.
- macOS: `/usr/bin/trash` (macOS 15 o posterior; usa la API del sistema sin pedir permisos). En versiones anteriores, se borra. Windows: `SHFileOperationW` con `FOF_ALLOWUNDO` (sin verificar en un equipo Windows; lo cierra TASK-046). Paquete `internal/trash`.
- La ruta se pasa al sistema como absoluta, tras comprobar por `os.Root` que es lo que se aprobó. Lo que haya en la papelera se recupera desde ella, así que la ventana entre la comprobación y la llamada no se cierra con más código.
- `agentd serve --trash off` (o `AGENTD_TRASH=off`) apaga la papelera: solo desarrollo. `register-host.sh --engine-dir` lo fija para los motores de prueba, que nunca usan la papelera real.
- La descripción de `delete_path` para la IA ya no dice "permanent" sino que va a la papelera cuando se puede: cambia el prompt del protocolo v2 y llega a un chat abierto solo con una conversación nueva (ADR-0018).

### 3. Deshacer una tarea: revisar, confirmar, revertir

- API: `runs.undo_preview {run_id}` (sin cambiar nada) y `runs.undo {run_id, force}`. Solo para tareas terminadas y una sola vez (`runs.undone_at`, `runs.undo_result`, esquema 10). La extensión solo las acepta desde el panel (`PANEL_ONLY`).
- Se revierten los cambios hechos con éxito, en orden inverso. Cada paso solo se revierte si lo que hay en disco es lo que dejó la tarea (versión del contenido; para lo borrado, que el sitio esté libre; para lo movido, que el destino exista y el origen esté libre). La vista previa simula los pasos posteriores ya revertidos (un archivo parcheado dos veces, movido y vuelto a parchear, una carpeta movida con archivos cambiados dentro).
- Estados: `ready`, `conflict` (cambió después: `changed`, `missing`, `occupied`), `done` (ya está como antes) y `lost` (sin copia: `no_copy`, `too_large`, `special`, con `in_trash` si sigue en la papelera).
- **Sin confirmar no se pisa nada**: con un conflicto, `runs.undo` falla con `conflict` y no cambia nada. Con `force`, lo que hay ahora se copia junto a la acción (`replaced`) y va a la papelera antes de restaurar; si no se puede copiar ni mandar a la papelera, ese paso falla y no se pisa.
- Cada paso revertido deja una marca (`undone`): si el motor se corta a mitad, repetir deshacer salta lo ya revertido. La tarea se marca deshecha solo si se revirtió todo lo que tenía copia.
- Lo restaurado pasa por las mismas reglas que las herramientas (nada en la raíz, en secretos ni en `.git`; la carpeta que lo contiene sigue siendo la misma ruta real) y se escribe primero con un nombre temporal en la misma carpeta y luego se renombra.
- **Límite claro**: lo que hizo `run_command` no se deshace, ni lo enviado fuera del equipo (`http_request`, `mcp_call`). La vista previa los cuenta (`commands`, `external`), el panel lo recuerda al deshacer y la tarjeta de aprobación de comandos lo dice.
- La IA se entera en `project_history` y en el resumen del proyecto ("The user undid this task's file changes afterwards"). La memoria del proyecto no se toca: puede quedar desfasada hasta que la IA la actualice en el siguiente ciclo.

### 4. Panel

- Cada ciclo terminado con cambios de archivos tiene "Deshacer los cambios de esta tarea". Abre una tarjeta con la lista en palabras ("Volver notas.txt a como estaba", "Quitar informe.md, que creó la tarea", "Recuperar viejo.txt", "Devolver docs/a.txt a a.txt") y lo que no se puede o cambió después. Sin conflictos: "Deshacer". Con conflictos: aviso y "Deshacer de todos modos". Hecho, el ciclo dice "Deshiciste los cambios de archivos de esta tarea (N cambios revertidos)" y el historial "cambios deshechos".

## Alternativas descartadas

- **Mover lo borrado a la carpeta del motor en vez de copiarlo**: más barato, pero el usuario no lo encontraría en su papelera y un disco distinto obliga a copiar igual.
- **Solo la papelera del sistema, sin copia**: en macOS la sesión ni siquiera puede listar `~/.Trash` (TCC) y recuperar desde ahí no es fiable; tampoco cubre parches ni movimientos.
- **Deshacer por acción suelta**: más fino, pero revertir un paso intermedio deja la tarea en un estado que nunca existió. Por tarea, en orden inverso, es lo que una persona espera.
- **Instantáneas de la carpeta con git**: exige git, copia todo el proyecto y mezcla los commits del usuario.
- **Pisar sin preguntar lo que cambió después**: rompe la regla de no perder trabajo del usuario.

## Consecuencias

- Cada cambio de archivos escribe un poco más (registro y, en borrados y parches, una copia). Un borrado de hasta 256 MB tarda lo que tarde copiarlo.
- La carpeta de datos del motor crece hasta 2 GB de copias; a los 30 días se borran.
- Deshacer una tarea vieja puede dar "no se puede" si sus copias ya se limpiaron.
- Una tarea deshecha no se puede rehacer desde el panel (lo pisado al forzar queda en la papelera y junto a la acción).
- Windows queda escrito (papelera, enlaces) y sin probar: criterio pendiente en TASK-046.
