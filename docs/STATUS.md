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
| TASK-024 | Adaptadores de Gemini y DeepSeek | Bloqueada (prueba manual de Juan Diego) | 021 |
| TASK-025 | Medir el protocolo v2 en ChatGPT gratis | Pendiente (Juan Diego) | 019 |
| TASK-026 | Comandos de terminal (run_command) y retiro de run_tests | Hecha | — |
| TASK-027 | Modos de permisos (Preguntar, Aceptar cambios, Sin preguntar) | Hecha | 026 |
| TASK-028 | Borrar y mover archivos, y peticiones HTTP | Hecha | 027 |

## Tarea activa

TASK-024, a la espera de la prueba manual. Lo automatizable está hecho (ADR-0024, extensión 0.9.0): adaptadores `gemini-web` y `deepseek-web`, variantes `/g/` y `/d/` del sitio de pruebas, razonamiento visible descartado al leer la respuesta, conversación nueva en cada sitio y aviso obligatorio de DeepSeek (datos en China, ley china) antes de la primera tarea. E2E completa, sitio de pruebas y kit en verde. Los selectores de los sitios reales no están confirmados.

## Bloqueos

- TASK-024: prueba manual en gemini.google.com y chat.deepseek.com (Juan Diego; DeepSeek desde un equipo personal).

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Juan Diego: probar TASK-024 en los sitios reales.

1. Gemini (en este equipo): en `chrome://extensions` recarga Agent Helper (versión 0.9.0; el motor no cambió, no hace falta reiniciarlo). Abre gemini.google.com/app, pulsa el ícono de Agent Helper, elige un proyecto con una carpeta de prueba y escribe en el panel "crea hola.txt con un saludo". Aprueba cada envío con "Enviar al chat" y el cambio del archivo. Debe terminar con hola.txt creado y la respuesta final en el panel. Prueba también "Seguir en una conversación nueva" en un paso que espere aprobación.
2. DeepSeek (equipo personal, el de trabajo bloquea el dominio): instala el kit (`scripts/build-tester-kit.sh` → `dist/agent-helper-kit-*.zip`, con `kit/instalar.sh`), abre chat.deepseek.com, acepta el aviso del panel y repite la misma tarea, una vez con DeepThink activado.
3. Si algo falla en un sitio (no reconoce la página, no envía, no lee la respuesta o lee el razonamiento): panel → Ayuda → "Copiar diagnóstico de la página" y pégamelo (no lleva el texto de la conversación). Con eso ajusto el adaptador.

Siguen pendientes de antes, cuando quiera: la prueba de "Seguir en una conversación nueva" y del conector MCP `everything` en ChatGPT (TASK-022, TASK-023), "crea hello.py y ejecútalo" con los modos de permisos, el automático con la pestaña en segundo plano y TASK-025. Después de todo eso queda TASK-017 (validación con personas).
