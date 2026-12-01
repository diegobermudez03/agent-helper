# Estado

Actualizado: 2026-12-01

## Hito actual

F2. Modo asistido en el chat del proveedor (ADR-0011). F1 se cumplió el 2026-11-29 (TASK-008 a TASK-010). D3 decidida: el usuario trabaja en su chat gratuito, la extensión prepara cada mensaje y él pulsa enviar; el escritorio es solo el motor. La app Wails queda como consola de desarrollo.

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
| TASK-017 | Validación con personas no técnicas | En curso | 015 |

## Tarea activa

TASK-017 (validación con personas no técnicas). La parte de Claude está hecha (2026-12-01): guion en [validacion/guion-sesiones.md](validacion/guion-sesiones.md), plantilla de notas y kit de instalación sin Go (`scripts/build-tester-kit.sh`, probado con `node scripts/kit-e2e.mjs`). Faltan la sesión piloto y 3–5 sesiones de Juan Diego.

TASK-016 quedó Hecha el 2026-12-01 (ADR-0015): diálogo de carpetas desde el host, historial del proyecto entre chats, resumen para seguir en otro chat. Juan Diego probó el diálogo real de macOS en su Chrome.

## Bloqueos

Ninguno.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Juan Diego, TASK-017:
1. `scripts/build-tester-kit.sh` y sesión piloto contigo mismo con el kit (sección "Antes de la primera sesión" del guion). Si ChatGPT ya no se reconoce, pasa el diagnóstico a Claude antes de seguir.
2. 3–5 sesiones con el guion; notas anonimizadas en `docs/validacion/sesiones/P<n>.md`.
3. Con 3 sesiones o más: sesión de Claude para resumir y registrar la decisión en un ADR (seguir, ajustar el flujo o reconsiderar el envío automático).

Mientras tanto, Claude puede avanzar en trabajo que no depende del resultado (p. ej. herramientas de texto adicionales), pero no conviene invertir en Gemini/DeepSeek ni en rediseñar el panel antes de validar.

Términos de DeepSeek revisados (ADR-0010): sin cláusula contra extensiones; buen candidato tras ChatGPT. Opcional para Juan Diego: confirmar en el enlace oficial desde un equipo personal que la copia de archivo coincide (el portátil bloquea los dominios de DeepSeek).
