# Estado

Actualizado: 2026-11-29

## Hito actual

F0. Prueba de viabilidad (semana 1).

## Tareas

| Tarea | Título | Estado | Depende de |
|---|---|---|---|
| TASK-001 | Inicializar la dirección del proyecto | Hecha | — |
| TASK-002 | Esqueleto del motor y contrato del protocolo | Hecha | 001 |
| TASK-003 | Herramientas de lectura con límites de raíz | Hecha | 002 |
| TASK-004 | apply_patch con versión base | Hecha | 003 |
| TASK-005 | Bucle de ejecución y persistencia | Pendiente | 002, 003 |
| TASK-006 | Adaptador de Ollama | Pendiente | 005 |
| TASK-007 | Ejecutor de pruebas acotado | Pendiente | 005 |
| TASK-008 | Spike Wails v3 e IPC | Pendiente | 002 |
| TASK-009 | UI del prototipo | Pendiente | 004, 005, 008 |
| TASK-010 | Adaptador manual de texto | Pendiente | 005 |
| TASK-011 | Investigación del canal del primer chat web | Pendiente | — |

## Tarea activa

Ninguna. Próxima: TASK-005 (TASK-008 y TASK-011 también están desbloqueadas).

## Bloqueos

- Ninguno. Antes de TASK-006, Juan Diego instala Ollama (se le pedirá cuando toque; Claude elige el modelo a descargar).

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama y Wails no están instalados.

## Próxima acción

Abrir una sesión nueva y ejecutar TASK-005 (Opus, esfuerzo medio). Para el estado "esperando aprobación", el bucle debe usar `workspace.ProposePatch` → persistir la `Proposal` (es JSON) → `workspace.ApplyPatch` tras la aprobación, o inyectar `Options.ApprovePatch`; sin aprobador, `apply_patch` nunca escribe. `workspace.IsDenied` ya cubre el rechazo del usuario (`rejected`).
