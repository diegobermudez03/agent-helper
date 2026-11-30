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

- TASK-006 espera a que Juan Diego instale Ollama (ADR-0004). El modelo a descargar lo elige la sesión de TASK-006 según el catálogo vigente; Juan Diego solo instala la app.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama y Wails no están instalados.

## Próxima acción

Instalar Ollama (app de macOS desde ollama.com o `brew install ollama`) y confirmar que `ollama --version` responde. Mientras tanto, la siguiente tarea independiente es TASK-007 (ejecutor de pruebas acotado, Sonnet, esfuerzo medio), que completa la herramienta que falta para el hito F0. El bucle ya está listo: `agentd run --project <dir> --script <guion.json> "<tarea>"` conduce una ejecución completa con modelo simulado (ver TASK-005 y ADR-0005).
