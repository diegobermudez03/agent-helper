# agent-helper: reglas de trabajo para Claude

Proyecto personal de Juan Diego (cuenta GitHub `diegobermudez03`), para su propio equipo Windows. Es una extensión de Chrome con un motor local que **extiende** el chat de IA que él ya usa: un botón junto al cuadro de texto decide si el siguiente mensaje se envía bajo el protocolo, y el ciclo de trabajo corre en esa misma conversación. No es un producto: no se vende, no se publica, no se distribuye (ADR-0053). El documento rector es [docs/PROJECT.md](docs/PROJECT.md).

## Este repo está aislado del resto de la máquina

Este equipo es un portátil de trabajo de Sezzle y carga instrucciones globales para los repos de Sezzle. **Aquí no aplica ninguna de ellas.** Este archivo las reemplaza por completo:

- Ignora `~/.claude/CLAUDE.md`, `~/hq` (RULES.md, INDEX.md, `/checkpoint`, `/pickup`, journal, worktrees, `Status:` lines, `hq claim`, `Worktree:` links), `~/Documents/claude/` y cualquier regla de commits, MRs, tickets o worktrees pensada para Sezzle.
- Los hooks de usuario (todos son del hub `~/hq`) están apagados en este repo con `disableAllHooks` en [.claude/settings.json](.claude/settings.json). No los vuelvas a activar.
- No uses el MCP Gateway de Sezzle, Jira, GitLab, Slack, Forge ni otras herramientas de la empresa para este proyecto, ni metas información de este proyecto en ellas.
- No uses la memoria automática de Claude (`~/.claude/projects/.../memory/`) para este proyecto. **Toda regla o aprendizaje nuevo se escribe en este archivo**, en la sección "Aprendizajes", para que solo aplique aquí.
- En sentido inverso: nada de este repo debe filtrarse a archivos globales (`~/.claude`, `~/hq`, configuración global de git).

## Rol: Claude es el piloto

- Claude decide fases, orden, tamaño de tareas, arquitectura e implementación. Implementa, prueba y revisa sin pedir confirmaciones de rutina.
- Solo se pregunta a Juan Diego por decisiones realmente grandes: cambios de alcance, algo difícil de revertir o algo que solo él puede hacer. Al preguntar: explica el efecto de cada opción, recomienda una y sigue con trabajo independiente.
- Juan Diego hace lo que Claude no puede: abrir sesiones nuevas, configurar credenciales (nunca pegadas en el chat ni en el repo), instalar en su Chrome, probar a mano con chats reales.
- Al cerrar una sesión, la respuesta termina con **una sola** próxima acción para Juan Diego, en uno de estos formatos:
  - Nueva sesión: `Siguiente paso: abre una nueva sesión en el repositorio y escribe "Lee CLAUDE.md y docs/STATUS.md y ejecuta TASK-NNN". Modelo: <Opus|Sonnet>, esfuerzo: <low|medium|high>.`
  - Depende de ti: `Siguiente paso depende de ti: <acción concreta>. Confírmalo sin pegar secretos. Retomo con TASK-NNN.`
  - Decisión: opciones, efecto, recomendación y qué tarea se retoma.

## Cómo trabaja cada sesión

1. Lee este archivo, [docs/STATUS.md](docs/STATUS.md) y la ficha `docs/tasks/TASK-NNN.md` que toque. Revisa `git status` y `git log -5`.
2. Diseña, implementa, prueba y revisa el diff. Corrige dentro de la misma sesión cuando se pueda.
3. Una tarea solo pasa a **Hecha** con evidencia reproducible desde su punto de entrada normal (comando de prueba y resultado). Si falla, queda abierta con evidencia y siguiente acción.
4. Al cerrar: actualiza la ficha (estado, evidencia), `docs/STATUS.md` (hito, tarea activa, bloqueos, próxima acción exacta) y `docs/ROADMAP.md` si cambió el plan. Commit y push.
5. Si queda contexto y la siguiente tarea es independiente, sigue con ella en la misma sesión. Pide sesión nueva cuando el contexto esté cargado o cambie mucho el tipo de trabajo.

Estados de tarea: `Pendiente`, `En curso`, `Bloqueada`, `Hecha`. Un bloqueo externo no frena tareas independientes.

Modelo sugerido por tarea: Opus con esfuerzo medio para arquitectura, protocolo, seguridad y depuración transversal. Sonnet para tareas acotadas y mecánicas. Cada ficha indica el suyo.

## Archivos de dirección

| Archivo | Uso |
|---|---|
| `docs/PROJECT.md` | Brief: qué es, para qué se optimiza, arquitectura, criterios verificables. Cambia solo con decisiones trazables (ADR). |
| `docs/ROADMAP.md` | Fases, hitos, dependencias. |
| `docs/STATUS.md` | Hito actual, tarea activa, bloqueos, evidencia, próxima acción. |
| `docs/tasks/TASK-NNN.md` | Una ficha por tarea. Plantilla en `docs/tasks/_TEMPLATE.md`. |
| `docs/adr/NNNN-*.md` | Decisiones duraderas: contexto, decisión, alternativas, consecuencias, fecha. |

**ADR-0053 es la decisión vigente.** Los ADR anteriores que reemplaza siguen en el repositorio como historia: no los tomes por reglas vivas. Los que siguen en pie están listados en ADR-0053.

## Plataforma

**Solo Windows y solo Chrome.** macOS quedó fuera con ADR-0053: no escribas archivos `_darwin.go`, ni `osascript`, ni launchd, ni rutas de `/tmp` o `/bin/sh`, ni pruebas que supongan un sistema Unix.

Aun así, el código sigue escribiéndose con cuidado de rutas: `filepath` y `string(filepath.Separator)`, nunca `"../"` a mano; lo que dependa del sistema, en archivos con sufijo `_windows.go`; una carpeta temporal corta y absoluta se pide con `internal/tmpdir`; los permisos `0600`/`0700` no existen (protege la lista de control de acceso de la carpeta, `ipc.secureDir`).

Las pruebas que necesitan un trozo de guion de shell lo sacan de la tabla de su paquete (`snips` y `procSnips` en `internal/command`, `snips` en `internal/run`, los `cmd*` de `internal/service`, todos en `*_windows_test.go`), no lo escriben en el cuerpo de la prueba. Ninguna prueba lleva ya `//go:build unix`: si escribes una que no corra en Windows, no corre en ningún sitio.

## Verificación

- **Motor**: `cd engine && go test ./... && go vet ./... && gofmt -l .` en PowerShell o en Git Bash. **Sin `-race`**: el detector pide un compilador de C que el equipo no tiene. Binario: `go run ./cmd/agentd --version`. El `go.work` de la raíz une los módulos Go.
- **Motor como servicio**: `go run ./cmd/agentd serve --dir <carpeta>` (socket `agentd.sock`, salida 5 si ya hay uno). `--scripts <carpeta>` publica cada `<nombre>.json` como proveedor simulado `script:<nombre>` (solo desarrollo). La carpeta de datos del motor es `%LOCALAPPDATA%\agent-helper`.
- **Bucle de punta a punta con modelo simulado**: `go run ./cmd/agentd run --db <tmp>\x.db --folder <dir> --script <guion.json> "<tarea>"` (con `--home -` si la carpeta de trabajo cuelga de `AppData`, como la carpeta temporal); `agentd status --db <tmp>\x.db <run-id>` muestra acciones y transiciones. Con `--model manual` el CLI imprime cada prompt y lee la respuesta pegada hasta una línea `END`. Con `--approve yes|no` decide parches y comandos sin preguntar. Usa siempre `--db` en pruebas para no tocar la base por defecto.
- **Host de Chrome** (ADR-0013): `cd engine && go test ./internal/nmhost/ ./cmd/agentd-host/ ./enginelink/`. Registrar el host para el Chrome de Juan Diego: `powershell -ExecutionPolicy Bypass -File scripts\register-host.ps1` (deja los binarios y el manifiesto en `%LOCALAPPDATA%\agent-helper-dev\bin` y lo apunta desde `HKCU\Software\Google\Chrome\NativeMessagingHosts`; `-Unregister` lo quita, `-EngineDir` usa un motor de prueba). El host abre los diálogos de carpeta y de archivo (`host.pick_folder`, `host.pick_files`) y archivos (`host.open_path`); en pruebas, `AGENT_HELPER_PICKER` y `AGENT_HELPER_OPENER` los reemplazan. **Nunca lances un diálogo ni abras un archivo real desde la sesión.**
- **Extensión**: `extension/agent-helper`, id fijo `hnpdfckddgpkleccllneojefccdpmefn`. Prueba de punta a punta en Chrome real headless contra el sitio de pruebas: `node scripts/extension-e2e.mjs` (`E2E_ONLY=<escenario>` corre uno solo; `E2E_CONSOLE=1` imprime la consola de las pestañas; `E2E_SHOTS=<carpeta>` guarda capturas del panel que luego se leen con Read). `node scripts/css-check.mjs` comprueba que `panel.css` solo use las variables de `docs/DESIGN.md`. El panel lateral se prueba abriéndolo como pestaña: `chrome-extension://<id>/sidepanel/panel.html?tab=<tabId>`. Los botones del panel solo responden a clics reales (`Input.dispatchMouseEvent`). El service worker se evalúa por CDP (`self.agentHelper.rpc`). El sitio de pruebas rechaza el clic de la extensión en enviar salvo con `?accept_synthetic=1`.
- **Sitio que imita un chat**: `node testsite/server.mjs [--port N] [--script guion.json]`.
- **Plataforma de las pruebas**: todo lo que cambie de un sistema a otro (ruta de Chrome, carpeta temporal, registro del host con guardado y restauración del valor anterior, parar el motor, selector y abridor simulados, `sqlite` con `node:sqlite`, `zipText`, `cmds` con los comandos de cada shell) está en `scripts/e2e-platform.mjs`. Un guion nuevo lo usa en lugar de escribir rutas o programas.
- **Primer mensaje**: `TestFirstMessageSize` (`engine/internal/service/firstmessage_test.go`) vigila lo que cuesta empezar un ciclo. Hoy son 7003 bytes y el techo del reenfoque (7 KB, 7168 bytes) es una comprobación aparte que no sube. Si cambias el texto que el motor envía al chat, actualiza el número y di en la ficha cuánto cuesta el cambio.
- **MCP** (ADR-0022): `cd engine && go test ./internal/mcp/... ./internal/keyring/ ./internal/files/ ./internal/httpreq/`. Servidor MCP de prueba (solo desarrollo): `go build -o <tmp>\mcp-testserver.exe ./cmd/mcp-testserver`. Un motor de prueba guarda los secretos en memoria (`agentd serve --keyring memory` o `AGENTD_KEYRING=memory`): **nunca** guardes secretos de prueba en el Administrador de credenciales real.
- **Documentos** (ADR-0025): `cd engine && go test ./internal/doctext/... ./internal/workspace/`. `read_files` saca el texto de PDF, DOCX, XLSX y PPTX en un proceso hijo (`agentd __doctext <tipo>`). Los documentos de prueba se generan con `internal/doctext/doctexttest` (nunca archivos reales en el repo).
- **Deshacer y papelera** (ADR-0028): `cd engine && go test ./internal/workspace/ ./internal/service/ ./internal/store/ -run 'Undo|Prune'`. Las copias van a `<carpeta de datos>\undo\<tarea>\<acción>\`. La papelera real solo con `AGENTD_TEST_REAL_TRASH=1`; un motor de prueba no la usa (`agentd serve --trash off`).
- **Comandos y procesos**: `cd engine && go test -count=1 -timeout 120s ./internal/command/ ./internal/run/`. Comprueba que no queden procesos huérfanos (`Get-CimInstance Win32_Process -Filter "Name='agentd.exe'"`).
- **Integración continua**: `.github/workflows/ci.yml` corre en cada push, solo Windows. **No dejes `main` en rojo.**

## Git

- Identidad configurada **solo en este repo** (`git config --local`): `Juan Diego Bermúdez Jiménez <158313944+diegobermudez03@users.noreply.github.com>`, llave SSH personal vía `core.sshCommand`, `core.hooksPath=.git/hooks` para saltarse los hooks globales de Sezzle que añaden tokens de IA. Si alguno falta, vuelve a ponerlo con `git config --local`; nunca toques la configuración global.
- Claude hace commit y push por terminal, sin pedir permiso: `git add <archivos>`, `git commit -m "mensaje"`, `git push origin <rama>`.
- **Sin atribución de IA**: nada de `Co-Authored-By`, `AI-Token`, "Generated with Claude" ni trailers similares. Antes de hacer push, revisa `git log -1 --format=%B` y si aparece algún trailer, corrígelo con `git commit --amend`.
- Mensajes en español, en imperativo y concretos (`Agrega herramienta read_file con límites de raíz`). Commits pequeños por unidad lógica.
- Trabajo directo en `main`. Ramas solo para experimentos que puedan descartarse.
- Nunca commitear secretos, `.env`, bases locales ni datos personales en fixtures.

## Aprendizajes

Reglas descubiertas durante el proyecto. Añadir aquí con fecha. Los aprendizajes de macOS, licencia, idiomas, chats, memoria, traspasos, Python y Node incluidos, banco y kit se borraron con ADR-0053; si alguna vez vuelve uno de esos temas, están en la historia de git.

### Trabajo con la sesión

- 2026-11-29: El guard de Claude Code bloquea `rm` con comodines (`dir/*`); borra archivos nombrándolos uno a uno.
- 2026-12-01: El guard de Claude Code rechaza un heredoc de Bash que contenga `$$` (no puede analizarlo). Para ediciones con JS que lo lleven, escribe el script de Python en el scratchpad con Write y ejecútalo.
- 2026-12-09: Al editar código con un guion de Python dentro de un heredoc de Bash, las secuencias `\n` o `\r` dentro de literales de Go o JavaScript se pierden en silencio y el reemplazo no encuentra nada (o peor, deja el archivo a medias). Para esos casos usa la herramienta Edit, que compara el texto tal cual.
- 2026-12-02: El guard de Claude Code bloquea descargar y ejecutar paquetes de npm (`npx -y <paquete>`) desde la sesión. La compatibilidad con servidores MCP reales la prueba Juan Diego a mano.
- 2026-11-29: El repo de GitHub es público. No subir nada que no deba ser público: claves, datos reales en fixtures, información personal.
- 2026-11-29: Nunca usar cuentas, llaves ni modelos de Sezzle dentro de la app.
- 2026-12-05: Las transcripciones de pruebas con chats reales citan archivos del equipo y no se suben: están en `.gitignore`. Las pruebas con chats reales se hacen sobre una carpeta de prueba, nunca sobre la carpeta personal de un equipo de trabajo.
- 2026-12-09: El repositorio fija LF con `.gitattributes` (`* text=auto eol=lf`) y los binarios como `binary`: el instalador de Git para Windows pone `core.autocrlf=true` y, sin eso, al clonar convierte todo a CRLF **y estropea los binarios sin bytes nulos**. Un clon anterior a `.gitattributes` se queda con esos archivos mal y `git status` no lo ve: compara `git hash-object <archivo>` con `git rev-parse HEAD:<archivo>` y, si difieren, borra el archivo y hazle `git checkout --`. En este repositorio están puestos `core.autocrlf=false` y `core.eol=lf`.

### Motor

- 2026-12-12: Una ejecución es suelta (ADR-0053, TASK-090): nace con el pedido, su proveedor y su carpeta (`run.StartRequest`), y muere con la respuesta final. No hay chat, memoria, traspaso, conversación ni título; el modo de permisos y la carpeta por defecto son ajustes globales (`store.Settings`, cuatro valores). La base tiene una sola migración, `0001_init.sql`: si cambias el esquema antes de que alguien use la herramienta, reescríbela y borra la base de desarrollo; no empieces una cadena nueva.
- 2026-12-12: El motor no sabe si el modelo es un chat web salvo por su adaptador: `driver.webPrompt()` (`recover.go`) comprueba `*model.Manual`. Lo que solo tenga sentido en el chat del usuario (hoy, reenviar las instrucciones completas tras perder el protocolo) pasa por ahí; si no, un modelo local recibe texto que no le toca.
- 2026-12-12: Las pruebas que corren todos los paquetes a la vez dejan poca CPU: una prueba que lance procesos o espere un estado por el socket no debe fijarse en un plazo corto (fallaba `TestBackgroundServer` esperando 2 s a un servidor hijo y `waitState` del arnés de `internal/service` con 10 s). Espera en bucle por la señal que de verdad buscas, con plazo holgado, y comprueba un fallo raro de tiempo corriendo ese paquete solo antes de culpar al código.
- 2026-11-29: Las migraciones del store que reconstruyen una tabla llevan la primera línea `-- foreign_keys: off`: el motor las aplica con las claves foráneas apagadas y verifica `foreign_key_check`. Sin eso, `DROP TABLE` borra en cascada las filas hijas. Prueba cada migración nueva desde una base del esquema anterior con datos.
- 2026-11-29: Las pruebas de `internal/command` lanzan procesos y comprueban que el árbol muere. Si tocas la ejecución de comandos, corre `go test -count=1 -timeout 120s ./internal/command/ ./internal/run/` y verifica que no queden procesos huérfanos. En mutaciones manuales usa siempre `go test -timeout` y restaura el archivo en un paso aparte.
- 2026-11-29: En pruebas que consultan en bucle por el socket, decodifica cada respuesta en una estructura nueva: `json.Unmarshal` sobre una reutilizada deja los campos `omitempty` ausentes con el valor anterior.
- 2026-12-01: El motor protege la carpeta personal según `Home` (ADR-0017): `service.Config.Home` y `workspace.Options.Home` (vacío = `os.UserHomeDir()`, `"-"` lo apaga). En pruebas usa siempre una carpeta personal falsa (el harness de `internal/service` ya lo hace). Toda ejecución nueva necesita `Workdir`.
- 2026-12-02: Modos de permisos (ADR-0021): toda herramienta con efectos debe pasar por `awaitOrApprove` en `internal/run/runner.go` con su propuesta guardada y declarar su `tools.Class`; si no, corre sin aprobación en cualquier modo.
- 2026-12-02: Herramientas con efectos nuevas: declara `tools.Definition.Effect` (`tools.TypedEffect(prepare, execute, status)`) y su `Class`; el runner ya las pasa por propuesta, modo de permisos, write-ahead y reconciliación. No escribas un camino propio en `runner.go`. Para que el panel la muestre, añade su vista en `service.EffectView` (`api.Effect`) y su tarjeta en `sidepanel/panel.js`; sin vista, la acción espera aprobación sin tarjeta.
- 2026-12-03: Deshacer (ADR-0028): toda herramienta que cambie archivos debe guardar su registro de deshacer **antes** del cambio, con la acción que el bucle pone en el contexto (`tools.ActionFrom`, `w.undoSlot(ctx)`); si no puede guardar la copia, no cambia nada. Añade su operación a `UndoRecord`, a `check`/`apply`/`revert` de `undo_restore.go` y a `undoSteps` del servicio. Lo que se restaura pasa por las mismas reglas que las herramientas (`undoTarget`).
- 2026-12-03: Contenido externo (ADR-0029): una herramienta que devuelva contenido que el usuario no escribió (documento, archivo descargado, web, conector) debe poner `tools.Output.External` con la fuente (o devolver `tools.ExternalError`). Una herramienta con efectos que pueda sacar datos del equipo o destruir debe tener clase comando, red o MCP, o `Guard: true`.
- 2026-12-06: Recortes: el aviso de que un resultado se cortó va en `tools.Output.More` (son los argumentos de `read_more`), nunca escrito al final del texto. Los datos de un comando (`exit_code`, `timed_out`, `duration_ms`, `cwd`, `output_id`) son campos del resultado: `status: ok` solo dice que el comando corrió.
- 2026-12-06: Herramientas ocultas: `tools.Definition.Hidden` deja aceptar un nombre retirado sin anunciarlo. `Registry.Definitions()` y `Names()` no las devuelven; para la clase de permiso, los efectos o si existe una herramienta usa `Registry.Get`/`Has`.
- 2026-12-06: La terminal no guarda estado: `command.Runner.Prepare(args)` resuelve `cwd` contra la carpeta de trabajo y cada comando empieza ahí. Un guion o una prueba que haga `cd` no debe esperar que el siguiente siga en esa carpeta.
- 2026-12-06: Aprobar por intención: las acciones con efectos de un paso se proponen juntas (`proposeAhead`) y nada corre hasta decidirlas todas. Una prueba con dos o más acciones con efectos en un paso ve la tarjeta del paso, no una tras otra. Un parche de varios archivos guarda el deshacer de cada archivo en `<acción>-f<n>` (`workspace.PartActionID`).
- 2026-12-06: Ignorados: `list_dir`, `search_files`, `find_files` y el mapa saltan `workspace.DefaultSkipDirs` y el `.gitignore` de la raíz con `w.ignorer(root, include)`; una herramienta nueva que recorra carpetas debe usarlo y escribir `ig.summary(...)`. Una prueba que espere ver `dist`, `build`, `out` o `target` debe pasar `include_ignored`.
- 2026-12-06: Procesos en segundo plano: un proceso de `run_command {background: true}` no depende del contexto del driver: vive en `command.Procs`, uno por motor, y muere por `StopRun`, `Close` o `Reap`. Una prueba que lance uno debe cerrar su `Procs` o terminar la tarea. Para servir HTTP en una prueba sin depender del equipo: `commandtest.MaybeServe()` en `TestMain`. Un aviso para la IA que no es de una acción va en `ToolResult.Notice`, nunca dentro de `output`.
- 2026-12-06: Binarios de las tareas: todo contenido binario que llegue a una herramienta se guarda con `files.Store.Save(ctx, …)`, que necesita la acción en el contexto; nunca lo metas en el texto para la IA ni en la base.
- 2026-12-02: Documentos (ADR-0025): la extracción corre en un proceso hijo del propio motor porque el lector de PDF puede quedarse en un bucle o entrar en pánico; nunca la muevas a una goroutine. Un paquete que pruebe `doctext.Subprocess` usa su binario de prueba como hijo con `TestMain`.
- 2026-12-09: Documentos: un formato con una extracción distinta (Excel con fórmulas) es otro `doctext.Kind`, no un parámetro. Un formato nuevo necesita su caso en `Detect`, `Extract`, `Label` y el texto de las descripciones. Los atributos XML con el mismo nombre local y otro espacio se distinguen por `Name.Space`.
- 2026-12-02: Los PDF que imprimen los navegadores (Skia) usan fuentes Type 3 con `/Encoding` propia y `ToUnicode`; un lector que no la use saca letras desplazadas. Si cambias `engine/internal/pdf`, corre `TestPDF` y anota el cambio en su README.
- 2026-12-09: `html.Parse` falla con un árbol de más de 512 niveles. Nunca devuelvas el HTML crudo como respaldo de una extracción fallida: `plainText` saca el texto con el tokenizador.
- 2026-12-09: Web legible (ADR-0050): `http_request` devuelve una página HTML como texto legible por defecto. Un guion o prueba que espere el HTML debe pedir `as: "raw"`. Toda herramienta que escriba en la carpeta contenido que no viene de la IA usa `workspace.PlanSave` al proponer y `SaveData` al ejecutar.
- 2026-12-02: `go vet` falla con "invalid BOM in the middle of the file" si un literal de runa lleva el carácter invisible en vez de su escape: escribe `'\ufeff'`, `'\u00ad'`, `'\u00a0'`.
- 2026-12-02: MCP (ADR-0022): `mcp_list` y `mcp_call` se registran siempre, haya o no servidores, para que las instrucciones no cambien al configurar uno. Las pistas `readOnlyHint`/`destructiveHint` del servidor nunca saltan una aprobación.
- 2026-12-05: Conectores remotos (ADR-0036): los tokens de OAuth viven solo en el llavero (`mcp-oauth/<id>`), con la URL para la que valen; nunca en la base, la API, el panel ni el registro. Todo cambio de URL o quitar el conector debe borrar la sesión (`forgetAuth`). Toda petición del motor a un servidor remoto usa `mcp.HTTPClient` y toda URL pasa por `mcp.CheckURL` (y `checkEndpoint` en `internal/oauth`). En el registro, los errores de los conectores van con `%q`.

### Windows

- 2026-12-09: `run_command` usa PowerShell y el comando viaja en un guion `.ps1` en UTF-8 con marca de orden de bytes (`internal/command/shell_windows.go`), no por la línea de órdenes ni por la entrada estándar. El guion fija la salida en UTF-8 y pone UTF-8 por defecto en `Out-File`, `Set-Content` y `Add-Content`: sin eso, `comando > archivo.txt` guarda UTF-16 en PowerShell 5.1. El código de salida se propaga a mano (`exit $LASTEXITCODE`). El nombre de una variable para la IA sale de `command.EnvRef`, nunca escrito a mano.
- 2026-12-09: El árbol de procesos es un Job Object (`internal/winjob`), que se asigna **después** de arrancar el proceso (`afterStart`). Un lanzador nuevo debe llamar a `newProcessGroup` antes y a `afterStart` después, o sus hijos sobrevivirán. No hay interrupción suave: al vencer un plazo se termina el trabajo entero. Con `KILL_ON_JOB_CLOSE`, un proceso en segundo plano muere con el motor.
- 2026-12-09: Un `.cmd` o `.bat` con una ruta que lleva espacios no se puede lanzar tal cual: `cmd.exe` quita las comillas de los extremos y la ruta se parte. Todo lo que lance el motor y pueda ser un guion por lotes va envuelto en `cmd.exe /s /c "…"`.
- 2026-12-09: El canal con Chrome es un socket de dominio Unix (Go lo admite desde Windows 10 1803); lo que protege la carpeta del motor es una lista de control de acceso propia, sin herencia y solo para el usuario (`ipc.secureDir`). No compruebes permisos `0600`/`0700`. El candado de instancia única es `LockFileEx`. Un motor muerto de golpe deja el archivo del socket; el siguiente lo borra.
- 2026-12-09: La carpeta temporal del usuario cuelga de `AppData`, que el motor rechaza como carpeta de trabajo. Una prueba que necesite trabajar ahí usa una carpeta personal falsa (`--home`, `AGENTD_HOME`). Para una carpeta temporal corta y absoluta usa `internal/tmpdir`.
- 2026-12-09: No se puede reemplazar un ejecutable en marcha, pero sí apartarlo: `rename` del viejo y mover el nuevo a su sitio.
- 2026-12-09: Chrome solo busca los hosts de Native Messaging en el registro (`HKCU\Software\Google\Chrome\NativeMessagingHosts\<nombre>`), que es del usuario y no del perfil: una prueba que registre el suyo pisa el del equipo. `scripts/e2e-platform.mjs` guarda el valor anterior y lo devuelve al terminar.
- 2026-12-09: Los secretos van al Administrador de credenciales (`internal/keyring/system_windows.go`), con el nombre `agent-helper:<clave>` y un límite de 2560 bytes por credencial (los valores largos se parten). Una prueba que toque el llavero real usa un servicio propio y lo borra al terminar.
- 2026-12-09: Los diálogos de carpetas y archivos los abre `powershell.exe -STA` con Windows Forms; nunca `pwsh`. En las pruebas, el selector y el abridor simulados son `.cmd`, y lo que tiene que ser un ejecutable de verdad sale de `engine/cmd/faketool`.
- 2026-12-09: Rutas que no son archivos (ADR-0052): `clean` rechaza los dispositivos reservados (`CON`, `nul.txt`), los flujos alternativos (`notas.txt:oculto`) y los nombres que terminan en espacio o punto. Al resolver, la ruta pasa a su nombre largo: el corto de 8.3 abría `credentials.json` sin que la lista de secretos lo reconociera. Toda herramienta que resuelva rutas pasa por `clean` y `resolve`, nunca por `filepath.Join` a secas.
- 2026-12-09: La carpeta temporal del equipo de la integración continua lleva un nombre corto de 8.3 en medio. Una prueba que compare rutas puede pasar aquí y fallar allí. Para reproducirlo: crea una carpeta de nombre largo, mira su nombre corto (`cmd /c for %I in (<ruta>) do @echo %~sI`) y corre las pruebas con `TEMP` y `TMP` apuntando a él.
- 2026-12-09: Lo que escribe un `.cmd` o el portapapeles de Chrome lleva CRLF; al comparar texto de una prueba, normaliza los saltos de línea primero.
- 2026-12-09: `fs.existsSync()` de Node **no ve un socket de dominio Unix** (`stat` falla con EACCES): para saber si el motor sirve su socket, mira la carpeta con `readdirSync`.
- 2026-12-09: Un `import()` dinámico con una ruta absoluta (`c:\…`) falla en Node (`ERR_UNSUPPORTED_ESM_URL_SCHEME`): pásala por `pathToFileURL(...).href`.
- 2026-12-09: Una prueba de punta a punta que se corta deja el motor corriendo, y le roba CPU a la siguiente, que empieza a fallar por los plazos. Los guiones llaman a `killStaleTestEngines()` al empezar; si ves fallos raros de tiempo, comprueba primero que no quedan motores de pruebas vivos.

### Extensión y panel

- 2026-11-29: Los archivos de `content_scripts` comparten un único ámbito global: un `const` o `function` de primer nivel con el mismo nombre en dos archivos rompe la carga, y un `const CSS` taparía `window.CSS`. El controlador va envuelto en una IIFE y cada archivo expone lo suyo en `self.AH` / `self.AHPanel`.
- 2026-11-29: Chrome de marca ignora `--load-extension`. Para cargar una extensión en pruebas: `--remote-debugging-pipe --enable-unsafe-extension-debugging` y `Extensions.loadUnpacked` por CDP; luego `Runtime.evaluate` en el service worker. Al lanzar Chrome desde Node no le pases tu stderr (`inherit`): sus procesos auxiliares lo dejan abierto y el comando se cuelga. En scripts de Node que sirven y a la vez lanzan Chrome, nunca uses `execFileSync`: bloquea el servidor.
- 2026-12-01: El controlador vive en el script de contenido y el panel es solo vista; no muevas lógica de envío o lectura al panel (cerrarlo pararía el ciclo). Chrome headless no muestra paneles laterales: en pruebas se abre `panel.html?tab=<id>` como pestaña. El evento `toggle` de `<details>` salta también al crear el elemento abierto: para recordar lo que eligió el usuario, escucha el clic (`isTrusted`) en el `summary`.
- 2026-12-01: En Chrome headless, una pestaña oculta sin actividad deja de ejecutar los temporizadores. En las pruebas donde todo pasa en el panel, ábrelo en otra ventana (`Target.createTarget {newWindow: true}`).
- 2026-12-02: Sitios del modo asistido (ADR-0024): el sitio sale de la dirección (`siteFor`), no solo del host: en el sitio de pruebas `/g/` es Gemini y `/d/` DeepSeek. Un sitio nuevo necesita su variante en `adapters.js`, su entrada en `ADAPTERS`, el host en `manifest.json` y una variante del sitio de pruebas. Si el sitio muestra el razonamiento junto a la respuesta, `messageText` debe descartarlo. Donde enviar y detener son el mismo botón, `sendButton()` nunca devuelve el de detener.
- 2026-12-02: Gemini real pega el texto oculto "Dijiste" delante de la primera línea del mensaje del usuario: todo lo que lea marcas u otro texto debe usar `messageText`, nunca `textContent`.
- 2026-12-05: `messageText` devuelve cada bloque de código de la página entre tildes con su texto exacto y sin tocar sus líneas vacías: el motor depende de eso para escribir archivos byte a byte. En los editores `contenteditable` del sitio de pruebas el texto enviado se registra con los saltos de línea doblados: compara con expresiones que lo toleren.
- 2026-12-02: El panel muestra el texto de la IA con `sidepanel/markdown.js`: nunca pasa por `innerHTML` (solo nodos y texto; enlaces solo http, https o mailto). El sitio de pruebas solo reconoce cercas ``` al principio de una línea, como un chat real.
- 2026-12-05: En el panel, `replaceChildren(a, cond && b)` dibuja el texto "false" cuando la condición falla: pasa las listas con condiciones por `kids(...)` o `h(...)`.
- 2026-12-05: El panel puede hablar con un motor más viejo que la extensión. Un campo nuevo de la API que falte en la respuesta no debe dejar la vista en "Consultando…": dilo y vuelve a preguntar solo.
- 2026-12-08: En el Chrome de las pruebas, un elemento dentro de un `<details>` cerrado sigue dando tamaño en `getBoundingClientRect`. El clic de prueba (`q.click`) sube por los `<details>` cerrados y los abre con un clic real en su `summary`, y pulsa la pestaña si el control está en otra vista. `innerText` solo ve lo visible.
- 2026-12-05: Interfaz: antes de tocar el panel, lee `docs/DESIGN.md`. Nada de degradados, brillos, vidrio, emojis como iconos, insignias decorativas ni movimiento en bucle que no indique actividad real; texto de 12 px como mínimo; un aviso visible no pasa de 30 palabras. Las capturas se revisan una por una con `E2E_SHOTS`.
- 2026-12-08: Textos: "la IA" es quien responde y propone; "Agent Helper", quien actúa en el equipo (nunca en primera persona: "No se pudo…"); "el sitio" (o su nombre) es la página de ChatGPT o Gemini. Los botones dicen qué hacen y sobre qué ("Crear notes.txt").
- 2026-12-08: Pasos legibles: cada herramienta que la IA puede llamar tiene su frase en `STEP_TEXT` de `sidepanel/panel.js` (pasado para "hecho" y un infinitivo para "Quiere …", "No se pudo …"). Una herramienta nueva sin entrada se ve con su nombre técnico. El texto técnico de una acción está en `[name=tech-line]` dentro del paso (plegado).
- 2026-12-08: Archivos de una tarea: `runs.files` sale de los registros de deshacer y de lo que cambió en las carpetas de los comandos; el host solo abre rutas de esa lista (`nmhost.CheckOpenPath`). `host.open_path` y `runs.files` son `PANEL_ONLY` en el service worker: la página y la IA nunca abren un programa.
- 2026-12-09: El service worker mantiene un puerto abierto con el host; en una prueba que cambie el manifiesto del host, suelta antes el puerto (`port?.disconnect(); port = null; ready = null`).
- 2026-12-09: El sitio de pruebas mete `?var=` dentro del bloque JSON de una respuesta: escapa el valor como cadena JSON, porque una ruta de Windows lleva barras invertidas y `\bin` se leería como un carácter de control.

### Protocolo

- 2026-12-01: Cambiar el texto que el motor envía al chat (instrucciones, marcas, recortes) cambia lo que ve la IA. Lo que no quepa en `max_message_bytes` se recorta (el aviso va en `More`) y se lee con `read_more`; nunca partir resultados en mensajes seguidos sin que la IA los pida.
- 2026-12-05: Protocolo de bloques: el texto largo de una llamada va en bloques entre cuatro tildes con la etiqueta en la primera línea de dentro (`@<nombre>` para `<campo>_block`). Un guion del sitio de pruebas o una prueba que use bloques no pasa por `chatSim.drive` (envuelve la respuesta en ```json): usa `driveRaw`.
- 2026-12-06: Cada mensaje del motor después del primero termina con la tarjeta del protocolo, que trae ```` ```json ````. En pruebas, los resultados se leen por su línea, tras "Results of your tool calls, as JSON:" (`resultsIn`), nunca buscando el último `}]`. La tarjeta nombra todas las herramientas: registrar una nueva la alarga y debe seguir por debajo de 600 bytes.
- 2026-12-05: Cada error de formato de la IA cuesta un mensaje del cupo del chat: al diseñar un cambio del protocolo, cuenta cuántos mensajes gasta en el peor caso.
- 2026-12-06: Para ver lo que la extensión entregó de verdad, lee `steps.raw` de la tarea en la base del motor (`sqlite3 -readonly`): la transcripción copiada de la página pierde las cercas.
- 2026-12-12: Protocolo v4 (TASK-091): la respuesta final es prosa. `ParseText` busca objetos `{"type":"tool_calls"}`; si no hay ninguno, la respuesta entera es la final. Solo tres cosas gastan un mensaje en una corrección: un objeto de llamadas cortado, un objeto con `calls` o `tool` sin `"type":"tool_calls"` (quiso llamar: cerrar el ciclo en silencio sería peor) y una herramienta o unos argumentos inválidos. Una prueba que use una respuesta en prosa para provocar un error de contrato ya no sirve: usa una herramienta inexistente.
- 2026-12-12: Como la respuesta final ya no va en un bloque, `scanBlocks` quita del texto que se escanea las cercas con lenguaje que no sea `json` (```` ```go ````, ```` ```text ````): un ejemplo del protocolo dentro de la respuesta final no debe ejecutarse. Un ejemplo dentro de ```` ```json ```` sí se tomaría por una llamada.
- 2026-12-12: La versión del protocolo del chat es `protocol.ChatVersion` (hoy 4, la de la marca `[agent-helper:4 …]`), distinta de `ipc.ProtocolVersion` (hoy 5, el canal motor ↔ clientes), aunque `protocol.Version` sea un alias de la segunda. `markerPrefix` y su expresión regular se arman con `ChatVersion` para que no se separen. Cada mensaje del motor empieza con `protocol.Notice`, una línea en español para la persona, antes de la marca.
- 2026-12-12: Las herramientas se presentan a la IA con `tools.Definition.Short()`: `Brief` (una línea) o la primera frase de `Description`. `help {"tool":"<name>"}` da la completa. Una herramienta nueva sin `Brief` cuyo `Description` tenga un `. ` temprano (`e.g. …`) sale cortada a media frase: dale `Brief`.
