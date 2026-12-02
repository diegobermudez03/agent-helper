# Estado

Actualizado: 2026-12-02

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
| TASK-017 | Validación con personas no técnicas | Pendiente (al final de F2) | 020, 021, 024, 027 |
| TASK-018 | Proyecto separado del directorio, con memoria | Hecha | — |
| TASK-019 | Protocolo v2 para chats web | Hecha | 018 |
| TASK-020 | Panel lateral de Chrome como chat paralelo | Hecha | 019 |
| TASK-021 | Modos de envío (aprobar y enviar, automático) | Hecha | 020 |
| TASK-022 | Varias sesiones por chat lógico | Hecha | 021 |
| TASK-023 | MCP en el motor | Hecha | 019 |
| TASK-024 | Adaptadores de Gemini y DeepSeek | Pendiente | 021 |
| TASK-025 | Medir el protocolo v2 en ChatGPT gratis | Pendiente (Juan Diego) | 019 |
| TASK-026 | Comandos de terminal (run_command) y retiro de run_tests | Hecha | — |
| TASK-027 | Modos de permisos (Preguntar, Aceptar cambios, Sin preguntar) | Hecha | 026 |
| TASK-028 | Borrar y mover archivos, y peticiones HTTP | Hecha | 027 |

## Tarea activa

Ninguna. TASK-022 quedó hecha (ADR-0023, esquema 8, extensión 0.8.0): un chat del motor ocupa varias conversaciones del proveedor seguidas. El motor cuenta el tamaño de la conversación actual y, al pasar del tope del sitio (o si el chat avisa que se llenó, o si el usuario pulsa "Seguir en una conversación nueva"), el siguiente texto es un traspaso (instrucciones, mensaje del usuario, memoria, tareas anteriores, lo hecho en el ciclo y los resultados nuevos) que la extensión escribe en una conversación nueva que abre ella misma. El panel sigue mostrando un solo chat. Próxima: TASK-024 (adaptadores de Gemini y DeepSeek).

## Bloqueos

Ninguno.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Ejecutar TASK-024 (adaptadores de Gemini y DeepSeek) en una sesión nueva. Necesitan también `conversationFull()` y la dirección de una conversación nueva (ADR-0023).

Para Juan Diego, cuando quiera (no bloquea): cerrar el motor viejo (`pkill -TERM -f "agentd serve"`), volver a ejecutar `scripts/register-host.sh`, recargar la extensión en `chrome://extensions` y empezar una conversación nueva en ChatGPT (las instrucciones cambiaron). En una tarea de varios pasos, prueba "Seguir en una conversación nueva" cuando el panel pida aprobar un paso: ChatGPT debe abrir un chat nuevo con el traspaso y terminar la tarea (TASK-022). Luego, en el panel → "Conectores" → "Añadir un conector" → "Pegar la configuración JSON" con `{"mcpServers": {"everything": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-everything"]}}}` → Añadir (la prueba debe listar sus herramientas), y en el chat: "usa el conector everything para sumar 2 y 3" (la tarjeta pide aprobar). Es la prueba con un servidor real que no se pudo hacer desde la sesión. Siguen pendientes: probar en ChatGPT real "crea hello.py y ejecútalo" con los modos de permisos, revisar el automático con la pestaña en segundo plano y TASK-025.
