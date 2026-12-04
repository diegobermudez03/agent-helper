# ADR-0033: Adjuntar archivos desde el panel

- Fecha: 2026-12-03
- Estado: Aceptada (TASK-037). Amplía ADR-0015 (diálogo del host), ADR-0017 (carpeta personal) y ADR-0029 (contenido externo).

## Contexto

Una persona no técnica no sabe escribir `Downloads/tesis.pdf`, y el archivo que quiere dar al agente suele estar fuera de la carpeta del proyecto (Descargas, Escritorio, iCloud Drive). Hasta ahora el agente solo veía la carpeta del proyecto. Juan Diego pidió un botón en el panel para elegir el archivo, y que al chat llegue una referencia para que la IA lo lea con sus herramientas. La subida nativa del sitio queda descartada: los planes gratis dan pocas subidas al día (ADR-0018) y el motor no podría cambiar el archivo.

## Decisión

### Elegir

- **"Adjuntar archivo…"** junto al cuadro del panel. El host abre el diálogo de archivos del sistema con selección múltiple: `host.pick_files {prompt}` → `{paths}` o `{cancelled}`. Lo atiende el host igual que `host.pick_folder` (otra goroutine, uno a la vez, 10 min). macOS: `osascript` con `choose file … with multiple selections allowed`. Linux: `zenity --multiple` o `kdialog --multiple`. `AGENT_HELPER_PICKER` lo reemplaza en pruebas: recibe `--files <texto>` y escribe una ruta por línea.
- El panel comprueba lo elegido con `projects.check_files {project_id, paths}`, que **no autoriza nada**: devuelve por archivo la ruta con que lo verá la IA, tipo, tamaño, si está dentro de la carpeta, o el motivo del rechazo (en español). Las fichas se pueden quitar antes de enviar. Hasta 10 por mensaje.
- **Arrastrar y soltar queda fuera.** Chrome no da la ruta del archivo soltado. Copiarlo a una carpeta del proyecto haría dos versiones del mismo archivo y los cambios de la IA no llegarían al original. Si la validación lo pide, se retoma como copia explícita.

### Autorizar

- `runs.start {attachments: [rutas]}` vuelve a comprobar cada archivo. Si uno no se puede adjuntar, el mensaje falla sin empezar nada y sin dejar permisos.
- **Dentro de la carpeta del proyecto**: no hace falta autorizar; la referencia es su ruta relativa.
- **Fuera**: el motor guarda el adjunto en el proyecto (tabla `attachments`, migración 0012) con un nombre único (`tesis.pdf`, `tesis-2.pdf`…). La IA lo ve como `@attached/<nombre>`. El permiso vale para todas las tareas del proyecto hasta que el usuario lo quita en Permisos → "Archivos de fuera de la carpeta" (`projects.attachments`, `projects.detach`). Quitarlo quita el permiso la próxima vez que el motor retoma la tarea y abre sus herramientas: en un chat web, con la siguiente respuesta de la IA.
- **Solo ese archivo, no su carpeta.** Cada adjunto es una raíz de un solo archivo en el workspace: un `os.Root` abierto en su carpeta en el que `resolve` rechaza cualquier ruta real que no sea ese nombre. Así, `@attached/vecino.txt`, `@attached/tesis.pdf/../x` o un enlace que reemplace al adjunto y apunte a un vecino o fuera quedan `outside_root`. `list_dir` y `search_files` no recorren adjuntos (sí buscan dentro de uno si se nombra).
- **Qué se puede hacer con él**: leer (`read_file`, `read_files`, `search_files`) sin aprobación, como cualquier archivo; cambiarlo con `apply_patch`, que pasa por propuesta, modo de permisos, registro de deshacer (ADR-0028) y aprobación como cualquier cambio. `delete_path` y `move_path` lo rechazan: el usuario lo adjuntó para trabajar con él, no para que desaparezca de su sitio. Crear otro archivo junto a él tampoco se puede.
- **Rechazados al adjuntar**: lo que no es un archivo normal (carpetas, dispositivos), un enlace simbólico como último componente ("adjunta el archivo original"; las carpetas del camino sí se resuelven, p. ej. `/tmp`), la lista de secretos en cualquier componente de la ruta (`*.pem`, `.ssh`, `.env`…) y las zonas sensibles de la carpeta personal (`HomeSecretPatterns`: `~/.*`, `~/Library`, `~/AppData`…), salvo `~/Library/Mobile Documents` (iCloud Drive) y `~/Library/CloudStorage` (Google Drive, OneDrive, Dropbox), que el diálogo muestra como carpetas normales; dentro de ellas sigue aplicando la lista de secretos.
- **Comandos**: `run_command` recibe la ruta real de cada adjunto de fuera en la variable `ATTACHED_<id>`, para que la IA lo procese con Python u otras herramientas (editar un Excel, convertir un Word). La referencia del mensaje lo dice. Los comandos no tienen aislamiento (ADR-0021): esta variable no amplía lo que un comando aprobado ya podía hacer, solo evita que la IA tenga que adivinar la ruta.

### La referencia en el mensaje

- El motor añade al final del mensaje del usuario una lista en inglés, de formato fijo:

  ```
  Attached files (chosen by the user; read them with read_file):
  - "@attached/tesis.pdf" (PDF, 2.3 MB, outside the project folder: only this file is shared. In run_command its full path is in "$ATTACHED_3")
  - "docs/informe.docx" (Word document, 40 KB)
  ```

- Va **dentro del objetivo guardado** (`runs.goal`), no en una columna aparte: así la llevan los traspasos a otra conversación (ADR-0023) y `project_history`, sin migrar `runs`. La ruta real nunca va al chat.
- `api.Run` devuelve `goal` sin esa lista y `attachments` con las rutas que ve la IA; el panel las muestra como fichas bajo el mensaje. El motor separa la lista solo si el final del objetivo tiene exactamente esa forma (rutas entre comillas de Go).

### Quién puede adjuntar

`runs.start` lo manda el script de contenido, que corre dentro de la página del proveedor. Para que una página no pueda autorizar archivos por su cuenta:

- `host.pick_files`, `projects.check_files`, `projects.attachments` y `projects.detach` son solo del panel.
- El service worker guarda en `chrome.storage.session` (invisible para los scripts de contenido) las rutas que devolvió `host.pick_files` en esta sesión del navegador, y rechaza `runs.start` con un adjunto que no esté ahí (`not_allowed`).

## Alternativas

- **Autorizar la carpeta del archivo**: más simple (una raíz más), pero da a la IA todo Descargas o el Escritorio por elegir un PDF. Descartada: el pedido es solo ese archivo.
- **Copiar el archivo al proyecto**: no toca permisos, pero duplica el archivo y los cambios no llegan al original; además llena el proyecto de copias.
- **Ruta absoluta en el mensaje**: la IA la usaría directamente, pero expone el nombre de usuario y la estructura del equipo al proveedor, y rompe la regla de que los mensajes al modelo no llevan rutas absolutas.
- **Autorizar al elegir (en `projects.check_files`)**: deja permisos de fichas que el usuario quitó o nunca envió. Se autoriza al enviar.
- **Permiso solo para la tarea**: el siguiente mensaje del mismo chat ("ahora pásalo a Word") perdería el archivo. Se autoriza para el proyecto, con lista visible y "Quitar".

## Consecuencias y riesgos

- La base pasa al esquema 12. Una base anterior migra sola, sin adjuntos.
- Una carpeta del proyecto llamada literalmente `@attached` queda tapada para las herramientas (no para los comandos).
- Si la carpeta de un adjunto desaparece (disco externo desmontado), el proyecto se sigue abriendo y la IA recibe `not_found` para ese adjunto. La lista lo muestra como "ya no está".
- Los enlaces duros a un archivo de fuera no se distinguen (límite ya conocido de `os.Root`).
- Escribir un adjunto deja por un instante un temporal junto a él (escritura atómica de `apply_patch`).
- Que el diálogo de archivos de `osascript` salga al frente y acepte selección múltiple en el Chrome real lo comprueba Juan Diego (como el de carpetas en ADR-0015). Windows se cierra en TASK-044 (diálogo) y TASK-045 (E2E).
- Cambia el texto que ve la IA solo en los mensajes con adjuntos; las instrucciones del protocolo no cambian (ADR-0018).
