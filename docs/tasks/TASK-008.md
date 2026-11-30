# TASK-008: Spike Wails v3 en macOS e IPC con el motor

- Estado: Hecha
- Fase: F1
- Depende de: TASK-002
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Validar que Wails v3 compila y empaqueta en esta Mac con React + TypeScript, y que la app lanza `agentd` y le habla por un socket Unix restringido al usuario con protocolo versionado.

## Criterios de aceptación

- [x] `.app` de desarrollo arranca y muestra la versión del motor obtenida por IPC.
- [x] Socket con permisos 0600 en un directorio del usuario; un segundo motor no arranca si ya hay uno.
- [x] Estado de Wails v3 (alpha/beta) y riesgos anotados en un ADR.

## Evidencia

2026-11-29:

- Wails v3 ya es estable: se fija v3.1.0 (ADR-0007). `wails3 doctor` en verde.
- Motor, desde `engine/`: `go test -race -count=1 ./... && go vet ./... && gofmt -l .` en verde; `GOOS=windows go vet ./...` y `GOOS=linux go vet ./...` también. `go test -race -count=5 ./ipc/` estable.
  - `engine/ipc` (14 pruebas): directorio 0700 y socket 0600; directorio existente en 0755 se cierra a 0700; segundo `Listen` → `ErrAlreadyRunning` sin tocar al primero, y vuelve a funcionar al cerrarse; socket huérfano reemplazado; archivo normal en lugar del socket rechazado; `protocol_mismatch` con mensaje; `hello` obligatorio primero; JSON inválido y mensajes de más de 1 MiB cierran la conexión; errores tipados e internos de métodos; al cerrar se desconectan clientes y se borra el socket; ruta demasiado larga; contexto del cliente respetado.
  - `cmd/agentd` `TestServeHelloSingleInstanceAndShutdown`: `agentd serve --dir` responde `hello` con la versión del motor, crea la base junto al socket, un segundo `serve` sale con código 5 y "already running" mientras el primero sigue respondiendo; al cancelar sale 0 y borra el socket.
- App, desde `desktop/`: `go test -race -count=3 ./internal/...` en verde (compilan el `agentd` real): primera conexión lo lanza (pid distinto, socket 0600), la segunda lo reutiliza; `agentd serve` a mano sobre el mismo directorio sale con 5; cuatro conexiones simultáneas comparten un solo motor, solo una dice haberlo lanzado y queda un único proceso; binario inexistente da un error claro. `pnpm exec tsc --noEmit` en verde.
- `wails3 package` → `bin/AgentHelper.app` con `Contents/MacOS/{AgentHelper,agentd}`, firma ad-hoc verificada (`codesign --verify --deep --strict`).
- App empaquetada con `AGENT_HELPER_DIR=/tmp/ah-t008/engine`:
  - Al abrir, el frontend llama a `EngineService.Status` y la app lanza `…/AgentHelper.app/Contents/MacOS/agentd serve --dir /tmp/ah-t008/engine`; el registro dice `agentd 0.1.0-dev (protocol 1) listening on /tmp/ah-t008/engine/agentd.sock`. Directorio `drwx------`, socket `srw-------`.
  - `agentd serve --dir /tmp/ah-t008/engine` a mano → `another agentd is already running for this directory`, salida 5.
  - Cerrar la app deja el motor vivo; volver a abrirla no lanza otro (mismo pid, el registro sigue con una sola línea de arranque).
  - SIGTERM al motor → `agentd stopped`, socket borrado.
- No se pudo capturar la ventana desde la sesión (macOS pide permisos de Accesibilidad / Grabación de pantalla), así que la vista con la versión no está verificada a ojo. La llamada del frontend sí está probada: es lo único que lanza el motor. Revisión visual pendiente de Juan Diego (ver STATUS).

## Notas

- Diseño, riesgos y pendientes en ADR-0007. `ipc.ProtocolVersion` es ahora la fuente de `protocol.Version`.
- Las pruebas de socket usan directorios en `/tmp`: las rutas de `t.TempDir()` en macOS no caben en `sun_path`.
