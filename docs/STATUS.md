# Estado

Actualizado: 2026-12-03

## Hito actual

F2 terminada en lo que depende de Claude (ADR-0016): panel lateral, modos de envío, varias conversaciones por chat, MCP, terminal y permisos, y adaptadores de ChatGPT y Gemini probados en los sitios reales. Lo que falta de F2 es de Juan Diego: TASK-025 (medir el protocolo en ChatGPT gratis) y TASK-017 (validación con personas, al final de F2). Mientras tanto avanza F3 con lo que no depende de eso: TASK-029 (leer PDF, Word y Excel) y TASK-034 (contexto entre conversaciones) quedaron hechas; siguen TASK-031 (crear Word y Excel) y TASK-032 (exportar e importar proyectos), los pasos que faltan del hito de F3.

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
| TASK-024 | Adaptadores de Gemini y DeepSeek | Hecha | 021 |
| TASK-025 | Medir el protocolo v2 en ChatGPT gratis | Pendiente (Juan Diego) | 019 |
| TASK-026 | Comandos de terminal (run_command) y retiro de run_tests | Hecha | — |
| TASK-027 | Modos de permisos (Preguntar, Aceptar cambios, Sin preguntar) | Hecha | 026 |
| TASK-028 | Borrar y mover archivos, y peticiones HTTP | Hecha | 027 |
| TASK-029 | Leer PDF, Word y Excel (F3) | Hecha | — |
| TASK-030 | Prueba manual de DeepSeek | Pendiente (al final de todo) | 024 |
| TASK-031 | Crear documentos Word y Excel (F3) | Pendiente | 029 |
| TASK-032 | Exportar e importar proyectos (F3) | Pendiente | — |
| TASK-033 | Buscar dentro de PDF, Word y Excel (F3) | Pendiente | 029 |
| TASK-034 | Contexto entre conversaciones escrito por la IA y conversaciones más largas | Hecha | 022 |
| TASK-035 | Conectores MCP remotos (HTTP) con inicio de sesión (F3) | Pendiente | 023 |
| TASK-036 | Catálogo de conectores en el panel (F3) | Pendiente | 035 |
| TASK-037 | Adjuntar archivos desde el panel (F3) | Pendiente | — |

## Tarea activa

Ninguna. TASK-034 quedó hecha (ADR-0026, esquema 9, extensión 0.11.0):

- Antes de un traspaso por tamaño, el motor pide a la IA notas en la conversación que se cierra (un mensaje más) y el traspaso las lleva; si no llegan, el chat ya no acepta mensajes o el usuario pide seguir en otra, el traspaso sale sin ellas, como antes.
- La memoria se exige cuando el ciclo cambió algo (Goal, State, Decisions, Next steps; menos de ~3000 caracteres); si la IA cierra sin ella tras cambiar archivos, el motor se lo recuerda una vez. `"memory": ""` ya no borra la memoria.
- `project_history` da a la IA todas las tareas anteriores del proyecto, en páginas y con búsqueda.
- Ajuste "Uso un plan de pago" por sitio en el panel (ChatGPT 128 KB, Gemini 320 KB por conversación; gratis sigue en 64 KB).

## Bloqueos

Ninguno.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

Ejecutar TASK-033 (buscar dentro de PDF, Word y Excel) en una sesión nueva; luego TASK-035 y TASK-036 (conectores remotos y catálogo) y TASK-031.

Para Juan Diego, cuando quiera (no bloquea): actualizar el motor y la extensión (ejecutar `scripts/register-host.sh`, **esperar a que termine** y luego `pkill -TERM -f "agentd serve"`; recargar la extensión 0.11.0 en `chrome://extensions`; chat nuevo, para que la IA reciba las reglas nuevas) y probar una tarea larga en Gemini o ChatGPT hasta que cambie de conversación (el panel muestra "con notas que la IA escribió antes de pasar"); si usa un plan de pago, marcarlo en los ajustes de envío. También siguen pendientes: un Word y un Excel reales, el conector MCP `everything` en ChatGPT (TASK-023), "crea hello.py y ejecútalo" con los modos de permisos, el automático con la pestaña en segundo plano, TASK-025 (ahora también sirve para fijar los topes de conversación) y, al final de F2, TASK-017 (validación con personas). TASK-030 (DeepSeek real) queda para el final de todo.
