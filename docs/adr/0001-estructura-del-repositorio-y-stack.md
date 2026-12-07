# ADR-0001: Estructura del repositorio y stack inicial

- Fecha: 2026-11-29
- Estado: Aceptada. ADR-0045 (2026-12-07) descarta `backend/` y `telemetry/`: no habrá backend ni receptor propios. Los instaladores y el sitio de documentación tendrán su carpeta cuando lleguen (TASK-046, TASK-079, TASK-082). La extensión quedó en JavaScript sin paso de compilación, no en TypeScript.

## Contexto

El documento rector define un motor local en Go, una app Wails v3 con React y TypeScript, una extensión de Chrome MV3, un backend en Cloud Run y un receptor opcional en Cloudflare. Todo lo desarrolla una sola persona con Claude, así que conviene un solo repositorio.

## Decisión

Monorepo con un directorio por componente:

```
engine/      Motor local en Go (módulo github.com/diegobermudez03/agent-helper/engine)
desktop/     App Wails v3 (Go + React/TypeScript)
extension/   Extensión de Chrome MV3 (TypeScript)
backend/     Cuentas, compras y licencias (Go, Cloud Run)
telemetry/   Receptor opcional (Cloudflare Worker), solo si se activa
vscode/      Panel de VS Code (F5)
docs/        Dirección del proyecto
```

- Un `go.work` en la raíz une los módulos Go. Cada componente se crea cuando su fase empieza; no se crean carpetas vacías antes.
- El motor corre como **proceso propio** (`agentd`) desde el prototipo. La app de escritorio lo lanza si no está corriendo y le habla por IPC (socket Unix del usuario). Así Chrome y VS Code usan el mismo motor más adelante sin reescribir la app, y nunca hay dos motores abiertos sobre la misma base.
- Go: el `go.mod` fija `go 1.26` y una directiva `toolchain`; la máquina tiene Go 1.25.5 y `GOTOOLCHAIN=auto` descarga la versión fijada. No se instala Go global.
- SQLite con un driver Go puro (`modernc.org/sqlite`) para evitar CGO en el motor y simplificar la compilación cruzada a Windows.
- Node: pnpm para los paquetes TypeScript.

## Alternativas

- Motor embebido dentro de la app Wails: más simple al principio, pero obliga a separarlo cuando lleguen Chrome y VS Code.
- `mattn/go-sqlite3`: más rápido, pero requiere CGO y complica Windows.

## Consecuencias

El prototipo carga con un IPC desde el primer día. A cambio, el contrato motor ↔ clientes se prueba temprano y es el mismo para todos los clientes.
