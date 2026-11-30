# ADR-0007: App Wails v3 e IPC con el motor

- Fecha: 2026-11-29
- Estado: Aceptada (TASK-008)

## Contexto

ADR-0001 fija una app Wails v3 con React/TypeScript que lanza el motor (`agentd`) como proceso propio y le habla por un socket Unix del usuario. Había que validar que Wails v3 compila y empaqueta en esta Mac y definir el canal: permisos, instancia única y versión de protocolo.

## Estado de Wails v3

- **Estable**: v3.0.0 salió el 2026-10-26 y v3.1.0 el 2026-11-01 (hay nightlies 3.2.0). Fijamos **v3.1.0** en `desktop/go.mod`, en `@wailsio/runtime` y en el CLI (`go install …/wails3@v3.1.0`).
- `wails3 doctor` en verde con Xcode 26.3. `wails3 package` arma `AgentHelper.app` (arm64) con firma ad-hoc en unos segundos.
- Plantilla `react` (React 18 + TS + Vite 8). Bindings TypeScript generados de los servicios Go; un método de servicio puede recibir `context.Context`.

## Decisión

**Motor** (`engine/ipc`, paquete público para que lo usen la app y, más adelante, el host de Chrome y VS Code):

- Directorio del motor: `~/Library/Application Support/agent-helper` (el mismo de la base por defecto). Se crea con 0700; si existe con permisos abiertos y es del usuario se cierra a 0700; si es de otro usuario o es un enlace, se rechaza.
- Socket `agentd.sock` con 0600 dentro de ese directorio. Se comprueba que la ruta quepa en `sun_path` (103 bytes en macOS).
- Instancia única con `flock` exclusivo sobre `agentd.lock`. El sistema lo suelta si el proceso muere, así que un socket que exista con el candado libre es de un motor caído y se reemplaza. Un segundo `agentd serve` sale con código 5 sin tocar nada. El candado protege también la base: `serve` la abre solo después de tomarlo.
- Cada conexión verifica el UID del par (`LOCAL_PEERCRED` en macOS, `SO_PEERCRED` en Linux) además de los permisos del archivo.
- Protocolo: un JSON por línea (máx. 1 MiB), `{id, method, params}` → `{id, result | error{code, message}}`. El primer mensaje debe ser `hello` con `protocol`; si no coincide con `ipc.ProtocolVersion`, el motor responde `protocol_mismatch` y cierra. `protocol.Version` del contrato de turnos es la misma constante. Métodos hoy: `hello`, `ping`; TASK-009 añade los de ejecuciones.
- Al recibir SIGINT/SIGTERM el motor cierra conexiones, borra el socket y después suelta el candado.

**App** (`desktop/`):

- `agentd` va dentro del bundle, en `Contents/MacOS/agentd` (compilado con `CGO_ENABLED=0` por el Taskfile y firmado junto a la app con `codesign --deep`).
- `enginelink.Connect` (hoy `engine/enginelink`, compartido con el host de Chrome desde TASK-012): intenta conectar; si no hay motor, lanza `agentd serve --dir <dir>` en su propia sesión (`setsid`), con salida a `agentd.log`, y reintenta hasta 10 s. Si al arrancar respondió un motor que lanzó otro cliente a la vez, espera a que el propio salga con "ya corre" para no dejar procesos sueltos. Un motor con otro protocolo es un error: no se lanza otro encima.
- El motor **no** muere al cerrar la app (lo compartirán Chrome y VS Code). La app vuelve a usarlo al abrirse.

## Alternativas

- Motor embebido en la app: descartado en ADR-0001.
- Socket en `$TMPDIR`: ruta más corta, pero macOS la limpia y separa los datos del motor de su base.
- Archivo de PID en lugar de `flock`: deja PIDs viejos tras un corte y hay que adivinar si el proceso sigue vivo.
- gRPC o HTTP sobre el socket: más dependencias sin ganar nada para un canal local de un solo usuario; JSON por línea se depura con `nc -U`.

## Riesgos y pendientes

- **Motor sin cierre por inactividad**: queda corriendo hasta cerrar sesión o `pkill`. Decidir en TASK-009 o F3 si sale tras N minutos sin clientes ni ejecuciones activas.
- **Nombre de usuario largo**: la ruta del socket mide 84 bytes con el usuario de este equipo; un usuario de más de ~43 caracteres no cabría. El error es claro; si pasa, mover el socket a un subdirectorio corto (p. ej. en `$TMPDIR` con enlace desde el directorio del motor).
- **Firma**: ad-hoc. Sin Developer ID (D6) Gatekeeper bloqueará la app descargada en otro equipo; al firmar en F3/F4 hay que firmar `agentd` como ejecutable anidado con el mismo equipo y hardened runtime.
- **Primer arranque lento**: macOS escanea un binario nuevo la primera vez (vimos segundos de retraso al lanzar 4 `agentd` a la vez). El tiempo de espera de 10 s lo cubre.
- **Actualizaciones**: si la app se actualiza con un motor viejo corriendo, el saludo da `protocol_mismatch`; falta que la app ofrezca reiniciar el motor (TASK-009 o F3).
- **Windows** (F4): named pipe con ACL; `engine/ipc` ya compila allí, pero `Listen` falla con un error claro.
- Wails v3 es joven como estable (un mes): el CLI y el Taskfile generado cambian entre versiones; actualizar solo a propósito y regenerando la plantilla.
