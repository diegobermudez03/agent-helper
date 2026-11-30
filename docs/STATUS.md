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
| TASK-016 | Panel lateral y proyectos entre proveedores | Pendiente | 015 |
| TASK-017 | Validación con personas no técnicas | Pendiente | 015 |

## Tarea activa

Ninguna. TASK-015 se cerró el 2026-11-30. La extensión `extension/agent-helper` completó una tarea en chatgpt.com real con la cuenta gratuita de Juan Diego: lectura, parche aprobado en la tarjeta y respuesta final, con cada envío hecho por él. La prueba E2E cubre tres variantes del sitio de pruebas; la C imita la estructura actual de chatgpt.com (ADR-0014). Si chatgpt.com cambia, el botón "Copiar diagnóstico de la página" da lo necesario para ajustar la variante.

## Bloqueos

Ninguno.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

TASK-016 (panel lateral y proyectos entre proveedores): elegir la carpeta con el diálogo del sistema en vez de escribir la ruta, el historial del proyecto y el botón "continuar en otro chat". TASK-017 (validación con personas no técnicas) depende de TASK-015 y conviene hacerla después de TASK-016, cuando agregar una carpeta ya no pida escribir una ruta.

Términos de DeepSeek revisados (ADR-0010): sin cláusula contra extensiones; buen candidato tras ChatGPT. Opcional para Juan Diego: confirmar en el enlace oficial desde un equipo personal que la copia de archivo coincide (el portátil bloquea los dominios de DeepSeek).
