# Estado

Actualizado: 2026-12-05

## Hito actual

F2 terminada en lo que depende de Claude (ADR-0016): panel lateral, modos de envío, varias conversaciones por chat, MCP, terminal y permisos, y adaptadores de ChatGPT y Gemini probados en los sitios reales. Lo que falta de F2 es de Juan Diego: TASK-025 (medir el protocolo en ChatGPT gratis) y TASK-017 (validación con personas, al final de F2). Mientras tanto avanza F3 con lo que no depende de eso: TASK-029 (leer PDF, Word y Excel), TASK-034 (contexto entre conversaciones), TASK-038 (deshacer y papelera), TASK-039 (aviso de datos e instrucciones inyectadas), TASK-041 (actualizaciones e informe para soporte), TASK-042 (descripción del equipo a la IA), TASK-037 (adjuntar archivos desde el panel), TASK-040 (seguir en otro chat al llegar al límite y contador de mensajes) y TASK-047 (Node incluido para MCP de `npx`) quedaron hechas.

Replanificación del 2026-12-03 (análisis del producto y decisiones de Juan Diego, ADR-0027):

- **El producto incluye su entorno de trabajo** (TASK-031, reescrita): `uv` en el kit y un Python propio con bibliotecas de documentos, y Node para los MCP de `npx`. La IA edita Excel, crea Word, etc. con scripts, como Claude Code; el motor solo suma herramientas propias si son muy frecuentes y ahorran mensajes. TASK-042 le describe el equipo a la IA.
- **Antes de la validación con personas (TASK-017)**: deshacer (TASK-038), aviso de datos e inyección de instrucciones (TASK-039), actualizaciones e informe de soporte (TASK-041).
- **Windows es plataforma de primera**: fichas TASK-043 a TASK-046, que se ejecutan desde un equipo Windows (Juan Diego abrirá el repo ahí). Toda función nueva se diseña para los dos sistemas.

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
| TASK-031 | Entorno de trabajo incluido: Python con bibliotecas y uvx para MCP (F3; antes "crear Word y Excel", ADR-0027, ADR-0031) | Hecha en macOS (Windows en 043/046) | 042 |
| TASK-032 | Exportar e importar proyectos (F3) | Pendiente | — |
| TASK-033 | Buscar dentro de PDF, Word y Excel (F3) | Hecha | 029 |
| TASK-034 | Contexto entre conversaciones escrito por la IA y conversaciones más largas | Hecha | 022 |
| TASK-035 | Conectores MCP remotos (HTTP) con inicio de sesión (F3) | Pendiente | 023 |
| TASK-036 | Catálogo de conectores en el panel (F3) | Pendiente | 035 |
| TASK-037 | Adjuntar archivos desde el panel (F3, ADR-0033) | Hecha en macOS (Windows en 044/045) | — |
| TASK-038 | Deshacer los cambios de una tarea y borrar a la papelera (antes de 017) | Hecha (Windows en 046) | — |
| TASK-039 | Aviso de datos y defensa contra instrucciones inyectadas (antes de 017) | Hecha | — |
| TASK-040 | Seguir en otro proveedor al llegar al límite y contador de mensajes (ADR-0034) | Hecha | 034 |
| TASK-041 | Actualizaciones del motor y la extensión, e informe para soporte (antes de 017) | Hecha (Windows en 043 y 044) | — |
| TASK-042 | Describir el equipo a la IA en el protocolo | Hecha (Windows en 043/045) | — |
| TASK-043 | Windows: núcleo del motor (equipo Windows) | Pendiente | — |
| TASK-044 | Windows: canal del motor, host de Chrome, diálogos y llavero (equipo Windows) | Pendiente | 043 |
| TASK-045 | Windows: pruebas de punta a punta y scripts de desarrollo (equipo Windows) | Pendiente | 044 |
| TASK-046 | Windows: kit de prueba e instalador (equipo Windows) | Pendiente | 045 |
| TASK-047 | Node incluido para servidores MCP de `npx` (F3, ADR-0035) | Hecha en macOS (prueba real: Juan Diego; Windows en 043/046) | 031 |

## Tarea activa

Ninguna. TASK-035 es la siguiente.

TASK-033 quedó hecha (ADR-0025 actualizado): `search_files` busca también en el texto de PDF, Word y Excel con los mismos números de línea que `read_file`; la extracción cuenta contra los 10 s de la búsqueda y lo no revisado se nombra en el resumen. No cambia la extensión ni el esquema; la descripción nueva llega a un chat abierto solo con `fresh_conversation`.

TASK-047 quedó hecha en macOS (ADR-0035, extensión 0.18.0):

- Después de preparar Python, el motor descarga Node.js 26.14.0 LTS de nodejs.org (31 MB, sha256 fijado en `engine/internal/nodeenv/node-release.txt`) a `<datos>/nodeenv` (~160 MB en disco). Solo en una instalación con `uv` al lado; los motores de prueba no descargan nada.
- `node`, `npm` y `npx` van primero en el `PATH` de `run_command` y de los servidores MCP, con la caché de npm y `npm install -g` dentro de la carpeta del motor; un conector `npx -y …` arranca sin Node en el equipo. Mientras no está, avisan en vez de caer en otro Node.
- Panel → Ayuda → Node.js: estado, MB descargados y Preparar/Reintentar/Reparar. La IA lo sabe por las instrucciones del primer mensaje. Desinstalar lo borra.
- Falta la prueba con nodejs.org de verdad y `server-everything` (Juan Diego, ver la ficha).

TASK-040 quedó hecha (ADR-0034, extensión 0.17.0, base en el esquema 13):

- Cuando el chat llega a su límite de uso (o da error, o no se puede escribir el mensaje o abrir la conversación nueva), el panel ofrece "Seguir en Gemini/ChatGPT/DeepSeek". Se abre una pestaña de ese sitio que sigue la misma tarea con un traspaso (instrucciones, mensaje del usuario, lo hecho y los resultados pendientes), con el modo de envío y el aviso de datos de ese sitio. La pestaña de antes dice dónde sigue y muestra el final.
- El chat del motor cambia de proveedor cuando el sitio nuevo responde. Escribir otra vez desde el sitio de antes empieza una conversación nueva ahí con todo el contexto.
- Juan Diego lo probó en Chrome real y funcionó. Firefox queda fuera del alcance: solo Chrome.
- Bajo el cuadro: mensajes del agente al sitio en su ventana (ChatGPT, 5 h; cupo estimado 10 en el plan gratis) y aviso si está cerca o ya llegó al límite. Cada tarea muestra cuántos mensajes del chat usó.

TASK-037 quedó hecha en macOS (ADR-0033, extensión 0.16.0, base en el esquema 12):

- "Adjuntar archivo…" junto al cuadro del panel abre el diálogo de archivos del sistema desde el host (`host.pick_files`, selección múltiple). Las fichas muestran nombre, tamaño y si el archivo está fuera de la carpeta; se quitan antes de enviar. Hasta 10 por mensaje.
- Al enviar, el motor autoriza **solo ese archivo** (no su carpeta) para las tareas del proyecto. La IA lo ve como `@attached/<nombre>`: lo lee libremente y lo cambia con `apply_patch` con aprobación y deshacer, como cualquier cambio; no lo borra ni lo mueve. `run_command` recibe su ruta real en `$ATTACHED_<id>`. Los de dentro de la carpeta van con su ruta relativa.
- Se rechazan los secretos, las zonas sensibles de la carpeta personal (salvo iCloud Drive y CloudStorage) y los enlaces simbólicos.
- El mensaje al chat lleva una lista en inglés con la ruta que ve la IA, el tipo y el tamaño, nunca la ruta real. El panel muestra los adjuntos como fichas bajo el mensaje.
- Permisos → "Archivos de fuera de la carpeta" lista los adjuntos del proyecto con "Quitar".
- Solo el panel puede elegir y adjuntar: el service worker rechaza en `runs.start` rutas que no salieron del diálogo.

TASK-031 quedó hecha en macOS (ADR-0031 y ADR-0032, extensión 0.15.0), con la prueba real de Juan Diego:

- La instalación (kit y `register-host.sh`) deja `uv` y `uvx` junto a `agentd` (versión y hashes en `kit/uv-release.txt`, `scripts/fetch-uv.sh`).
- Al arrancar, el motor prepara en segundo plano un Python 3.13 propio con openpyxl, XlsxWriter, xlrd, python-docx, python-pptx, pypdf, reportlab, Pillow, matplotlib, pandas y NumPy (~70 MB la primera vez) en `<datos>/pyenv`.
- `run_command` y los servidores MCP ven primero `python3`, `python`, `pip`, `uv` y `uvx` del entorno; sin entorno, `python3` explica qué pasa en vez de abrir el diálogo de macOS. La IA lo sabe por las instrucciones del primer mensaje.
- Panel → Ayuda → Python: estado, paso de la preparación y Preparar/Reintentar/Reparar. Desinstalar lo borra.
- En macOS el motor corre como trabajo de launchd (ADR-0032): como hijo de Chrome heredaba su cuarentena y macOS mataba el Python descargado y las bibliotecas de `uvx`. Consecuencia: macOS pide permisos de carpetas a nombre de `agentd`.
- Node para `npx` se separó a TASK-047.

TASK-042 quedó hecha: `engine/internal/hostenv` describe el equipo (sistema, shell, utilidades presentes y ausentes, sin rutas) en las instrucciones del primer mensaje de cada conversación. TASK-041 quedó hecha en macOS (ADR-0030, extensión 0.14.0):

- El host compara el motor que corre con el binario instalado (`agentd --version`) en cada contacto. Si difieren, el motor se cierra enseguida si no hay una tarea en marcha y el host lanza el instalado; con una tarea, se cierra solo al terminarla.
- `register-host.sh` sella cada compilación con una versión distinta, mueve los binarios al final y cierra el motor; el instalador del kit también lo cierra al final.
- Panel → Ayuda → Versiones (extensión y motor) y un aviso si la extensión cargada no es la que trae la instalación.
- Panel → Ayuda → "Copiar informe para soporte": versiones, sistema, estado del motor, diagnóstico de la página y últimos errores de los registros, sin rutas, pedidos, conversaciones ni secretos.

## Bloqueos

Ninguno.

## Entorno verificado

- macOS 26.1 arm64, Xcode instalado, Homebrew.
- Go 1.25.5 local; `engine/go.mod` y `go.work` fijan `go 1.26` + `toolchain go1.26.11`, que `GOTOOLCHAIN=auto` descarga (verificado). Node 22, pnpm 10, jq.
- Ollama 0.40.19 instalado con Homebrew (`/opt/homebrew/bin/ollama`); servidor en `127.0.0.1:11434` cuando corre. Modelo `qwen3.8:27b` descargado (18 GB).
- Wails CLI v3.1.0 en `~/go/bin/wails3` (instalado con `go install`, sin cuentas); `wails3 doctor` en verde. pnpm 10.
- Apple M4 Pro, 48 GB de RAM, ~70 GB libres en disco (2026-11-29): da para modelos locales medianos-grandes.

## Próxima acción

En macOS, en una sesión nueva: TASK-035. Orden sugerido después: TASK-036, TASK-032.

En Windows (cuando Juan Diego abra el repo ahí): empezar por TASK-043 y seguir con TASK-044, TASK-045 y TASK-046 (que cierra también la parte de Windows de TASK-038). Antes de la primera sesión en Windows: Go 1.26, Node 22 y Google Chrome instalados, y la identidad y la llave SSH de git configuradas solo en el repo (CLAUDE.md, "Git").

Para Juan Diego, cuando quiera (no bloquea): actualizar el motor y la extensión (ejecutar `scripts/register-host.sh`: desde TASK-041 cierra el motor al terminar, sin `pkill` aparte; recargar la extensión (0.18.0) en `chrome://extensions`; chat nuevo si no lo abrió tras TASK-039). Luego, Ayuda → Versiones y "Copiar informe para soporte", y revisar que el informe no lleve nada personal. El aviso "Hay una versión nueva de la extensión" solo se verá en la próxima actualización (la 0.13.0 cargada hoy no lo tiene). Con eso, Ayuda → Node.js debe pasar a "Listo: Node.js 26.14.0" tras Python; luego `AGENTD_TEST_REAL_NODE=1 go test -run RealNode -v ./internal/nodeenv/` y el conector `npx -y @modelcontextprotocol/server-everything` desde Conectores → Probar (TASK-047). Siguen pendientes: adjuntar un archivo de Descargas o iCloud Drive con el diálogo real de macOS y pedir un resumen (TASK-037), probar deshacer (TASK-038), una tarea larga en Gemini o ChatGPT hasta que cambie de conversación (TASK-034), el conector MCP `everything` en ChatGPT (TASK-023), "crea hello.py y ejecútalo" con los modos de permisos, el automático con la pestaña en segundo plano, TASK-025 (también sirve para fijar los topes de conversación) y, al final de F2, TASK-017 (validación con personas). TASK-030 (DeepSeek real) queda para el final de todo.
