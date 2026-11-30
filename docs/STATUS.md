# Estado

Actualizado: 2026-11-30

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
| TASK-016 | Panel lateral y proyectos entre proveedores | En curso (falta prueba manual del diálogo) | 015 |
| TASK-017 | Validación con personas no técnicas | Pendiente | 015 |

## Tarea activa

TASK-016, con el código hecho y probado (ADR-0015):
- "Agregar carpeta…" pide al host el diálogo del sistema (`host.pick_folder`).
- El historial del proyecto junta las tareas de todos los chats y proveedores (`projects.history`).
- Una tarea en otro chat puede empezar con el resumen de lo hecho (`runs.start {with_summary}`, migración 0003).
- "Copiar resumen para otro chat".

La prueba E2E recorre el mismo proyecto desde dos chats (134 comprobaciones). Falta que Juan Diego pruebe a mano que el diálogo real de macOS se abre al frente desde Chrome.

## Bloqueos

Ninguno.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Juan Diego prueba el diálogo real:
1. Cierra el motor viejo: `pkill -TERM -f "agentd serve"`. El nuevo migra la base al esquema 3 al arrancar.
2. Ejecuta `scripts/register-host.sh` y recarga la extensión en `chrome://extensions`.
3. En chatgpt.com pulsa "Agregar carpeta…" en el panel y elige una carpeta.

Si funciona, TASK-016 pasa a Hecha y sigue TASK-017 (validación con personas no técnicas). Si el diálogo no sale o sale detrás de Chrome, se ajusta con lo que diga `~/Library/Application Support/agent-helper/agentd-host.log`.

Términos de DeepSeek revisados (ADR-0010): sin cláusula contra extensiones; buen candidato tras ChatGPT. Opcional para Juan Diego: confirmar en el enlace oficial desde un equipo personal que la copia de archivo coincide (el portátil bloquea los dominios de DeepSeek).
