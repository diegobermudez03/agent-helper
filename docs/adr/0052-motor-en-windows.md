# ADR-0052: El motor en Windows: PowerShell, Job Objects, socket con ACL y rutas

- Fecha: 2026-12-09
- Estado: Aceptada (TASK-043 y la parte del motor de TASK-044). Concreta ADR-0027 (Windows como plataforma de primera) y ADR-0049 (integración continua multiplataforma). No cambia el protocolo con la IA (`ipc.ProtocolVersion` sigue en 4) ni el esquema de la base.

## Contexto

Hasta ahora el motor solo corría en macOS. Para Windows faltaban decisiones de fondo: qué shell usa `run_command`, cómo se mata el árbol de procesos sin señales, qué canal usa Chrome para hablar con el motor, dónde viven los datos y cómo se protegen sin bits de permiso. La lista de fallos conocidos de la integración continua (`.github/windows-known-failures.txt`, ADR-0049) tenía trece paquetes.

El trabajo se hizo en un equipo Windows 11 real (Go 1.26, sin compilador de C: `go test -race` no está disponible ahí, y la integración continua ya corría Windows sin `-race`).

## Decisión

### 1. Shell de `run_command`: PowerShell

- Se usa `pwsh.exe` si está en el `PATH` y si no `powershell.exe` (el que trae el sistema, siempre presente). No se mira `$SHELL`: en Windows suele apuntar a la shell de Git Bash, que no es la del usuario.
- **Siempre `-NoProfile`.** En macOS hace falta `-l` para que la shell lea el perfil y aparezca el `PATH` de Homebrew; en Windows el `PATH` del usuario ya viene en el entorno del proceso. Un perfil ajeno solo añadiría tiempo de arranque y texto inesperado en la salida de cada comando.
- **El comando viaja en un guion `.ps1`,** escrito en UTF-8 con marca de orden de bytes junto a la salida del comando (`<datos>/outputs/<chat>/<id>.ps1`) y borrado al terminar. No va en la línea de órdenes (límite de 32 KB y problemas de comillas) ni por la entrada estándar (PowerShell 5.1 la decodifica con la página de códigos del sistema y rompe los acentos).
- Se llama con `-NoLogo -NonInteractive -NoProfile -ExecutionPolicy Bypass -File`. `-ExecutionPolicy Bypass` vale **solo para ese proceso**, no cambia ningún ajuste del equipo y se aplica a un guion que Agent Helper acaba de escribir en su propia carpeta: no es desactivar una protección del sistema (ADR-0047). Si una directiva de grupo fija la política por `MachinePolicy` o `UserPolicy`, el parámetro no la vence y el comando falla con el mensaje de PowerShell; es un caso de equipos administrados por una empresa.
- El guion fija la salida en UTF-8 (`[Console]::OutputEncoding`), quita el color de PowerShell 7 (`$PSStyle.OutputRendering`), silencia las barras de progreso y **pone UTF-8 por defecto en `Out-File`, `Set-Content` y `Add-Content`**: sin eso, `comando > archivo.txt` guardaría UTF-16 en PowerShell 5.1 y lo que escribiera la IA no se podría volver a leer como texto.
- El código de salida se propaga a mano al final del guion (`exit $LASTEXITCODE`, y 1 si el último cmdlet falló): `powershell.exe -File` no devuelve por sí solo el código de un programa nativo.
- La descripción del equipo que ve la IA (TASK-042) dice que la shell es PowerShell, y el nombre de una variable de entorno se le da con la forma de cada sistema (`$VAR` en Unix, `$env:VAR` en Windows, `command.EnvRef`).

### 2. Árbol de procesos: Job Objects

- Cada comando y cada servidor MCP se mete en un **Job Object** propio (`internal/winjob`), el equivalente del grupo de procesos de Unix: terminar el trabajo mata también a sus hijos y a sus nietos.
- El trabajo lleva `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`: **si el motor muere de golpe, Windows mata lo que dejó corriendo.** Un proceso en segundo plano (TASK-054) no sobrevive al motor, al revés que en Unix, donde sobrevive y lo mata el motor siguiente al arrancar. Es una diferencia a favor: no quedan huérfanos.
- El trabajo se asigna justo después de arrancar el proceso, porque Go no deja pasar un trabajo a `CreateProcess`. Un nieto creado en ese instante se escaparía; en la práctica el proceso líder (PowerShell) tarda mucho más en ejecutar nada.
- **No hay interrupción suave.** `GenerateConsoleCtrlEvent` exige una consola y el motor corre sin ella (lo lanza el host de Chrome en segundo plano). Al vencer el plazo o al cancelarse una tarea, el trabajo se termina directamente. La ficha TASK-043 pedía un `CTRL_BREAK_EVENT` previo: no es posible sin dar una consola al motor, cosa que haría aparecer ventanas.
- `killOrphan` (la limpieza al arrancar) mata además los descendientes del proceso recordado, recorriendo el árbol con `CreateToolhelp32Snapshot` y comprobando que cada hijo se creó después que su padre (Windows reutiliza los pid). Casi nunca hay nada que matar, por el punto anterior.

### 3. Guiones por lotes con rutas con espacios

Windows abre un `.cmd` o un `.bat` con `cmd.exe`, y `cmd` quita las comillas de los extremos de la línea: un guion en `C:\Users\Juan Diego\…` se parte por el espacio y no se encuentra. Afecta a los guiones de `bin/` del Python y el Node incluidos (`python3.cmd`, `uvx.cmd`, `npx.cmd`), que es justo como la IA lanza un servidor MCP.

Todo lo que el motor lance y pueda ser un guion por lotes pasa por `shim.Command`, que en ese caso llama a `cmd.exe /s /c "<línea entera>"` con otro par de comillas alrededor. Es la vuelta documentada de Windows.

### 4. Canal con Chrome: el mismo socket, protegido con una ACL

- Windows admite sockets de dominio Unix desde Windows 10 1803 y Go los habla igual, así que **el canal es el mismo `agentd.sock` que en macOS**. No hace falta un named pipe ni una dependencia nueva.
- Lo que cambia es la protección. No hay bits de permiso ni credenciales del otro extremo (`SO_PEERCRED` no existe para AF_UNIX en Windows), así que quien puede abrir el socket lo decide la **lista de control de acceso de la carpeta del motor**: al prepararla, el motor le pone una ACL propia, sin heredar la de arriba, con un único permiso total para la cuenta del usuario (`ipc.secureDir`). Es el equivalente de `chmod 0700`, y protege igual el socket, la base, el registro y el candado.
- El candado de instancia única es `LockFileEx` con `LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY`: el sistema lo suelta al morir el proceso, como `flock`.
- Un motor muerto de golpe deja el archivo del socket; el motor siguiente lo borra al arrancar, porque tiene el candado (comportamiento que ya existía).
- El binario del motor se llama `agentd.exe` (`enginelink.AgentdName`).

### 5. Carpeta de datos y carpeta de trabajo

- La carpeta del motor (socket, candado, base, registro, deshacer, salidas y archivos de las tareas) es **`%LOCALAPPDATA%\agent-helper`**, no la que da `os.UserConfigDir()`, que en Windows es `%APPDATA%` (Roaming): la base y los archivos de las tareas son de este equipo y no deben viajar con un perfil móvil ni copiarse por la red al iniciar sesión. En macOS no cambia nada (`~/Library/Application Support/agent-helper`). El instalador (TASK-046) conserva esa carpeta al actualizar.
- **La carpeta temporal de Windows cuelga de `AppData`**, que el motor rechaza con razón como carpeta de trabajo (tiene ajustes y credenciales de programas). No es un fallo: es la misma regla de ADR-0017. Las pruebas que necesitan una carpeta de trabajo ahí usan una carpeta personal falsa (`agentd --home`, `AGENTD_HOME`, y el nuevo `agentd run --home` del CLI).
- Las rutas que ve la persona y la IA van siempre con barras normales (`filepath.ToSlash`), incluido el destino de un enlace simbólico.

### 6. Rutas que en Windows no nombran un archivo normal

`clean` (por donde pasa toda ruta que manda la IA) rechaza en Windows:

- los **dispositivos reservados** (`CON`, `NUL`, `COM1`…, con cualquier extensión: `con.txt` también): escribirían en la consola o en el vacío en vez de en un archivo;
- los **flujos alternativos de datos** (`notas.txt:oculto`), que esconden contenido dentro de otro archivo;
- los nombres que **terminan en espacio o punto**, que Windows recorta: con ellos, `.env.` abriría `.env` sin que la lista de secretos lo viera.

Además, al resolver una ruta el motor la pasa a su **nombre largo**: en Windows cada archivo tiene también un nombre corto de 8.3 (`CREDEN~1.JSO`) que abriría `credentials.json` sin que la lista de secretos lo reconociera. Las uniones (*junctions*) ya no escapaban: `os.Root` las trata como enlaces.

### 7. Llavero: el Administrador de credenciales

Los secretos (claves y tokens de los servidores MCP, ADR-0022 y ADR-0036) van al **Administrador de credenciales de Windows**, como credenciales genéricas llamadas `agent-helper:<clave>`. Es el equivalente del llavero de inicio de sesión de macOS: la persona las ve y las puede borrar desde el panel de Credenciales, y el desinstalador (TASK-046) las quita. Nunca van a la base.

El blob de una credencial no puede pasar de 2560 bytes, así que un valor largo (un token de OAuth) se guarda en partes con el mismo esquema que ya existía para macOS, donde el límite lo pone la línea de órdenes de `security`.

No se usa DPAPI con un archivo propio: cifra igual de bien, pero el secreto dejaría de estar donde la persona espera encontrarlo y el desinstalador no podría enseñarlo ni quitarlo.

### 8. Diálogos del sistema

`host.pick_folder` y `host.pick_files` se abren con `powershell.exe -STA` y los cuadros de Windows Forms (`FolderBrowserDialog`, `OpenFileDialog`), con una ventana invisible `TopMost` como dueña para que salgan al frente. Siempre `powershell.exe`, no `pwsh`: PowerShell 7 necesita el tiempo de ejecución de escritorio de .NET, que puede no estar. El motor no usa cgo, así que no hay forma directa de llamar a los diálogos nativos.

`host.open_path` ya usaba `explorer.exe` (con `/select,` para "Mostrar en la carpeta").

### 9. Reemplazar un binario en marcha

Windows no deja sobrescribir un ejecutable que está corriendo, pero sí **moverlo**. Para actualizar `agentd.exe` con el motor vivo hay que apartar el viejo (`rename`) y poner el nuevo en su sitio; el host reinicia el motor en el siguiente contacto sin tarea en marcha (ADR-0030). El instalador de Windows (TASK-046) tiene que hacer lo mismo o cerrar el motor antes.

### 10. Finales de línea

El repositorio fija LF en disco y en el repositorio con `.gitattributes` (`* text=auto eol=lf`). Sin eso, un `core.autocrlf=true` global —el valor que pone el instalador de Git para Windows— convierte todo el árbol a CRLF al clonar: `gofmt -l .` marca cada archivo del motor, los guiones `.sh` del instalador de macOS dejan de correr y las pruebas que comparan texto fallan.

## Alternativas consideradas

- **Named pipe en vez de socket.** Es la forma idiomática en Windows y permite saber qué proceso está al otro lado. Exige escribir un `net.Listener` sobre `CreateNamedPipe` con E/S superpuesta (o añadir `github.com/Microsoft/go-winio`), y duplicar el código del servidor. El socket ya funciona y la ACL de la carpeta da la misma protección frente a otros usuarios. Si algún día hiciera falta identificar al cliente, el named pipe es el camino.
- **`cmd.exe` como shell.** Más simple de citar, pero sin tuberías de objetos, sin UTF-8 razonable y lejos de lo que la IA sabe escribir para Windows. PowerShell es lo que una persona usaría.
- **`-EncodedCommand` en vez de un guion.** Evita la política de ejecución, pero la línea de órdenes tiene un límite de 32 KB y `MaxCommandBytes` es de 64 KB.
- **Leer el guion por la entrada estándar (`-Command -`).** Funciona y propaga el código de salida, pero PowerShell 5.1 decodifica la entrada con la página de códigos del sistema y rompe los acentos del comando.
- **Rutas cortas 8.3 para evitar los espacios.** Resuelve el problema de los `.cmd` sin tocar nada más, pero el nombre corto se puede desactivar por volumen y las rutas se vuelven ilegibles en los avisos.

## Consecuencias

- `go build`, `go vet`, `gofmt` y `go test ./...` quedan en verde en Windows, y `.github/windows-known-failures.txt` queda vacío. `-race` no se puede usar ahí sin un compilador de C; la integración continua ya corría Windows sin él y macOS sigue con `-race`.
- Las pruebas que dependían de `/bin/sh`, de `/tmp`, de señales o de guiones de shell se escribieron una sola vez con trozos por plataforma (`snips`, `procSnips`, `shellSnips`), no duplicadas.
- Lo que arregla este ADR y vale para los dos sistemas: una ruta de fuera de la carpeta de trabajo se tomaba por de dentro al comparar con `"../"` en vez del separador del sistema; `read_files` daba un error distinto en cada sistema al escribir bajo un archivo; el informe para soporte no borraba las rutas de la carpeta personal en Windows; y el nombre de un conector sacado de un programa incluía la extensión del ejecutable.
- En la misma sesión se cerraron TASK-045 (pruebas de punta a punta y guiones de desarrollo) y TASK-046 (instalador de Inno Setup): la batería de la extensión corre entera en Chrome real de Windows y el instalador instala, actualiza con el motor en marcha y desinstala con y sin datos.
- Queda fuera: la prueba en un equipo limpio, con el aviso de SmartScreen y sin modo de desarrollador (TASK-085), y volver a correr la batería en macOS, que no entra en la integración continua porque necesita Chrome.
