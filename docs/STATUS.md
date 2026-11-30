# Estado

Actualizado: 2026-11-29

## Hito actual

F1. Prototipo (semanas 2–3). F0 se cumplió el 2026-11-29 (TASK-007). TASK-008, TASK-009 y TASK-010 hechas: la app tiene proyectos, chats con proveedor, progreso, diff con aprobación/rechazo y cancelación; las ejecuciones las conduce el motor (ADR-0008). Para cerrar el hito falta la demostración en la app, con Ollama solo como modelo de prueba. Núcleo del producto aclarado: chats web gratuitos del usuario (ADR-0009).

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
| TASK-011 | Investigación del canal del primer chat web | Hecha (DeepSeek sin verificar) | — |

## Tarea activa

Ninguna. TASK-011 cerrada: sus hallazgos están en [ADR-0010](adr/0010-condiciones-de-uso-de-los-chats-web.md), reencuadrados con el núcleo de ADR-0009.

## Bloqueos

- D3 (Juan Diego): por qué vía se conecta la cuenta gratuita del usuario (copiar y pegar, el chat llama a la app por MCP, o extensión que opera la pestaña). Opciones, riesgos y recomendación en ADR-0010. Define F2. No frena el cierre de F1.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Juan Diego decide D3 con [ADR-0010](adr/0010-condiciones-de-uso-de-los-chats-web.md). Recomendación de Claude: construir sobre copiar y pegar + MCP desde el chat (permitidas) y dejar la extensión probada solo contra el sitio controlado hasta tener permiso o consulta legal. Opcional: revisar los términos de DeepSeek desde una red personal (desde el portátil no resuelven).

Cuando pueda, Juan Diego revisa la app a ojo (la sesión no ve la ventana): `cd desktop && ~/go/bin/wails3 package`, abrir `bin/AgentHelper.app`, agregar una carpeta de prueba, crear un chat con `Ollama · qwen3.8:27b`, pedir un cambio pequeño, aprobar o rechazar el diff, cambiar de chat mientras trabaja y cancelar otra ejecución. Para probar sin Ollama: `AGENTD_SCRIPTS=<carpeta con guiones .json>` al abrir la app desde terminal (ver CLAUDE.md). Anotar en STATUS lo que se vea mal.
