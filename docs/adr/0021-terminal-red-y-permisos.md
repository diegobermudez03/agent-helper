# ADR-0021: Terminal completa, red y modos de permisos; nada específico de un lenguaje

- Fecha: 2026-12-01
- Estado: Aceptada (alcance decidido por Juan Diego; diseño de Claude). Reemplaza ADR-0006 (ejecutor de pruebas acotado a `go test`) y la línea "Terminal" de los permisos de `PROJECT.md`. Se apoya en ADR-0016 (modos de envío) y ADR-0018 (protocolo v2). La terminal con carpeta persistente, el formato del resultado de `run_command` y `read_command_output` los reemplaza ADR-0018, sección "Protocolo v3: estado explícito y herramientas unificadas" (TASK-051): cada comando empieza en la carpeta del proyecto, el resultado lleva `exit_code`, `timed_out` y `duration_ms` como campos y el resto se lee con `read_more`.

## Contexto

En la prueba manual de TASK-021 la IA no pudo ejecutar un `hello.py`: el motor solo ofrece `run_tests`, con un único ejecutor, `go test` (ADR-0006, decisión de F0 tomada para empezar por pruebas conocidas). Juan Diego aclaró el alcance, que siempre fue este:

- La IA trabaja como un agente de código tipo Claude Code: entiende la carpeta, navega, lee, ejecuta, depura y modifica **con comandos de terminal**, decidiendo ella qué comando usar para correr, probar o depurar cualquier cosa.
- **Nada de operaciones específicas de un lenguaje de programación.** Puede que más adelante haya MCP u operaciones para aplicaciones concretas, pero no ahora.
- Las operaciones propias del producto (navegar, leer, escribir, borrar archivos de texto; HTTP; MCP para binarios como Office o PDF) son **facilidades**: si la IA prefiere, hace lo mismo con la terminal (`cd`, `ls`, `cat`, `curl`, `rm`…).
- Lo mínimo: comandos de terminal, llamadas de red, cualquier escritura o depuración y llamadas MCP. Si cada acción necesita aprobación depende del modo que elija el usuario.

## Decisión

### Herramientas

- **`run_command {command, cwd?, timeout_seconds?}`**: un comando de terminal tal cual, ejecutado por la shell del usuario (`$SHELL -c`, o `/bin/zsh` si falta), en `cwd` (por defecto, la carpeta actual de la ejecución, que empieza en el directorio de trabajo del proyecto). Admite `cd`, tuberías, redirecciones, `&&`, variables. El motor recuerda la carpeta en la que termina cada comando y la usa como `cwd` del siguiente, como una terminal abierta.
  - Se reutiliza lo que ya funciona de `internal/testrun`: grupo de procesos y muerte del árbol al vencer o cancelar, timeout (120 s por defecto, tope 600 s), salida completa guardada fuera del proyecto y leída con `read_output`, resumen compacto con recorte por sitio (ADR-0018), una ejecución a la vez por ejecución del motor.
  - Resultado: comando, carpeta, código de salida (o TIMED OUT), duración y la cola de stdout+stderr.
  - Un comando puede cambiar cualquier cosa: tras un corte del motor queda **indeterminado** y no se repite solo.
- **`run_tests` se retira** del protocolo (y su enum de ejecutores). Probar es un `run_command` más.
- **Operaciones propias de archivos de texto**: `list_dir`, `read_file(s)`, `search_files`, `apply_patch` (crear y cambiar, con versión base y diff), más **`delete_path`** y **`move_path`**. Son el camino recomendado porque muestran un diff o un efecto claro antes de aprobar, pero no son el único.
- **`http_request {method, url, headers?, body?}`**: facilidad para llamadas de red con resultado acotado; `curl` por terminal también vale.
- **MCP** (TASK-023): llamadas a servidores MCP, con la misma clasificación de permisos.

### Modos de permisos

Cada acción tiene una clase: **lectura** (listar, leer, buscar, `read_output`), **cambio de archivos** (`apply_patch`, `delete_path`, `move_path`), **comando** (`run_command`), **red** (`http_request`) y **MCP** (la del servidor; por defecto, como comando). El motor decide con el modo del proyecto (`projects.update {permission_mode}`), guardado en el motor porque el motor decide toda autorización (`PROJECT.md`):

| Modo | Lectura | Cambio de archivos | Comando, red, MCP |
|---|---|---|---|
| **Preguntar** (por defecto) | sin aprobación | aprobar en el panel | aprobar en el panel |
| **Aceptar cambios de archivos** | sin aprobación | automático | aprobar en el panel |
| **Sin preguntar** | sin aprobación | automático | automático |

- La aprobación de un comando muestra el texto exacto y la carpeta. "Sin preguntar" lleva un aviso de riesgo en el panel, como el envío automático, y no se activa sin confirmarlo.
- Es independiente del **modo de envío** (ADR-0016, ADR-0020): el envío decide quién manda los mensajes al chat; el permiso decide qué acciones se ejecutan sin preguntar. Trabajo sin intervención = envío automático + "Sin preguntar".
- Detener (ADR-0020) y cancelar la tarea siguen disponibles en todos los modos; cancelar mata el comando en curso.

### Qué protege y qué no

- Las operaciones propias siguen con límites de raíz, exclusión de secretos y zonas sensibles de la carpeta personal (ADR-0017).
- **Un comando no tiene esos límites**: puede leer o cambiar todo lo que el usuario puede. La protección es la aprobación (modos Preguntar y Aceptar cambios) y lo que el usuario delega. El panel y la documentación lo dicen con claridad.
- Entorno de los comandos: el del usuario (PATH, HOME, locale…), quitando variables con forma de secreto (`*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*_KEY`, `AWS_*`, etc.), para que no viajen al chat por accidente. Es una protección de esfuerzo razonable, no una garantía.

## Alternativas

- **Sumar ejecutores al enum de `run_tests`** (`pytest`, `npm test`…): sigue atado a lenguajes concretos, que es justo lo que se descarta.
- **`run_command` con argv sin shell**: más fácil de analizar, pero la IA no podría usar `cd`, tuberías ni redirecciones como en una terminal real. La aprobación muestra el texto completo, que es lo que el usuario entiende.
- **Lista de comandos permitidos**: la IA debe poder usar cualquier herramienta instalada; con usuarios no técnicos una lista sería inmanejable. El control es el modo de permisos.
- **Modo de permisos en la extensión**: el motor es quien autoriza; además el modo vale igual desde cualquier proveedor o desde la consola de desarrollo.

## Consecuencias

- `PROJECT.md` se actualiza: herramientas base y la línea "Terminal" de permisos.
- Tareas: TASK-026 (`run_command` y retiro de `run_tests`), TASK-027 (modos de permisos en motor y panel), TASK-028 (`delete_path`, `move_path`, `http_request`). TASK-023 (MCP) clasifica sus herramientas con estas clases. TASK-017 valida sobre esta experiencia.
- Cambian las instrucciones del protocolo v2 (herramientas nuevas, `run_tests` fuera): según ADR-0018, el cambio llega a un chat abierto solo con un ciclo `fresh_conversation`.
- `PROJECT.md` y el Word decían "empezar con pruebas conocidas (`go test`)": manda la decisión de Juan Diego.

## Notas de implementación (TASK-026, 2026-12-02)

- El ejecutor vive en `engine/internal/command` (sale de `internal/testrun`). La shell es `$SHELL` si es POSIX (`sh`, `bash`, `zsh`, `dash`, `ksh`); si no (p. ej. `fish`), `/bin/zsh`. Corre con **`-l -c`**: el motor lo lanza Chrome con un entorno mínimo y sin perfil no encontraría Homebrew ni lo que el usuario tiene en su PATH de terminal. El perfil interactivo (`.zshrc`) no se lee.
- La carpeta final de cada comando la escribe un `trap … EXIT` en un archivo temporal de la carpeta de salidas (`AGENT_HELPER_CWD_FILE`); se guarda en el plan de la acción (`end_dir`) y el siguiente `run_command` de la ejecución empieza ahí. Si el comando termina con `exec` o lo matan, la carpeta no cambia.
- Stdin es `/dev/null`; `PAGER` y `GIT_PAGER` valen `cat`.
- La salida completa se lee con **`read_command_output {output_id, start_line, end_line}`**, no con `read_output`: son líneas de un archivo guardado, no bytes de un resultado ya recortado. El resultado muestra las primeras 40 y las últimas 150 líneas, con la indicación exacta para leer las omitidas. `read_output` sigue para los recortes por sitio.
- Cancelar (o detener el motor con normalidad) mata el comando y deja el resultado con la salida parcial (`STOPPED`): no queda indeterminado. Solo una muerte brusca del motor deja la acción en `started` y, al reanudar, indeterminada. En ese caso el comando huérfano sigue vivo hasta que termine solo (macOS no tiene `PR_SET_PDEATHSIG`); su propio timeout no aplica.
- La aprobación guarda el plan (texto exacto, carpeta absoluta, timeout) en `actions.proposal`; la API lo expone como `Action.command` y el panel lo muestra con un aviso.

## Notas de implementación (TASK-027, 2026-12-02)

- La clase va en la definición de cada herramienta (`tools.Definition.Class`; `PermissionClass()` sin clase: lectura si no tiene efectos, comando si los tiene). `apply_patch` es cambio de archivos, `run_command` es comando; las de lectura (también `read_command_output` y `read_output`) no la declaran.
- El modo vive en el proyecto (`projects.permission_mode`, migración 0006, `CHECK` con `ask`, `accept_edits`, `no_ask`; por defecto `ask`). La API lo expone en `Project.permission_mode` y lo cambia `projects.update {permission_mode}`.
- La decisión es `run.NeedsApproval(modo, clase)` (la tabla de arriba; un modo o una clase desconocidos piden aprobación). El motor lee el modo del proyecto **en cada propuesta**: cambiarlo vale desde la siguiente acción, también en una ejecución en curso; lo que ya espera aprobación sigue esperando.
- Una aprobación por el modo se guarda igual que una del usuario y antes de ejecutar: la acción pasa a `approved` con su plan (`actions.proposal`) y `actions.auto_approved = 1` en una sola escritura, y después sigue el camino de siempre (`started` → `done`). Un corte deja un parche reconciliable y un comando indeterminado, como con la aprobación manual. La API lo muestra en `Action.auto_approved`; el panel, como "aplicado/ejecutado sin preguntar".
- "Sin preguntar" no lo valida el motor contra una confirmación: la confirmación es de la interfaz (el panel la exige con un clic real, y el script de contenido rechaza `setPermissionMode no_ask` sin `acknowledged`).
- En el panel el modo está en "Permisos", en el pie, junto a "Envío". Con "Sin preguntar" queda un aviso corto arriba mientras está activo; el texto completo del riesgo va en la confirmación.
- El panel resuelve las acciones indeterminadas: tarjeta "¿Se ejecutó el comando?" / "¿Se aplicó el cambio?" con el comando y su carpeta, que llama `runs.resolve`. "No se hizo" es la respuesta segura si el usuario no sabe: la IA recibe que debe revisar el estado antes de repetir.

## Notas de implementación (TASK-028, 2026-12-02)

- Mecanismo común: una herramienta con `tools.Definition.Effect` (interfaz `tools.Effect`: `Prepare`, `Execute`, `Status`) pasa por propuesta como `apply_patch` y `run_command`. El runner guarda el plan en `actions.proposal`, decide con `awaitOrApprove` y la clase de la herramienta, y ejecuta con write-ahead. Ejecutada directamente por el registro (sin el runner), la herramienta devuelve `tools.ErrNeedsApproval` y no hace nada. MCP (TASK-023) puede usar el mismo camino.
- Tras un corte, `Status` decide: ya ocurrió (el modelo recibe que se hizo), no ocurrió (se ejecuta entonces) o no se sabe (indeterminada, tarjeta "¿Se borró? / ¿Se movió? / ¿Se envió la petición?"). Borrar y mover lo averiguan en el disco; HTTP repite `GET`, `HEAD` y `OPTIONS` y deja el resto para el usuario.
- **`delete_path {path, recursive?}`** y **`move_path {from, to}`** (clase cambio de archivos, en `internal/workspace/fileops.go`): el último componente no se sigue (se borra o se mueve el enlace, no su destino; `RemoveAll` de `os.Root` no sigue symlinks); la carpeta que lo contiene se resuelve con las reglas de siempre. Se rechazan la raíz, los secretos, las carpetas que **contienen** un secreto y los datos de git (`.git` y lo de dentro). Una carpeta con contenido exige `recursive: true`. El plan lleva tipo, cuentas, tamaño, las primeras 40 rutas y una huella (nombres, tipos, tamaños, fechas y permisos de los archivos, destinos de los enlaces; no las fechas de las carpetas): si cambia antes de ejecutar, no se hace nada y se pide proponer otra vez. Tope de 10 000 entradas; más, por terminal. El borrado es **definitivo** (no va a la papelera) y la tarjeta lo dice. Mover exige que el destino no exista (salvo un cambio solo de mayúsculas en un disco que no las distingue), crea las carpetas que falten y no cruza discos (`EXDEV`: usar `mv`).
- **`http_request {method, url, headers?, body?, timeout_seconds?}`** (clase red, en `internal/httpreq`): `http`/`https`, sin usuario en la URL, cabeceras de una línea (sin `Host`, `Content-Length`, `Transfer-Encoding`, `Connection`), cuerpo hasta 256 KB, timeout de 30 s (máx. 120). El motor no añade cookies ni credenciales; el `User-Agent` es `agent-helper/<versión>` salvo que la IA mande otro. Las redirecciones se siguen solo dentro del mismo esquema y host; a otro sitio, la IA recibe el 3xx con su `Location`. El resultado muestra estado, cabeceras (25, recortadas) y hasta 80 KB del cuerpo si es texto; un cuerpo binario se describe sin mostrarlo.
- El esquema de herramientas admite mapas (`tools.Schema.Values`, `additionalProperties` con esquema) para `headers`.
- API: `Action.effect` (`kind` `delete`/`move`/`http` y sus datos); el panel muestra una tarjeta por tipo y el CLI (`agentd run`) las describe. Extensión 0.6.0.

## Notas de implementación (TASK-053, 2026-12-06): aprobar por intención

Amplía esta decisión según ADR-0039: el usuario aprueba lo que entiende (un cambio en varios archivos, el paso entero, "correr las pruebas aquí") y no cada llamada. Nada de esto crea otra vía de aprobación: todo pasa por `awaitOrApprove` en `internal/run`.

- **Parche de varios archivos.** `apply_patch {files: [{path, base_version, edits|content}]}` (hasta 20 archivos, 16 MB en total; `path` y `files` se excluyen; un archivo repetido se rechaza; un solo elemento en `files` es un parche normal). Al proponer, cada archivo se valida como un parche suelto y la tarjeta muestra la lista con su diff plegado. Al aplicar se comprueban todas las versiones antes de escribir: si una no cuadra, no se escribe ninguno. Si una escritura falla a mitad, se restauran los ya escritos y se borran sus copias de deshacer. Cada archivo tiene su registro de deshacer en `<acción>-f<n>` (ADR-0028), así que deshacer revierte uno por uno. Tras un corte, `PatchStatus` dice aplicado si están todos, no aplicado si ninguno o algunos (y al reanudar se escriben solo los que faltan) e indeterminado si alguno no se sabe.
- **Aprobar el paso.** Cuando una acción con efectos necesita al usuario, el runner propone también las siguientes del mismo paso (`proposeAhead`) hasta la primera de lectura o la primera que no se puede preparar (esa se propone cuando le toque, con lo que hayan cambiado las anteriores). Las que el modo o una regla aprueban quedan pendientes y se aprueban al llegarles. Decidir una acción no ejecuta nada mientras quede otra del paso esperando (`afterDecision`); `runs.decide_all {run_id, action_ids}` aprueba varias en una transacción. Se ejecutan en orden; si una con efectos falla (error, código distinto de 0 o tiempo agotado), las siguientes que el usuario aprobó juntas no corren y la IA recibe "Not run: … failed" para cada una. Límite conocido: un borrado o movimiento propuesto por adelantado cuya huella cambia por una acción anterior del mismo paso falla con "propose again", como cualquier huella que cambia antes de ejecutar.
- **La guarda no se salta** (ADR-0029). `runs.decide_all` y las reglas rechazan acciones con guarda. Además, una acción aprobada por adelantado vuelve a pedir aprobación si antes de ejecutarla la IA leyó contenido externo en ese mismo paso (`guardSince`).
- **Reglas de confianza** (`internal/trust`, tabla `trust_rules`, migración 0016). Solo para `run_command`. Al aprobar, la tarjeta ofrece "Permitir este comando aquí" hasta terminar la tarea (regla de la ejecución, se ignora al terminar) o siempre en este proyecto. La regla es el comando exacto tras normalizar espacios o su prefijo de programa y subcomando (`go test`, `npm run test`, `pnpm exec vitest`), siempre con la carpeta del comando. Un prefijo solo coincide con comandos simples (sin `;`, `&&`, `|`, redirecciones, `$(…)` ni comillas invertidas). No admiten regla: `sudo`/`doas`/`su`/`pkexec`, una tubería a una shell o intérprete, y una redirección fuera de la carpeta (ruta absoluta, `~`, `..` o variables; `/dev/null` sí). Programas cuyo "subcomando" sería un archivo u otro programa (`rm`, `mv`, `curl`, `env`, `xargs`, `find`, shells…) solo admiten la exacta. La shell no se interpreta: ante la duda, no hay regla o no coincide. Hasta 200 reglas por proyecto. Al crear una regla, los otros comandos que esperan y coinciden se aprueban con ella. Se listan y se quitan en Permisos → "Comandos permitidos sin preguntar" (`permissions.rules`, `permissions.remove_rule`, solo desde el panel). Un comando ejecutado por una regla lleva `Command.rule` y el panel lo dice ("ejecutado por tu permiso para «…»").
- **Métricas** (ADR-0040): `approval_stops` cuenta los pasos que esperaron al usuario; la tabla muestra "Aprobaciones pedidas/rechazadas (pausas)".
- **Panel**: con dos o más acciones esperando sin guarda, una tarjeta "El agente quiere hacer N cosas" con la lista plegada, "Aprobar todo (N)" y "Revisar una por una" (que vuelve a las tarjetas sueltas). Las de guarda van siempre en su tarjeta.
- El primer mensaje crece 257 bytes (9848; la firma de `apply_patch` y una línea de su descripción).

## Notas de implementación (TASK-054, 2026-12-06): procesos en segundo plano

La IA necesita levantar un servidor, un proceso que observa archivos o una compilación larga, seguir trabajando y pararlo; `run_command` bloqueaba hasta terminar o agotar el tiempo.

- **`run_command {background: true, wait_seconds?}`**: misma herramienta, misma clase (comando), misma aprobación, guarda y reglas de confianza. Lanza el comando en su grupo de procesos, espera `wait_seconds` (5 por defecto, 0 a 120) o a que termine, y devuelve `process_id` (`p` + 4 hexadecimales), `running` y la salida hasta entonces con líneas numeradas. Si terminó en la espera, el resultado es el de un comando normal (`exit_code`). Sin tiempo límite: vive hasta que termine, lo pare la IA o el usuario, o termine la tarea. La salida completa va a la misma carpeta que las de los comandos (`output_id`, `read_more`); la de un proceso vivo no se borra al limpiar las viejas.
- **`process_read {process_id, start_line?, wait_seconds?}`**: las líneas nuevas desde la última lectura (o desde `start_line`), numeradas, hasta 200 líneas o 16 KB (el resto con `more`), y el estado en campos (`running`, `exit_code`, `duration_ms`). Con `wait_seconds` espera antes a que termine (para una compilación). Una línea que el proceso aún escribe no se cuenta hasta que termina.
- **`process_stop {process_id}`**: interrumpe el grupo (SIGINT, como Ctrl-C), espera 2 s y lo mata (SIGKILL). Devuelve la salida que la IA aún no había visto.
- `process_read` y `process_stop` son de lectura (sin aprobación en ningún modo): solo ven procesos de la misma tarea, que la IA lanzó con un comando aprobado. Tras un corte se repiten sin riesgo.
- **Límite**: 5 procesos vivos por tarea; el sexto da un error que pide parar uno.
- **Ciclo de vida** (`command.Procs`, uno por motor, registros en `<datos>/procs/<tarea>/<id>.json`):
  - Al terminar la tarea (completada, fallida o cancelada) el servicio mata lo que quede y olvida sus registros (`StopRun`, desde `run.Config.OnEvent`). Una tarea que espera al chat o una aprobación no ha terminado: sus procesos siguen.
  - Al cerrar el motor (SIGTERM o `engine.shutdown`) se matan todos (`Close`).
  - Si el motor murió de golpe (kill -9, corte de luz), el siguiente, al arrancar y antes de reanudar tareas, mata los grupos que siguen vivos (`Reap`). Un pid reutilizado por otro programa no se toca: si el líder sigue vivo, debe tener la misma hora de inicio (macOS: `sysctl kern.proc.pid`; Linux: `/proc/<pid>/stat`) y seguir siendo líder de su grupo.
  - Un proceso que termina sin que la IA lo pida (salió solo, lo detuvo el usuario, se cerró el motor) deja un aviso que va en el campo `notice` del **primer resultado** que la tarea recibe después (`run.Env.Notices`). Si la IA ya lo vio terminar con `process_read`, `process_stop` o en la espera inicial, no hay aviso.
- **Panel**: bajo los pasos de la tarea, "En marcha" lista los procesos vivos con el comando, la hora de inicio y "Detener" (clic real, `runs.stop_process`, solo desde el panel). La tarjeta de aprobación dice que el comando queda en marcha. `runs.get` trae `processes`.
- **Guarda** (ADR-0029): si la IA lee contenido externo con un proceso vivo, la guarda vale para los comandos siguientes; no mata el proceso.
- **Windows**: el grupo de procesos y `Reap` son de Unix. En Windows faltan Job Objects (TASK-043): hasta entonces `process_stop` y el fin de la tarea matan solo el proceso de la shell y `Reap` no mata nada.
- Costo: el primer mensaje crece 303 bytes (10711; las dos herramientas y la frase de `background`); la tarjeta del protocolo, 28 (582 en el motor real, tope 600).
