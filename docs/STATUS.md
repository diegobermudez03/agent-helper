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
| TASK-005 | Bucle de ejecución y persistencia | Hecha | 002, 003 |
| TASK-006 | Adaptador de Ollama | Pendiente | 005 |
| TASK-007 | Ejecutor de pruebas acotado | Pendiente | 005 |
| TASK-008 | Spike Wails v3 e IPC | Pendiente | 002 |
| TASK-009 | UI del prototipo | Pendiente | 004, 005, 008 |
| TASK-010 | Adaptador manual de texto | Pendiente | 005 |
| TASK-011 | Investigación del canal del primer chat web | Pendiente | — |

## Tarea activa

Ninguna. Próxima: TASK-006, que necesita Ollama instalado. Desbloqueadas sin dependencias externas: TASK-007, TASK-008, TASK-010 y TASK-011.

## Bloqueos

- TASK-006: Ollama ya está instalado; falta que el servidor quede corriendo (`brew services start ollama`). El modelo a descargar lo elige la sesión de TASK-006 según el catálogo vigente.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Wails no está instalado.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Ejecutar TASK-006 (Sonnet, esfuerzo medio) en una sesión nueva, con el servidor de Ollama corriendo. Primero: `curl -s http://127.0.0.1:11434/api/version` debe responder; si no, pedir a Juan Diego `brew services start ollama`. TASK-007 sigue disponible en paralelo.
