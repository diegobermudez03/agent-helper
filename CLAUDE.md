# agent-helper: reglas de trabajo para Claude

Proyecto personal de Juan Diego (cuenta GitHub `diegobermudez03`). Es una aplicación de escritorio local de agentes de IA. El documento rector es [docs/Proyecto_agente_local.docx](docs/Proyecto_agente_local.docx) y su versión de trabajo es [docs/PROJECT.md](docs/PROJECT.md).

## Este repo está aislado del resto de la máquina

Este equipo es un portátil de trabajo de Sezzle y carga instrucciones globales para los repos de Sezzle. **Aquí no aplica ninguna de ellas.** Este archivo las reemplaza por completo:

- Ignora `~/.claude/CLAUDE.md`, `~/hq` (RULES.md, INDEX.md, `/checkpoint`, `/pickup`, journal, worktrees, `Status:` lines, `hq claim`, `Worktree:` links), `~/Documents/claude/` y cualquier regla de commits, MRs, tickets o worktrees pensada para Sezzle.
- Los hooks de usuario (todos son del hub `~/hq`) están apagados en este repo con `disableAllHooks` en [.claude/settings.json](.claude/settings.json). No los vuelvas a activar.
- No uses el MCP Gateway de Sezzle, Jira, GitLab, Slack, Forge ni otras herramientas de la empresa para este proyecto, ni metas información de este proyecto en ellas.
- No uses la memoria automática de Claude (`~/.claude/projects/.../memory/`) para este proyecto. **Toda regla o aprendizaje nuevo se escribe en este archivo**, en la sección "Aprendizajes", para que solo aplique aquí.
- En sentido inverso: nada de este repo debe filtrarse a archivos globales (`~/.claude`, `~/hq`, configuración global de git).

## Rol: Claude es el piloto

- Claude decide fases, orden, tamaño de tareas, arquitectura e implementación. Implementa, prueba y revisa sin pedir confirmaciones de rutina.
- Solo se pregunta a Juan Diego por decisiones realmente grandes: dinero, cuentas o servicios externos, publicación, cambios de alcance o de modelo de negocio, o algo difícil de revertir. Al preguntar: explica el efecto de cada opción, recomienda una y sigue con trabajo independiente.
- Juan Diego hace lo que Claude no puede: abrir sesiones nuevas, crear cuentas, configurar credenciales (nunca pegadas en el chat ni en el repo), pagar, instalar en equipos reales, probar en físico, aprobar publicaciones.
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

Modelo sugerido por tarea: Opus con esfuerzo medio para arquitectura, seguridad, pagos, costos y depuración transversal. Sonnet para tareas acotadas y mecánicas. Cada ficha indica el suyo.

## Archivos de dirección

| Archivo | Uso |
|---|---|
| `docs/PROJECT.md` | Brief de producto: alcance y criterios verificables. Cambia solo con decisiones trazables (ADR). |
| `docs/ROADMAP.md` | Fases, hitos, dependencias y estimación revisada. |
| `docs/STATUS.md` | Hito actual, tarea activa, bloqueos, evidencia, próxima acción. |
| `docs/tasks/TASK-NNN.md` | Una ficha por tarea: objetivo, dependencias, aceptación, estado, evidencia. Plantilla en `docs/tasks/_TEMPLATE.md`. |
| `docs/adr/NNNN-*.md` | Decisiones duraderas: contexto, decisión, alternativas, consecuencias, fecha. |

## Git

- Identidad configurada **solo en este repo** (`git config --local`): `Juan Diego Bermúdez Jiménez <158313944+diegobermudez03@users.noreply.github.com>`, llave SSH personal vía `core.sshCommand`, `core.hooksPath=.git/hooks` para saltarse los hooks globales de Sezzle que añaden tokens de IA. Si alguno falta, vuelve a ponerlo con `git config --local`; nunca toques la configuración global.
- Claude hace commit y push por terminal, sin pedir permiso: `git add <archivos>`, `git commit -m "mensaje"`, `git push origin <rama>`.
- **Sin atribución de IA**: nada de `Co-Authored-By`, `AI-Token`, "Generated with Claude" ni trailers similares. Antes de hacer push, revisa `git log -1 --format=%B` y si aparece algún trailer, corrígelo con `git commit --amend`.
- Mensajes en español, en imperativo y concretos (`Agrega herramienta read_file con límites de raíz`). Commits pequeños por unidad lógica.
- Trabajo directo en `main` mientras sea un proyecto de una persona. Ramas solo para experimentos que puedan descartarse.
- Nunca commitear secretos, `.env`, bases locales ni datos personales en fixtures.

## Verificación

Comandos de verificación por componente (se completan a medida que existan):

- Motor: `cd engine && go test -race ./... && go vet ./... && gofmt -l .` (confirmado en TASK-002 y TASK-005). Binario: `go run ./cmd/agentd --version`. El `go.work` de la raíz une los módulos Go.
- Motor como servicio: `go run ./cmd/agentd serve --dir /tmp/<algo>` (socket `agentd.sock` 0600, salida 5 si ya hay uno). En pruebas usa siempre `--dir` en `/tmp`: las rutas de `t.TempDir()` en macOS no caben en el socket. `--scripts <carpeta>` (o `$AGENTD_SCRIPTS`) publica cada `<nombre>.json` como proveedor simulado `script:<nombre>` (solo desarrollo). La API de ejecuciones está en `engine/api` (ADR-0008); se prueba a mano con `nc -U <dir>/agentd.sock` mandando primero `hello` (usa `printf '%s'`, no `echo`: el `echo` de zsh rompe los `\n` del JSON).
- App (desde `desktop/`): `go test -race .` (la prueba de `.` compila el `agentd` real y recorre la API como la UI) y `cd frontend && pnpm exec tsc --noEmit`. Si cambian los métodos de `EngineService` o los tipos de `engine/api`: `~/go/bin/wails3 generate bindings -clean=true -ts -i`. Empaquetar: `~/go/bin/wails3 package` → `bin/AgentHelper.app`. Para abrirla sin tocar la base real: `AGENT_HELPER_DIR=/tmp/<algo> [AGENTD_SCRIPTS=<guiones>] bin/AgentHelper.app/Contents/MacOS/AgentHelper`; el motor que lanza queda vivo al cerrarla (`pkill -TERM -f "agentd serve --dir /tmp/<algo>"`).
- Host de Chrome (ADR-0013): `cd engine && go test -race ./internal/nmhost/ ./cmd/agentd-host/ ./enginelink/`. Prueba en Chrome real (headless, perfil y motor en `/tmp`): `node scripts/host-e2e.mjs`. Registrar el host en el Chrome de Juan Diego: `scripts/register-host.sh [--extension-id <id>]` (sin id autoriza `extension/host-test`). El host abre el diálogo de carpetas (`host.pick_folder`, ADR-0015). En pruebas, `AGENT_HELPER_PICKER=<comando>` (o `register-host.sh --picker`) lo reemplaza: el comando imprime la ruta, o sale con 1 si se cancela. Nunca lances el diálogo real desde la sesión: espera a una persona.
- Extensión (TASK-015, TASK-020, TASK-021, ADR-0019, ADR-0020): `extension/agent-helper`, id fijo `hnpdfckddgpkleccllneojefccdpmefn`. Prueba de punta a punta en Chrome real headless contra el sitio de pruebas (perfil, motor y proyectos en `/tmp`): `node scripts/extension-e2e.mjs` (~6 min; `E2E_ONLY=modes` corre solo los modos de envío, ~1 min; `E2E_ONLY=commands`, solo los comandos de terminal; `E2E_CONSOLE=1` imprime la consola de las pestañas del chat, scripts de contenido incluidos). Con `E2E_SHOTS=<carpeta>` guarda capturas del panel, que luego se leen con Read. El panel lateral se prueba abriéndolo como pestaña: `chrome-extension://<id>/sidepanel/panel.html?tab=<tabId>` (el tabId está en `data-tab-id` del indicador de la página). Atributos para depurar: en el panel, `<body data-connected|page|variant|phase|run-state|run-id|project-id|view>`; en la página, el indicador `#agent-helper-root` (shadow DOM, `data-tab-id|page|variant|phase|run-state`). Los botones del panel solo responden a clics reales (`Input.dispatchMouseEvent`). El service worker se evalúa por CDP (`self.agentHelper.rpc`) para simular acciones del usuario en el motor. El sitio de pruebas rechaza el clic de la extensión en enviar salvo con `?accept_synthetic=1`.
- Kit de validación (TASK-017): `scripts/build-tester-kit.sh` → `dist/agent-helper-kit-<versión>.zip` (binarios universales, extensión sin `matches` de pruebas, `kit/practica`, `kit/instalar.sh`, `kit/desinstalar.sh`). Prueba en Chrome real con `HOME` falso en `/tmp` y el kit en cuarentena: `node scripts/kit-e2e.mjs`. Las fuentes del instalador están en `kit/`; el guion de las sesiones en `docs/validacion/`.
- Sitio que imita un chat (TASK-014): `node testsite/server.mjs [--port N] [--script guion.json]` y, en Chrome real headless, `node scripts/testsite-e2e.mjs`.
- Sesión asistida (ADR-0012, protocolo v2 en ADR-0018): chat con proveedor `assisted:chatgpt` → `runs.start` → `runs.get` hasta `awaiting_reply` y leer `pending_prompt` (empieza con `[agent-helper:2 run=… step=…]`) → `runs.reply {run_id, step: <step_count>, text}`. Rechazo por largo: `runs.message_too_long {run_id, step}` y volver a leer `pending_prompt`. En el sitio de pruebas, `?maxlen=<n>` rechaza mensajes más largos como lo haría un chat real. Para un cliente a mano por el socket, un script de Python con `socket.AF_UNIX` es más cómodo que `nc` (lee una línea por petición).
- Bucle de punta a punta con modelo simulado: `go run ./cmd/agentd run --db /tmp/x.db --project <dir> --script <guion.json> "<tarea>"`; `agentd status --db /tmp/x.db <run-id>` muestra acciones y transiciones (TASK-005). Con `--model manual` el CLI imprime cada prompt y lee la respuesta pegada hasta una línea `END` (TASK-010). Usa siempre `--db` en pruebas para no tocar la base por defecto. Las salidas de `run_command` quedan junto a la base, en `<carpeta de --db>/outputs/<proyecto>/` (TASK-026). Con `--approve yes|no` el CLI decide parches y comandos sin preguntar.

## Aprendizajes

Reglas descubiertas durante el proyecto. Añadir aquí con fecha.

- 2026-11-29: El repo de GitHub es público por decisión de Juan Diego. No subir nada que no deba ser público: claves, datos reales en fixtures, información personal.
- 2026-11-29: Nunca usar cuentas, llaves ni modelos de Sezzle (incluida la cuenta de Claude de la empresa como API) dentro de la app. Para desarrollo se usa Ollama local (ADR-0004).
- 2026-11-29: Las pruebas de `internal/command` (antes `internal/testrun`) lanzan procesos y comprueban que el árbol muere. Si tocas `proc_unix.go` o la ejecución de comandos, corre `go test -count=1 -timeout 120s ./internal/command/ ./internal/run/` y verifica que no queden `sleep` huérfanos (`pgrep -f 'sleep 300'`). En mutaciones manuales usa siempre `go test -timeout` y restaura el archivo en un paso aparte: una mutación del grupo de procesos cuelga la prueba (y en macOS no existe el comando `timeout`).
- 2026-11-29: Desde la sesión no se puede capturar la pantalla ni controlar ventanas con `osascript` (macOS pide permisos y el comando se cuelga). La verificación de la app se hace por procesos, socket y registro; la revisión visual queda para Juan Diego.
- 2026-11-29: El guard de Claude Code bloquea `rm` con comodines (`dir/*`); borra archivos nombrándolos uno a uno.
- 2026-11-29: La UI sí se puede revisar a ojo desde la sesión: `cd desktop/frontend && node preview/shoot.mjs <carpeta>` compila el frontend con el motor simulado de `preview/mock.ts` y guarda capturas clara y oscura con Chrome headless; luego se leen con Read. Si cambia la API, actualiza el mock (tsc lo exige). En scripts de Node que sirven y a la vez lanzan Chrome, nunca uses `execFileSync`: bloquea el servidor y se cuelga.
- 2026-11-29: El Word y `PROJECT.md` se generaron con IA: si difieren de lo que dice Juan Diego, manda Juan Diego. El núcleo del producto son las cuentas gratuitas de chats web del usuario (ChatGPT, Gemini, DeepSeek…); Ollama es solo para pruebas y no es una función del producto (ADR-0009).
- 2026-11-29: Forma del producto (ADR-0011, el envío lo actualiza ADR-0016, ver abajo): el usuario trabaja en el chat del proveedor; nunca extraer tokens ni llamar al backend privado del sitio. El escritorio es solo el motor en segundo plano; la app Wails es consola de desarrollo y no se invierte más en ella.
- 2026-11-29: Las migraciones del store que reconstruyen una tabla (p. ej. para cambiar un `CHECK`) llevan la primera línea `-- foreign_keys: off`: el motor de migraciones las aplica con las claves foráneas apagadas y verifica `foreign_key_check`. Sin eso, `DROP TABLE` borra en cascada las filas hijas. Prueba cada migración nueva desde una base del esquema anterior con datos (`internal/store/migrate_test.go`).
- 2026-11-29: Chrome no puede ejecutar un host de Native Messaging (ni nada) dentro de `~/Documents`: el puerto se cierra con "Native host has exited" y el host ni arranca (TCC). Los binarios del host van fuera del repo (`register-host.sh` usa `~/Library/Application Support/agent-helper-dev/bin`, o `/tmp` en pruebas).
- 2026-11-29: Chrome de marca ignora `--load-extension`. Para cargar una extensión en pruebas: `--remote-debugging-pipe --enable-unsafe-extension-debugging` y `Extensions.loadUnpacked` por CDP (ver `scripts/host-e2e.mjs`); luego `Runtime.evaluate` en el service worker. Al lanzar Chrome desde Node no le pases tu stderr (`inherit`): sus procesos auxiliares lo dejan abierto y el comando se cuelga.
- 2026-11-29: En pruebas que consultan en bucle por el socket, decodifica cada respuesta en una estructura nueva: `json.Unmarshal` sobre una reutilizada deja los campos `omitempty` ausentes con el valor anterior.
- 2026-11-29: En macOS el motor guarda la raíz de un proyecto ya resuelta: `/tmp/x` queda como `/private/tmp/x`. En pruebas, compara rutas de proyectos con `endsWith` o resuélvelas antes.
- 2026-11-30: Si cambian los métodos del motor, el motor que ya corre en el equipo de Juan Diego sigue siendo el viejo (el host lo reutiliza si el protocolo coincide). Antes de una prueba manual, hay que pedirle que lo cierre (`pkill -TERM -f "agentd serve"`) y que vuelva a ejecutar `scripts/register-host.sh`.
- 2026-11-29: Los archivos de `content_scripts` de la extensión comparten un único ámbito global: un `const` o `function` de primer nivel con el mismo nombre en dos archivos rompe la carga, y un `const CSS` taparía `window.CSS`. El controlador va envuelto en una IIFE y cada archivo expone lo suyo en `self.AH` / `self.AHPanel`.
- 2026-12-01: macOS mata (`Killed: 9`) un binario sin firma de Apple que lleve `com.apple.quarantine` (todo lo que sale de un .zip descargado). El instalador del kit la quita con `xattr -dr`; la firma ad hoc (`codesign -s -`) solo basta sin cuarentena. Para probar instalaciones sin tocar el equipo real: `HOME=<carpeta en /tmp>` y Chrome con `--user-data-dir=$HOME/Library/Application Support/Google/Chrome --use-mock-keychain` (ahí busca el manifiesto del host); el motor toma su carpeta de ese `HOME`.
- 2026-12-01: ADR-0016 reemplaza la forma del producto de ADR-0011: el chat del producto es el panel lateral de Chrome; envío por defecto "aprobar en el panel y la extensión envía"; modo automático opcional (ChatGPT, Gemini, DeepSeek; nunca Claude) con aviso de riesgo e intervalo mínimo entre mensajes. **Sin camuflaje**: no implementar aleatoriedad para parecer humano, tecleo simulado, `chrome.debugger` ni eventos con `isTrusted` forzado en la página del proveedor; si un sitio rechaza el envío de la extensión, ese sitio usa el modo manual. Proyecto ≠ directorio; directorio por defecto, la carpeta personal.
- 2026-12-01: Protocolo v2 (ADR-0018): cambiar el texto que el motor envía al chat (prompts, marcas, recortes) cambia lo que ve la IA en conversaciones ya empezadas. Las instrucciones van una vez por conversación (`runs.intro`), así que un cambio de reglas no llega a un chat abierto hasta un ciclo con `fresh_conversation`. Lo que no quepa en `max_message_bytes` se recorta con aviso y se lee con `read_output`; nunca partir resultados en mensajes seguidos sin que la IA los pida.
- 2026-12-01: El guard de Claude Code rechaza un heredoc de Bash que contenga `$$` (no puede analizarlo). Para ediciones con JS que lo lleven, escribe el script de Python en el scratchpad con Write y ejecútalo.
- 2026-12-01: El motor protege la carpeta personal según `Home` (ADR-0017): `service.Config.Home` y `workspace.Options.Home` (vacío = `os.UserHomeDir()`, `"-"` lo apaga). En pruebas usa siempre una carpeta personal falsa en `/tmp` (el harness de `internal/service` ya lo hace con `h.home`); si no, una raíz de prueba dentro de la personal real podría chocar con `CheckRoot`. Toda ejecución nueva necesita `Workdir` (lo pone el runner desde el proyecto).
- 2026-12-01: Panel lateral (ADR-0019): el controlador vive en el script de contenido y el panel es solo vista; no muevas lógica de envío o lectura al panel (cerrarlo pararía la tarea). Chrome headless no muestra paneles laterales y `chrome.sidePanel.open` exige un gesto en la barra: en pruebas se abre `panel.html?tab=<id>` como pestaña. El evento `toggle` de `<details>` salta también al crear el elemento abierto: para recordar lo que eligió el usuario, escucha el clic (`isTrusted`) en el `summary`.
- 2026-12-01: En una ejecución asistida, `Run.step_count` es 0 mientras espera la respuesta al primer mensaje; la marca `[agent-helper:2 … step=N]` lleva `step_count + 1` y `runs.reply` usa `step_count`. No los confundas.
- 2026-12-01: En Chrome headless, una pestaña oculta sin actividad deja de ejecutar los temporizadores (el ciclo del script de contenido se para; CDP sigue respondiendo). En las pruebas donde todo pasa en el panel, ábrelo en otra ventana (`Target.createTarget {newWindow: true}`) para que chat y panel sigan visibles, como en Chrome real. Tras navegar la pestaña del chat, espera a que el panel se reconecte (`data-connected` y la vista nueva) antes de mandar órdenes.
- 2026-12-01: Alcance de Juan Diego (ADR-0021): la IA trabaja como Claude Code, con **cualquier comando de terminal**, red, cambios de archivos y MCP; si cada acción se aprueba depende del modo de permisos que elija el usuario. **Nunca** herramientas específicas de un lenguaje de programación (el `run_tests` de `go test` fue un error de alcance y se retira). Las operaciones propias (navegar, leer, editar, borrar, HTTP) son facilidades: la IA también puede hacerlo por terminal.
- 2026-12-02: `run_command` (ADR-0021, TASK-026) corre con la shell del usuario con perfil (`-l`): en el motor real se lee el `.zprofile` de Juan Diego. En pruebas del paquete `command` usa `Shell: "/bin/sh"` (sin perfil) para no depender del equipo. Un comando aprobado guarda su plan en `actions.proposal`; `run.CommandPlanOf` lo lee. Cambiar la descripción de las herramientas cambia el prompt del protocolo v2: llega a un chat abierto solo con `fresh_conversation` (ADR-0018).
