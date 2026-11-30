# desktop

App de escritorio de Agent Helper (Wails v3 + React/TypeScript). No contiene el motor: al abrir, busca `agentd`, lo lanza si no está corriendo y le habla por el socket Unix del usuario (paquete `engine/ipc`). Diseño y riesgos en [ADR-0007](../docs/adr/0007-app-wails-v3-e-ipc-con-el-motor.md).

## Requisitos

- `wails3` v3.1.0: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` (queda en `~/go/bin`).
- pnpm y Node (el Taskfile usa pnpm).

## Comandos (desde `desktop/`)

| Comando | Qué hace |
|---|---|
| `wails3 package` | Compila frontend, app y `agentd` y arma `bin/AgentHelper.app` con firma ad-hoc. |
| `wails3 dev` | Modo desarrollo con recarga del frontend. |
| `go test -race .` | Recorre la API como la UI contra el `agentd` real. El enlace con el motor vive en `engine/enginelink` y se prueba allí. |

## Variables

- `AGENT_HELPER_DIR`: directorio del motor (socket, candado, base, registro). Por defecto `~/Library/Application Support/agent-helper`. Úsalo en pruebas para no tocar la base real.
- `AGENTD_PATH`: binario del motor. Por defecto el que va dentro del `.app` (`Contents/MacOS/agentd`), luego el `PATH`.

El motor que lanza la app sigue vivo al cerrarla. Para pararlo: `pkill -TERM -f "agentd serve"`.
