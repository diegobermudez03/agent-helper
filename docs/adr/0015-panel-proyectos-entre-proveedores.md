# ADR-0015: Panel de la extensión, carpetas con el diálogo del sistema y proyectos entre proveedores

- Fecha: 2026-11-30
- Estado: Aceptada (TASK-016)

## Contexto

ADR-0011 pide un panel lateral con el proyecto activo, sus carpetas, el historial de acciones y aprobaciones, y un resumen para seguir el trabajo en otro chat. ADR-0014 dejó pendiente elegir la carpeta sin escribir la ruta: una extensión no puede obtener la ruta de una carpeta. `showDirectoryPicker()` da un identificador sin ruta, y el motor necesita la ruta.

## Decisión

- **El host abre el diálogo de carpetas.** `host.pick_folder {prompt}` lo atiende `agentd-host` sin pasar por el motor. Devuelve `{path}` (absoluta, limpia) o `{cancelled: true}`.
  - macOS: `osascript` con `choose folder` (`activate` primero, para que el diálogo salga al frente). Cancelar devuelve una cadena vacía, no el error -128. Linux: `zenity`, o `kdialog` si no hay zenity. Si no hay ninguno, `unsupported`, y el panel muestra el campo de ruta.
  - El diálogo corre en otra goroutine: mientras está abierto, el host sigue reenviando el resto de peticiones (el panel sigue consultando la ejecución). Las respuestas se escriben a Chrome con un candado. Un segundo diálogo a la vez responde `busy`.
  - Si el usuario no responde en 10 min, se cierra. Si Chrome cierra el puerto, el diálogo también se cierra.
  - `AGENT_HELPER_PICKER` reemplaza el diálogo por un comando (pruebas). `register-host.sh --picker` lo fija en el envoltorio.
  - Por qué el host y no el motor: el host es hijo de Chrome y vive lo que el puerto. El motor es un servicio sin ventana compartido con otros clientes (consola, más adelante VS Code), y un diálogo suyo no sabría a qué ventana pertenece.
- **Historial del proyecto en el motor**: `projects.history {project_id, limit}` devuelve las ejecuciones del proyecto de todos sus chats, de la más nueva a la más vieja. Cada una trae su proveedor, el título del chat y cuántas acciones, cambios aprobados y cambios rechazados tuvo. El detalle de acciones sale de `runs.get`, que ya existía.
- **Seguir en otro chat**:
  - `runs.start {with_summary: true}` añade al primer mensaje, después de la tarea, el resumen de `projects.summary`. Si el proyecto no tiene ejecuciones anteriores, no añade nada.
  - El resumen queda guardado en la nueva columna `runs.context` (migración 0003), fijada como el objetivo. Así, el objetivo sigue siendo solo la tarea: el historial no se llena de resúmenes y los resúmenes no se anidan.
  - El panel marca la casilla por defecto cuando la carpeta tiene tareas anteriores y el chat de la pestaña no trabajó en ella.
  - "Copiar resumen para otro chat" en el historial sirve para pegarlo a mano.
- **Panel dentro de la página, no `chrome.sidePanel`.** El panel flotante de ADR-0014 tiene dos vistas, Tarea e Historial (con contador), y se puede minimizar. El estado minimizado se guarda en `chrome.storage.local`. Los campos conservan lo escrito al redibujar.
  - El proyecto es por pestaña: el de su ejecución, o el elegido en el panel, guardado en el estado de la pestaña. Elegir otro proyecto suelta el chat del motor de esa pestaña.
- **Ruta escrita como alternativa**: "Escribir la ruta" sigue disponible para sistemas sin diálogo o para quien lo prefiera.

## Alternativas

- **`chrome.sidePanel`**: es un panel lateral de verdad y no tapa el chat. Pero tiene que averiguar qué pestaña está activa y pedirle su estado al script de contenido. Abrirlo exige un gesto del usuario dentro de la extensión. Y la prueba por CDP tendría que manejar otra superficie. Se puede retomar si el panel flotante molesta en la validación con usuarios (TASK-017); la lógica (`projects.history`, `runs.get`) no cambia.
- **Anteponer el resumen al objetivo desde la extensión**: no necesita migración, pero mete el resumen en el objetivo. El historial y los resúmenes siguientes lo repetirían.
- **Insertar el resumen en el cuadro del chat como mensaje aparte**: es un envío más para el usuario y desordena el contrato del primer mensaje.
- **Diálogo abierto por el motor**: ver arriba.

## Consecuencias y riesgos

- Que el diálogo de `osascript` salga al frente desde un proceso lanzado por Chrome no se puede comprobar desde la sesión: la prueba usa el comando simulado. Juan Diego lo prueba a mano en su Chrome. Si el diálogo sale detrás de Chrome, o macOS pide un permiso, se ajusta (p. ej. con `System Events`, que sí pide permiso de Automatización). Comprobado el 2026-12-01: en macOS 26 el diálogo sale al frente sin pedir permisos.
- La base pasa al esquema 3. Una base del esquema 1 o 2 migra sola, con `context` vacío.
- El historial consulta cada ~5 s mientras el panel está abierto: con 30 ejecuciones y sus acciones es barato en SQLite local.
