# ADR-0013: Host de Native Messaging entre la extensión y el motor

- Fecha: 2026-11-29
- Estado: Aceptada (TASK-012). En macOS el motor ya no se lanza con `setsid` sino como trabajo de launchd (ADR-0032).

## Contexto

ADR-0011 deja el escritorio como motor sin ventana y pone la interfaz en una extensión de Chrome. Una extensión no puede abrir un socket Unix; Chrome solo le deja hablar con procesos locales por Native Messaging: lanza un ejecutable registrado y le habla por stdin/stdout con mensajes JSON con 4 bytes de longitud delante (orden nativo). Chrome acepta hasta 1 MB del host y envía hasta 64 MiB. El motor ya escucha en el socket de ADR-0007 y `desktop/internal/enginelink` sabía lanzarlo.

## Decisión

- **Binario `agentd-host`** (`engine/cmd/agentd-host`, lógica en `engine/internal/nmhost`). Se instala en la misma carpeta que `agentd`, que es el que lanza si no hay motor. El motor no es hijo del host (`setsid`): sigue vivo cuando Chrome cierra el puerto y lo reutilizan el siguiente puerto, la consola de escritorio y, más adelante, VS Code.
- **`enginelink` pasa a `engine/enginelink`**, paquete público compartido por la consola y el host.
- **Nombre del host**: `io.github.diegobermudez03.agent_helper`. El manifiesto limita `allowed_origins` al id de la extensión. Ese es el emparejamiento: Chrome no deja conectar a otra extensión, y el motor sigue comprobando el UID del par.
- **Protocolo con la extensión**: el mismo del socket (ADR-0007), un mensaje de Chrome por petición, `{id, method, params}` → `{id, result | error}`.
  - El host responde el `hello`. Compara la versión de la extensión con `ipc.ProtocolVersion` (la del motor con el que se compiló) y, si no coincide, responde `protocol_mismatch` sin tocar el motor. Si coincide, conecta con el motor (lo lanza si hace falta) y devuelve `{protocol, engine, pid, host, launched}`.
  - Si ya corre un motor con otra versión: `protocol_mismatch` con el mensaje "quit that engine…". No se lanza otro encima.
  - Si no se puede lanzar el motor, o la conexión se cae: `engine_unavailable`. La siguiente petición reconecta y relanza el motor. La petición que falló no se reintenta, porque puede no ser idempotente.
  - `host.pick_folder` lo atiende el propio host: abre el diálogo de carpetas del sistema sin bloquear el puerto (ADR-0015).
  - El resto de métodos se reenvían tal cual, uno a la vez y en orden, con 60 s de límite por petición. Los errores del motor pasan sin cambios.
  - Límites: una petición de más de 1 MiB (el límite del socket) se descarta y se responde `message_too_large` con id 0, y el puerto sigue. Una respuesta que no cabe en 1 MB se cambia por `message_too_large` con su id. Un prefijo mayor de 64 MiB se trata como flujo corrupto y el host sale.
  - Al cerrarse stdin (Chrome cierra el puerto), el host sale con 0. Nada escribe en stdout salvo los mensajes; el registro va a `<dir del motor>/agentd-host.log` (0600) con el origen de la extensión.
- **Desarrollo**:
  - `scripts/register-host.sh` compila los dos binarios fuera del repo (`~/Library/Application Support/agent-helper-dev/bin`) y escribe el manifiesto. `--profile` lo registra en la carpeta de datos de un perfil de Chrome, `--engine-dir` usa un directorio del motor aparte (envoltorio que fija `AGENT_HELPER_DIR`) y `--extension-id` autoriza otras extensiones.
  - La extensión `extension/host-test` tiene un id fijo (campo `key`, solo la clave pública).
  - `scripts/host-e2e.mjs` la prueba en Chrome real headless: carga la extensión con `Extensions.loadUnpacked` por CDP sobre `--remote-debugging-pipe`, porque Chrome de marca ignora `--load-extension`.

## Alternativas

- **Que el host hable el protocolo de líneas del socket y la extensión mande su propio `hello` al motor**: el host tendría que interpretar igual el primer mensaje para lanzar el motor, y un motor caído dejaría el puerto sin saludo. Que el host responda el saludo da un único punto para la versión y el lanzamiento.
- **Peticiones concurrentes por varias conexiones al motor**: hoy todos los métodos responden enseguida (la extensión consulta `runs.get`; ADR-0012). Si aparece un método que bloquea, se abre una conexión por petición en curso.
- **Servidor HTTP local en lugar de Native Messaging**: cualquier página podría intentar hablarle, y habría que añadir autenticación y CORS. Native Messaging limita el acceso a la extensión registrada sin abrir puertos.

## Consecuencias y riesgos

- **TCC de macOS**: Chrome no puede ejecutar un host dentro de `~/Documents`, `~/Desktop` o `~/Downloads`. El puerto se cierra con "Native host has exited" sin que el host llegue a correr. El instalador (F3) debe dejar los binarios en `/Applications/…` o en `~/Library/Application Support/…`, y el script de desarrollo avisa si se elige una de esas carpetas.
- Chrome busca el manifiesto también en `<carpeta de datos>/NativeMessagingHosts`. Así las pruebas no tocan el Chrome del usuario.
- El id de la extensión publicada en la Chrome Web Store será otro. El instalador registrará ese id. Mientras tanto se puede autorizar cualquier id con `--extension-id`.
- Edge y Brave usan otras carpetas para el manifiesto y el mismo formato. Se añadirán al instalador si se soportan.
- Windows (F4): el manifiesto se registra en el registro de Windows, y el motor aún no escucha allí (ADR-0007).
