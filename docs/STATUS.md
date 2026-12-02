# Estado

Actualizado: 2026-12-01

## Hito actual

F2. Chat paralelo sobre el chat del proveedor (ADR-0016). La base de F2 está hecha (TASK-012 a TASK-016). Con la experiencia que describió Juan Diego se replanteó lo que sigue: panel lateral de Chrome como chat, modos de envío (aprobar y enviar por defecto, automático opcional con aviso), proyecto separado del directorio con memoria, protocolo v2 y MCP. La validación con personas pasa al final.

## Tareas

| Tarea | Título | Estado | Depende de |
|---|---|---|---|
| TASK-001 | Inicializar la dirección del proyecto | Hecha | — |
| TASK-002 | Esqueleto del motor y contrato del protocolo | Hecha | 001 |
| TASK-003 | Herramientas de lectura con límites de raíz | Hecha | 002 |
| TASK-004 | apply_patch con versión base | Hecha | 003 |
| TASK-005 | Bucle de ejecución y persistencia | Hecha | 002, 003 |
| TASK-006 | Adaptador de Ollama | Hecha | 005 |
| TASK-007 | Ejecutor de pruebas acotado | Hecha | 005 |
| TASK-008 | Spike Wails v3 e IPC | Hecha | 002 |
| TASK-009 | UI del prototipo | Hecha | 004, 005, 008 |
| TASK-010 | Adaptador manual de texto | Hecha | 005 |
| TASK-011 | Investigación del canal del primer chat web | Hecha | — |
| TASK-012 | Motor de fondo y puente de Native Messaging | Hecha | 008 |
| TASK-013 | Sesión asistida en el motor | Hecha | 010 |
| TASK-014 | Sitio de pruebas que imita un chat | Hecha | — |
| TASK-015 | Extensión: adaptador asistido de ChatGPT | Hecha | 012, 013, 014 |
| TASK-016 | Panel lateral y proyectos entre proveedores | Hecha | 015 |
| TASK-017 | Validación con personas no técnicas | Pendiente (al final de F2) | 020, 021, 024 |
| TASK-018 | Proyecto separado del directorio, con memoria | Hecha | — |
| TASK-019 | Protocolo v2 para chats web | Pendiente | 018 |
| TASK-020 | Panel lateral de Chrome como chat paralelo | Pendiente | 019 |
| TASK-021 | Modos de envío (aprobar y enviar, automático) | Pendiente | 020 |
| TASK-022 | Varias sesiones por chat lógico | Pendiente | 021 |
| TASK-023 | MCP en el motor | Pendiente | 019 |
| TASK-024 | Adaptadores de Gemini y DeepSeek | Pendiente | 021 |

## Tarea activa

Ninguna. TASK-018 quedó hecha (ADR-0017): esquema 4, proyecto con carpeta cambiable (por defecto la personal) y memoria versionada, métodos `projects.create|get|update|set_memory`. Próxima: TASK-019 (protocolo v2). TASK-017 queda pospuesta al final de F2; su guion y kit se actualizan entonces.

## Bloqueos

Ninguno.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Ejecutar TASK-019 (Opus, esfuerzo medio) en una sesión nueva. Después, en orden: TASK-020, TASK-021; TASK-023 puede ir en paralelo tras TASK-019.

Opcional para Juan Diego: una sesión piloto contigo mismo con el kit actual (`scripts/build-tester-kit.sh`) para medir cuántos mensajes gasta una tarea en ChatGPT gratis; sirve como línea base para TASK-019.
