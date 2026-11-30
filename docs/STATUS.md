# Estado

Actualizado: 2026-11-29

## Hito actual

F1. Prototipo (semanas 2–3). F0 se cumplió el 2026-11-29 (TASK-007). TASK-008 y TASK-009 hechas: la app tiene proyectos, chats con proveedor, progreso, diff con aprobación/rechazo y cancelación; las ejecuciones las conduce el motor (ADR-0008). Para cerrar el hito faltan TASK-010 y la demostración con Ollama en la app.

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
| TASK-010 | Adaptador manual de texto | Pendiente | 005 |
| TASK-011 | Investigación del canal del primer chat web | Pendiente | — |

## Tarea activa

Ninguna. Próxima: TASK-010 (adaptador manual de texto). TASK-011 sigue disponible en paralelo.

## Bloqueos

Ninguno.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Ejecutar TASK-010 (Sonnet, esfuerzo medio) en una sesión nueva.

Cuando pueda, Juan Diego revisa la app a ojo (la sesión no ve la ventana): `cd desktop && ~/go/bin/wails3 package`, abrir `bin/AgentHelper.app`, agregar una carpeta de prueba, crear un chat con `Ollama · qwen3.8:27b`, pedir un cambio pequeño, aprobar o rechazar el diff, cambiar de chat mientras trabaja y cancelar otra ejecución. Para probar sin Ollama: `AGENTD_SCRIPTS=<carpeta con guiones .json>` al abrir la app desde terminal (ver CLAUDE.md). Anotar en STATUS lo que se vea mal.
