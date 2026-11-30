# Estado

Actualizado: 2026-11-29

## Hito actual

F0. Prueba de viabilidad (semana 1). **Hito cumplido** el 2026-11-29: desde el CLI, con `qwen3.8:27b` en Ollama, el motor corre las pruebas, lee, propone un parche, lo aplica tras aprobación y valida con `go test` (evidencia en TASK-007). Queda TASK-011, que va en paralelo y no bloquea F1.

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
| TASK-008 | Spike Wails v3 e IPC | Pendiente | 002 |
| TASK-009 | UI del prototipo | Pendiente | 004, 005, 008 |
| TASK-010 | Adaptador manual de texto | Pendiente | 005 |
| TASK-011 | Investigación del canal del primer chat web | Pendiente | — |

## Tarea activa

Ninguna. Próximas sin dependencias externas: TASK-008 (abre F1), TASK-010 y TASK-011.

## Bloqueos

Ninguno.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB). Wails no está instalado.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Ejecutar TASK-008 (Spike Wails v3 e IPC; Opus, esfuerzo medio) en una sesión nueva. Wails no está instalado: la sesión debe instalarlo (herramienta de desarrollo local, sin cuentas). TASK-010 y TASK-011 siguen disponibles en paralelo.
