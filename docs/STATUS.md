# Estado

Actualizado: 2026-12-09

## Hito actual

**Replanificación del 2026-12-07 (ADR-0045 a ADR-0049), decisión de Juan Diego.** Agent Helper pasa a ser un proyecto personal con pago único "paga lo que quieras" desde USD 3,99 en Polar, prueba gratuita de 14 días, licencia local sin vencimiento y **ninguna infraestructura propia** (sin backend, cuentas, telemetría ni verificaciones periódicas). Se distribuye gratis: extensión en la Chrome Web Store y motor en GitHub Releases, con instaladores sin firma comercial (Inno Setup en Windows; `.pkg` con firma ad hoc en macOS, solo si una prueba en un equipo limpio lo demuestra viable). La interfaz va en inglés, español, portugués de Brasil y francés. El desarrollo sigue en macOS; Windows se adapta al final, con integración continua desde ya. Nada de esto está implementado: es planificación. No había código del modelo comercial anterior que retirar (comprobado).

- Decididas: D5 (precio), D6 y D7 (sin firma comercial al inicio), D10 (el primer uso pregunta el modo de envío, 2026-12-08). D2 redefinida. D9 aprobada en el presupuesto (falta abrir la cuenta). Nuevas: D12 (licencia del código fuente) y D13 (revisión legal). Siguen abiertas D8 y D11.
- Fichas nuevas TASK-072 a TASK-087 (fases F3-X, F3-M, F4-L, F4-D y F5 del roadmap). TASK-065 queda sustituida; TASK-046 pasa a ser el instalador de Windows; TASK-043 a TASK-045 pasan a F4-W.
- La auditoría del 2026-12-05 conserva su texto con una nota: su recomendación de precio (USD 19–29) y la de firmar con Apple Developer quedan superadas.
- Bloqueantes del lanzamiento (B1 a B8) en `ROADMAP.md`: Polar sin validar, condiciones de los sitios de IA, revisión de la tienda, instalación limpia en Windows, viabilidad de macOS, documentos legales, licencia del código e idiomas.

**Windows terminado (2026-12-09, ADR-0052).** El motor, el canal con Chrome, las pruebas de punta a punta y el instalador funcionan en Windows 11. `go build`, `go vet`, `gofmt` y `go test ./...` quedan en verde en los dos sistemas y `.github/windows-known-failures.txt` queda vacío (tenía trece paquetes). La batería de la extensión (`scripts/extension-e2e.mjs`) corre entera en Chrome real de Windows, y `scripts/build-windows-setup.ps1` arma un instalador de Inno Setup que `node scripts/setup-e2e.mjs` instala, actualiza con el motor en marcha y desinstala con y sin datos. Falta lo que depende de Juan Diego: volver a correr la batería en macOS (necesita Chrome y no entra en la integración continua) y la prueba en un Windows limpio (TASK-085).

**Replanificación del 2026-12-05 (ADR-0039).** Juan Diego probó el protocolo v2 con cuatro combinaciones de chat y plan: los planes de pago completaron trabajo real y ChatGPT gratis no terminó (siete conversaciones y, al final, sin reconocer sus herramientas). Con eso y una auditoría del producto completo ([docs/auditoria/2026-12-05-beta-y-producto.md](auditoria/2026-12-05-beta-y-producto.md)) el plan cambia de orden: primero medir y el protocolo v3 (F3-P, TASK-048 a 060 y 066), en paralelo la experiencia del panel y el primer uso (F3-X, TASK-061 a 064), después Windows y la validación con personas. Entonces había seis decisiones abiertas de Juan Diego (D5, D6, D8 a D11); el 2026-12-07 quedaron decididas D5 y D6 (arriba).

TASK-062 quedó hecha (panel alrededor de la conversación; `docs/DESIGN.md`, extensión 0.36.0): cabecera de una línea con el detalle del chat, vista Ajustes con lo que antes estaba en el pie, una línea de estado en lugar de los avisos apilados y una cola "te toca" sobre el cuadro de texto con todo lo que espera una decisión. Con una aprobación abierta, conversación y cola ocupan el 81 % del alto de un panel de 400 × 900. Colores, tamaños y radios salen solo de las variables de `DESIGN.md` (`scripts/css-check.mjs`); acento verde petróleo, contraste AA en los dos temas.

TASK-072 quedó hecha (interfaz en cuatro idiomas, base; ADR-0048; extensión 0.35.0): todo texto visible de la extensión sale de los catálogos en, es, pt_BR y fr (687 claves; el español es el de antes) y se elige en Ayuda → Idioma ("Automático" sigue a Chrome); el panel y el indicador cambian sin recargar. Los errores del motor que lee una persona llevan `reason` y `params` y el panel los traduce; la página de vuelta de un conector y el catálogo de conectores van en el idioma elegido; el informe para soporte y las métricas, en inglés. `scripts/i18n-check.mjs` comprueba catálogos y texto suelto. Juan Diego lo probó con la extensión 0.35.0 y revisó el inglés.

TASK-071 quedó hecha (chats híbridos, ADR-0044; extensión 0.34.0, esquema 19): se puede conversar a mano en ChatGPT o Gemini y pedir algo desde el panel en la misma conversación. Las instrucciones dicen que el protocolo vale solo para los mensajes con marca; al volver al panel tras charlar a mano, el motor las reenvía completas (`resends` en las métricas). Un chat que nace así es de origen `site` y no sale en "Chats recientes" ni recibe el recordatorio de memoria. Si la persona escribe a mano durante una tarea, la tarea se detiene (`user_took_over`) y el panel lo dice. Falta la prueba real de Juan Diego en ChatGPT gratis.

TASK-048 quedó hecha (ADR-0040): el motor mide cada tarea y hay un banco de ocho tareas para comparar el protocolo antes y después. Falta la línea base del v2 con chats reales, que corre Juan Diego (desde TASK-049, con el commit `6dc3c0f`).

TASK-049 quedó hecha (protocolo v3, primera parte; ADR-0018 actualizado): la respuesta final, la memoria y los textos largos de un archivo van en bloques sin escapar, y el lector arregla sin gastar mensaje los errores de la beta (dos objetos JSON, saltos de línea sin escapar). Falta comprobarlo en los sitios reales y medirlo con el banco (Juan Diego).

TASK-050 quedó hecha (protocolo v3, segunda parte; ADR-0018 actualizado): cada mensaje del motor recuerda el protocolo con una tarjeta corta, la IA puede pedir `help`, si pierde el protocolo recibe las instrucciones otra vez (una vez por conversación) y los topes de lectura y el cupo de mensajes dependen del sitio y el plan. Falta la tarea 8 del banco en ChatGPT gratis real (Juan Diego).

TASK-051 quedó hecha (protocolo v3, tercera y última parte; ADR-0018 actualizado): cada comando empieza en la carpeta del proyecto, el resultado de un comando trae `exit_code` y `timed_out` como campos (`status: ok` solo dice que corrió), todo recorte trae un campo `more` que se lee con `read_more`, `read_files` lee con un intervalo por archivo y al rechazar se puede escribir un motivo que la IA recibe. Con esto el protocolo v3 está completo en el motor; falta probarlo en los sitios reales y medirlo con el banco (Juan Diego).

TASK-053 quedó hecha (aprobar por intención; ADR-0021 ampliado): `apply_patch` cambia varios archivos en una sola revisión, todo o nada; las acciones de un paso se aprueban juntas con un clic; un comando se puede permitir sin volver a preguntar, en su carpeta, hasta terminar la tarea o siempre en el proyecto. Falta medir la tarea 5 del banco con chats reales (segunda beta, TASK-066).

TASK-052 quedó hecha (carpetas grandes; ADR-0018, "Protocolo v3: carpetas grandes"): `list_dir`, `search_files` y la nueva `find_files` saltan dependencias, artefactos, entornos y lo del `.gitignore` de la raíz, y lo dicen; `find_files` busca por nombre a cualquier profundidad; el primer mensaje de cada conversación (y el traspaso) trae un mapa de la carpeta de hasta 1,5 KB con los archivos de instrucciones. Falta medir con el banco si ahorra mensajes de exploración (TASK-066).

TASK-054 quedó hecha (procesos en segundo plano; ADR-0021, "Notas de implementación (TASK-054)"): `run_command {background: true}` deja un servidor o un proceso que observa archivos corriendo y devuelve su `process_id`; `process_read` lee la salida nueva y el estado; `process_stop` lo para. El panel los lista en "En marcha" con "Detener". Mueren al terminar la tarea, al cerrar el motor y, si el motor murió de golpe, al arrancar el siguiente; la IA recibe un aviso cuando uno termina sin que lo pidiera. Falta la tarea 6 del banco con chats reales (TASK-066).

TASK-055 quedó hecha (la IA propone conectores; ADR-0041): si ningún conector sirve, la IA busca uno con `mcp_search` (catálogo revisado y registro oficial de MCP) y lo ofrece con `mcp_propose`. El panel muestra qué servicio es, quién lo publica, si está revisado, qué datos ve y la URL o el comando exacto; al pulsar Conectar el motor lo guarda, abre el inicio de sesión si hace falta y devuelve a la IA sus herramientas en el mismo ciclo. Las claves se escriben en la tarjeta y van al llavero; la IA no las ve. Falta la prueba real de Juan Diego con un conector del catálogo.

TASK-056 quedó hecha en el motor y la extensión (MCP completo; ADR-0022 actualizado): la IA lista y lee los recursos de un conector con `mcp_read`, las imágenes y los binarios (de conectores y de `http_request`) se guardan como archivos de la tarea y la IA recibe su ruta, el panel muestra el progreso de una llamada larga y `structuredContent` llega aparte del texto. Juan Diego lo probó con el servidor `everything` en un chat real: recursos de texto y binarios, imagen guardada y operación larga con progreso.

TASK-058 quedó hecha en código (memoria por secciones y traspaso con estado del motor; ADR-0026 ampliado): la memoria se actualiza por secciones y `Decisions` no se acorta sin confirmación; el traspaso lleva el `action_id` de cada llamada, el estado que mantiene el motor y los extractos que cita la IA. Falta la medición con el banco (Juan Diego).

TASK-059 quedó hecha en código (web legible; ADR-0050): una página llega a la IA como texto legible con los enlaces numerados (un artículo de Wikipedia de 213 KB de HTML pasa de 82 KB recortados a 22 KB enteros), `as: "raw"` conserva el HTML y `save_as` descarga cualquier archivo a la carpeta con aprobación y deshacer. La búsqueda se propone con la del propio chat; falta la prueba real de Juan Diego (`docs/validacion/busqueda-web.md`). El banco tiene una tarea 9 de investigación.

Estado anterior, que sigue siendo cierto:

F2 terminada en lo que depende de Claude (ADR-0016): panel lateral, modos de envío, varias conversaciones por chat, MCP, terminal y permisos, y adaptadores de ChatGPT y Gemini probados en los sitios reales. Lo que falta de F2 es de Juan Diego: TASK-025 (medir el protocolo en ChatGPT gratis) y TASK-017 (validación con personas, al final de F2). Mientras tanto avanza F3 con lo que no depende de eso: TASK-029 (leer PDF, Word y Excel), TASK-034 (contexto entre conversaciones), TASK-038 (deshacer y papelera), TASK-039 (aviso de datos e instrucciones inyectadas), TASK-041 (actualizaciones e informe para soporte), TASK-042 (descripción del equipo a la IA), TASK-037 (adjuntar archivos desde el panel), TASK-040 (seguir en otro chat al llegar al límite y contador de mensajes), TASK-047 (Node incluido para MCP de `npx`), TASK-035 (conectores MCP remotos con inicio de sesión), TASK-036 (catálogo de conectores) y TASK-032 (exportar e importar proyectos) quedaron hechas. Con TASK-032 se cierra en macOS lo que F3 le pide a Claude; lo que sigue en código es Windows (TASK-043 a TASK-046), desde un equipo Windows.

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
| TASK-017 | Validación con personas no técnicas | Pendiente (tras F3-X y la segunda beta; recomendada antes de 087) | 061 a 064, 066 |
| TASK-018 | Proyecto separado del directorio, con memoria | Hecha | — |
| TASK-019 | Protocolo v2 para chats web | Hecha | 018 |
| TASK-020 | Panel lateral de Chrome como chat paralelo | Hecha | 019 |
| TASK-021 | Modos de envío (aprobar y enviar, automático) | Hecha | 020 |
| TASK-022 | Varias sesiones por chat lógico | Hecha | 021 |
| TASK-023 | MCP en el motor | Hecha | 019 |
| TASK-024 | Adaptadores de Gemini y DeepSeek | Hecha | 021 |
| TASK-025 | Medir el protocolo v2 en ChatGPT gratis | Sustituida por TASK-048 | 019 |
| TASK-026 | Comandos de terminal (run_command) y retiro de run_tests | Hecha | — |
| TASK-027 | Modos de permisos (Preguntar, Aceptar cambios, Sin preguntar) | Hecha | 026 |
| TASK-028 | Borrar y mover archivos, y peticiones HTTP | Hecha | 027 |
| TASK-029 | Leer PDF, Word y Excel (F3) | Hecha | — |
| TASK-030 | Prueba manual de DeepSeek | Pendiente (F5, al final de todo) | 024 |
| TASK-031 | Entorno de trabajo incluido: Python con bibliotecas y uvx para MCP (F3; antes "crear Word y Excel", ADR-0027, ADR-0031) | Hecha | 042 |
| TASK-032 | Exportar e importar proyectos (F3, ADR-0038) | Hecha | — |
| TASK-033 | Buscar dentro de PDF, Word y Excel (F3) | Hecha | 029 |
| TASK-034 | Contexto entre conversaciones escrito por la IA y conversaciones más largas | Hecha | 022 |
| TASK-035 | Conectores MCP remotos (HTTP) con inicio de sesión (F3, ADR-0036) | Hecha (prueba con un conector real: Juan Diego) | 023 |
| TASK-036 | Catálogo de conectores en el panel (F3, ADR-0037) | Hecha (lista: revisión de Juan Diego) | 035 |
| TASK-037 | Adjuntar archivos desde el panel (F3, ADR-0033) | Hecha | — |
| TASK-038 | Deshacer los cambios de una tarea y borrar a la papelera (antes de 017) | Hecha | — |
| TASK-039 | Aviso de datos y defensa contra instrucciones inyectadas (antes de 017) | Hecha | — |
| TASK-040 | Seguir en otro proveedor al llegar al límite y contador de mensajes (ADR-0034) | Hecha | 034 |
| TASK-041 | Actualizaciones del motor y la extensión, e informe para soporte (antes de 017) | Hecha | — |
| TASK-042 | Describir el equipo a la IA en el protocolo | Hecha | — |
| TASK-043 | Windows: núcleo del motor (F4-W, ADR-0052) | Hecha | 073 |
| TASK-044 | Windows: canal del motor, host de Chrome, diálogos y llavero (F4-W) | Hecha | 043 |
| TASK-045 | Windows: pruebas de punta a punta y scripts de desarrollo (F4-W) | Hecha (macOS: Juan Diego) | 044 |
| TASK-046 | Windows: instalador por usuario con Inno Setup (F4-D) | Hecha (equipo limpio: TASK-085) | 045 |
| TASK-047 | Node incluido para servidores MCP de `npx` (F3, ADR-0035) | Hecha | 031 |
| TASK-048 | Métricas por tarea y banco de pruebas del protocolo (F3-P, ADR-0040) | Hecha (línea base: Juan Diego) | — |
| TASK-049 | Protocolo v3: formato de respuesta sin JSON para textos largos | Hecha (sitios reales y banco: Juan Diego) | 048 |
| TASK-050 | Protocolo v3: instrucciones presentes en toda la conversación y presupuestos por plan | Hecha (banco real: Juan Diego) | 049 |
| TASK-051 | Protocolo v3: estado de ejecución explícito y herramientas unificadas | Hecha | 050 |
| TASK-052 | Carpetas grandes: ignorados, buscar por nombre y mapa de la carpeta | Hecha | 051 |
| TASK-053 | Aprobar por intención: parche de varios archivos, aprobar el paso y reglas de confianza | Hecha (banco real en 066) | 051 |
| TASK-054 | Procesos en segundo plano | Hecha (banco real en 066) | 051 |
| TASK-055 | La IA propone un conector y sigue en el mismo ciclo (ADR-0041) | Hecha (prueba real: Juan Diego) | 050 |
| TASK-056 | MCP completo: recursos, imágenes y binarios como archivos, progreso | Hecha | 055 |
| TASK-057 | Catálogo de conectores para trabajo de oficina | Hecha en código (conexión real: Juan Diego) | 055 |
| TASK-058 | Memoria por secciones y traspaso con estado del motor | Hecha en código (banco real: Juan Diego) | 050 |
| TASK-059 | Web legible: texto de páginas, descargas a archivo y búsqueda | Hecha en código (prueba de búsqueda real: Juan Diego) | 051 |
| TASK-060 | Leer PowerPoint, fórmulas de Excel y avisar de páginas sin texto | Hecha (con documentos reales: Juan Diego) | — |
| TASK-061 | Primer uso guiado (F3-X; sin proyectos, ADR-0043) | Hecha (con personas: TASK-017) | 070, 062, 072 |
| TASK-062 | Panel: estructura alrededor de la conversación y sistema visual | Hecha | 072 |
| TASK-063 | Texto de la interfaz (cuatro idiomas) | Hecha | 062, 072 |
| TASK-064 | Pasos y entregables legibles para quien no programa | Hecha | 062, 072 |
| TASK-065 | Distribución: Chrome Web Store e instalador firmado (F4) | Sustituida por 079, 080, 081 y 084 (ADR-0047) | — |
| TASK-066 | Segunda beta del protocolo con el banco de pruebas | Pendiente | 049 a 051, 053 |
| TASK-068 | Motor: el chat como única unidad (ADR-0043) | Hecha | — |
| TASK-069 | La IA le pone nombre al chat | Hecha | 068 |
| TASK-070 | Extensión y panel sin proyectos | Hecha | 068 |
| TASK-071 | Chats híbridos: usar el panel a mitad de una conversación normal (ADR-0044) | Hecha (prueba real: Juan Diego) | 070 |
| TASK-067 | Quitar los cupos de mensajes supuestos y reaccionar al aviso de la página (ADR-0042) | Hecha | 040, 050 |
| TASK-072 | Interfaz en cuatro idiomas: base (F3-X, ADR-0048) | Hecha | — |
| TASK-073 | Integración continua multiplataforma en GitHub Actions (F3-M, ADR-0049) | Hecha | — |
| TASK-074 | Validar Polar en su documentación y sus políticas (F4-L, ADR-0045) | Hecha (viable con condiciones; sandbox y soporte: Juan Diego) | — |
| TASK-075 | Producto de Agent Helper en el sandbox de Polar (F4-P) | Pendiente, al final: espera a Polar (necesita a Juan Diego) | 074 |
| TASK-076 | Motor: prueba gratuita local y estado de la licencia (F4-L, ADR-0046) | Hecha | — |
| TASK-077 | Motor: activación con la API pública de Polar (F4-P) | Pendiente, al final: espera a Polar | 074, 076 (075) |
| TASK-078 | Panel: licencia, apoyo y desbloqueo (F4-P) | Pendiente, al final: espera a Polar | 077, 062, 072 |
| TASK-079 | Instalador de macOS (.pkg con firma ad hoc) y prueba de viabilidad (F4-D, ADR-0047, ADR-0051) | Bloqueada: paquete y prueba automática hechos; la prueba en limpio (Juan Diego) va al final, con TASK-085 si conviene | — |
| TASK-080 | Releases en GitHub Actions (F4-D) | Pendiente | 073, 046, 079 |
| TASK-081 | Extensión: asistente de instalación y versiones del motor (F4-D) | Hecha | 072, 062 |
| TASK-082 | Documentación pública y documentos legales (F4-P) | Pendiente, al final: espera a Polar | 074 (046, 079) |
| TASK-083 | Licencia del código fuente y avisos de terceros (F4-D) | Hecha (D12: sin licencia, repositorio privado al lanzar) | — |
| TASK-084 | Ficha de la Chrome Web Store (F4-P) | Pendiente, al final: espera a Polar (cuenta: Juan Diego) | 081, 082, 080, D9, D11 |
| TASK-085 | Validación en equipos limpios: instalar, activar, actualizar y desinstalar (F4-P) | Pendiente, al final: espera a Polar | 046, 079, 080, 078, 084 |
| TASK-086 | Condiciones antes del lanzamiento: sitios de IA, tienda, Polar y privacidad (F4-P) | Pendiente, al final: espera a Polar | 074, 082, 084 |
| TASK-087 | Lanzamiento público (F5) | Pendiente | 085, 086, 030 |

## Tarea activa

Ninguna en curso. **Sesión del 2026-12-09 en el equipo Windows: TASK-043, TASK-044, TASK-045 y TASK-046 quedaron hechas** (ADR-0052):

- El motor pasa `go build`, `go vet`, `gofmt` y `go test ./...` en Windows, y `.github/windows-known-failures.txt` queda vacío. `run_command` usa PowerShell con un guion `.ps1` en UTF-8; el árbol de procesos es un Job Object; los guiones `.cmd` del Python y el Node incluidos se lanzan envueltos en `cmd.exe /s /c` para que una ruta con espacios no los rompa.
- El canal con Chrome es el mismo socket de dominio Unix que en macOS, con una lista de control de acceso propia de la carpeta del motor; los datos viven en `%LOCALAPPDATA%\agent-helper`; los secretos, en el Administrador de credenciales; los diálogos, en PowerShell con Windows Forms.
- Las pruebas de punta a punta corren en Chrome real de Windows (`host-e2e`, `testsite-e2e` y `extension-e2e` enteros), con lo que depende del sistema en `scripts/e2e-platform.mjs`. El único escenario que se salta ahí es el del banco: sus guiones imitan a la IA usando herramientas de Unix y miden el protocolo, no el sistema; su verificador sí se comprueba con `node scripts/bench.mjs --self-test`. La batería entera volvió a correr en verde el 2026-12-09 tras ese cambio, y la integración continua quedó en verde en los cuatro trabajos para `91a2d92`.
- El instalador (`scripts/build-windows-setup.ps1`, Inno Setup) instala por usuario sin permisos de administrador, registra el host en `HKCU`, actualiza con el motor en marcha y desinstala con y sin datos; lo prueba `node scripts/setup-e2e.mjs`.
- Arreglos que valen para los dos sistemas: una ruta de fuera de la carpeta se tomaba por de dentro al comparar con `"../"`; `read_files` daba un error distinto en cada sistema al escribir bajo un archivo; el informe para soporte no borraba las rutas de la carpeta personal en Windows; el nombre de un conector sacado de un programa incluía la extensión; e `i18n-check.mjs` no saltaba los archivos de su lista en Windows.
- El repositorio fija LF con `.gitattributes`: al clonar en Windows con `core.autocrlf=true` se estropeaban los archivos de texto **y los binarios sin bytes nulos** (el PDF del banco de pruebas, que hubo que restaurar).

Esta sesión **no cambió la extensión** (ni su versión, ni el esquema de la base, ni `ipc.ProtocolVersion`, que sigue en 4): en macOS basta con volver a compilar el motor con `scripts/register-host.sh`, sin recargar la extensión. Lo único que cambia para la IA en macOS es un mensaje de error más claro al escribir dentro de un archivo ("… is not a directory").

**Siguiente para Juan Diego**: volver a correr `node scripts/extension-e2e.mjs` y `node scripts/host-e2e.mjs` en macOS, que no entran en la integración continua (necesitan Chrome). Si salen en verde, F4-W queda cerrada del todo. La prueba en un Windows limpio tiene su guion en [docs/validacion/windows-limpio.md](validacion/windows-limpio.md) y va con TASK-085, al final.

TASK-079 quedó bloqueada el 2026-12-09 a la espera de la prueba en limpio de Juan Diego, que va al final (ver abajo). TASK-083 quedó hecha el mismo día: D12 decidida por Juan Diego (sin licencia; el repositorio pasa a privado al lanzar, lo que abre D14: dónde van Releases, Issues y documentación públicas) y `node scripts/third-party-notices.mjs` genera `THIRD_PARTY_NOTICES.txt` (licencias completas de Go, sus módulos, SQLite, el lector de PDF y uv, y la lista de lo que el motor descarga), lo comprueba la integración continua y viaja en el `.pkg` y en el kit. De paso se arregló el kit, que desde TASK-081 no copiaba `install.js` (el service worker no arrancaba). TASK-080 espera a 046 y 079.

TASK-079, parte de Claude hecha (ADR-0051; sin cambio de motor, extensión, esquema ni `ipc.ProtocolVersion`): `scripts/build-macos-pkg.sh` arma `agent-helper-darwin-arm64.pkg` con `pkgbuild` y `productbuild` (fuentes en `installer/macos/`). Se instala solo para el usuario, sin contraseña de administrador, en `~/Library/Application Support/AgentHelper` (las rutas del kit); su `postinstall` registra el host para Chrome y el paquete deja `uninstall.sh` (`--delete-data` borra datos y llavero). Textos del Instalador en los cuatro idiomas. Sin LaunchAgent permanente (motor a pedido, ADR-0032) y sin quitar `internal/quarantine`. `node scripts/pkg-e2e.mjs` (~15 s, en verde) instala con el `installer` real en una carpeta personal falsa: lo instalado no lleva cuarentena aunque el `.pkg` sí, Chrome habla con el motor bajo launchd, una actualización con el motor en marcha lo reinicia con la versión nueva y conserva la prueba gratuita, y desinstalar y reinstalar no la reinicia. Gatekeeper rechaza el paquete sin firma (`spctl`), como se esperaba: falta ver en un Mac limpio si "Abrir igualmente" lo deja abrir y si el Python y el Node reales corren. Guion: `docs/validacion/macos-pkg-limpio.md`.

TASK-081 quedó hecha en macOS (extensión 0.42.0; solo extensión, sin cambio de motor, esquema ni `ipc.ProtocolVersion`): si no hay conexión con el motor, el panel lo cubre con un asistente que distingue host no registrado, host de otra extensión, host que no arranca, motor que no responde, versión incompatible o menor que la mínima y sistema o arquitectura sin instalador; da el enlace directo de GitHub Releases de la plataforma (`getPlatformInfo`), explica el aviso de Gatekeeper o SmartScreen sin pedir desactivar nada y comprueba solo cada 4 s. Con el motor más viejo que el recomendado, una línea con el enlace. Ayuda → "Reportar un problema". Las versiones y los nombres de artefactos viven en `extension/agent-helper/install.js` (TASK-080 los fija). Pendiente: mensajes de Chrome en Windows (TASK-045). **Ya puedes actualizar**: recargar la extensión 0.42.0 (no cambia el motor).

TASK-074 quedó hecha (solo documentación; sin código): [docs/research/polar.md](research/polar.md) responde las once preguntas con fuentes y fecha. **Veredicto: viable con condiciones.** Precio mínimo de 3,99 USD y claves sin vencimiento ni límite de activaciones encajan; la API de validación es pública y sin token. Cambia ADR-0046: el beneficio no se activa (Polar da 403 sin límite de activaciones), solo se valida con la organización y el beneficio. Comisión Starter 5 % + 0,50 USD (de 3,99 llegan ~3,29). Riesgo abierto: la política de uso de Polar podría leerse contra un producto que opera sitios de IA de terceros. **Siguiente para Juan Diego**: enviar a soporte de Polar las preguntas del informe (sin datos personales) y, con la respuesta, TASK-075 (cuenta y sandbox).

TASK-076 quedó hecha (ADR-0046; extensión 0.41.0, sin cambio de esquema ni de `ipc.ProtocolVersion`): el motor lleva la prueba de 14 días, empieza con el primer saludo de la extensión por el host, sobrevive a reinicios y, con la prueba vencida y sin licencia, `runs.start` responde `license_required` (una tarea empezada antes sigue; ver chats, memoria, deshacer, exportar, ajustes y soporte sigue igual). `license.status` da el estado sin la clave. Solo aplica con `--license enforce` (o `AGENTD_LICENSE`); el valor por defecto es `off` hasta que TASK-080 compile las versiones publicadas con `enforce`. El panel solo muestra un mensaje al intentar enviar; la interfaz completa es TASK-078. **Ya puedes actualizar** con `scripts/register-host.sh` y recargar la extensión 0.41.0: tu motor queda en `off`, no cambia nada para ti.

Tarea anterior: TASK-060 quedó hecha; sigue F4-L (licencia), F4-W (Windows), F4-D (distribución) y F5 (lanzamiento). TASK-074 (validar Polar), TASK-079 (viabilidad de macOS) y TASK-083 (licencia del código) se pueden adelantar. Con TASK-061 a TASK-064 hechas, la validación con personas (TASK-017) ya solo espera a TASK-066 (banco real).

TASK-060 quedó hecha (ADR-0025, "Actualización 2026-12-09"; solo motor, sin cambio de extensión, de esquema ni de `ipc.ProtocolVersion`):

- `read_files` y `search_files` leen `.pptx`: título, cuerpo, tablas y notas del orador por diapositiva; no leen pies, números ni texto de imágenes.
- `read_files {formulas: true}` muestra cada celda de Excel con fórmula como `C2: =SUM(A2:B2) → 5`.
- Una página de PDF sin texto dice que parece una imagen escaneada y la cabecera cuenta cuántas son.
- Primer mensaje: 12539 bytes (+222). **Ya puedes actualizar** con `scripts/register-host.sh` (motor nuevo; no hace falta recargar la extensión). Pendiente opcional: probarlo con una presentación y un libro reales.

TASK-061 quedó hecha (extensión 0.39.0; sin cambio de esquema, de `ipc.ProtocolVersion` ni del texto que ve la IA):

- La primera vez que se abre el panel, una guía corta lo ocupa entero: qué es, el aviso de datos del sitio, cómo se envían los mensajes (D10: las tres opciones, "Aprobar y enviar" marcada y el riesgo del automático a la vista) y "Probar la tarea de ejemplo". Se puede saltar y volver a ver en Ajustes → Ayuda. Quien actualiza una extensión que ya usó no la ve.
- La tarea de ejemplo crea el chat "Práctica" con su carpeta en `~/Agent Helper/Práctica` y unas notas de reunión inventadas en el idioma de la interfaz, y pide a la IA `pendientes.md` (motor: `chats.practice`).
- Un chat sin tareas muestra tres ejemplos que se pueden pulsar, según su carpeta: vacía, de documentos o de código (motor: `chats.folder_kind`).
- **Ya puedes actualizar**: `scripts/register-host.sh` y recargar la extensión 0.39.0. Para ver la guía en tu perfil (ya usado), Ajustes → Ayuda → "Ver la guía de inicio".

TASK-064 quedó hecha (extensión 0.38.0; sin cambio de esquema, de `ipc.ProtocolVersion` ni del texto que ve la IA):

- Los pasos se cuentan en palabras ("Leyó 2 archivos", "Quiere crear informe.md", "Ejecutó un programa (terminó bien)"); la herramienta, los argumentos y el resultado técnico quedan plegados en cada paso. Mientras la tarea corre, la lista está plegada y su línea dice lo último que pasó y cuántos mensajes lleva. Ajustes → Vista → "Mostrar detalle técnico" deja los pasos como antes.
- Al terminar, "Archivos de esta tarea" lista lo que la tarea creó o cambió, también lo que generó un comando en su carpeta, con "Abrir <nombre>" y "Mostrar en la carpeta". El motor dice qué archivos son (`runs.files`) y el host solo abre esos (`host.open_path`: dentro de la carpeta, sin enlaces, archivo normal), tras un clic real en el panel.
- Cada tarjeta de aprobación empieza con una frase ("Crear un archivo nuevo: notes.txt, 1 línea") y, si el comando nombra el archivo que va a escribir, lo dice.
- **Ya puedes actualizar**: `scripts/register-host.sh` (el host nuevo abre archivos) y recargar la extensión 0.38.0.

TASK-063 quedó hecha (extensión 0.37.0): vocabulario fijo en los cuatro idiomas (`docs/DESIGN.md`, sección 10: "la IA" propone, "Agent Helper" actúa, "el sitio" es la página de ChatGPT o Gemini), avisos de 30 palabras como mucho con el resto detrás de "Ver detalle", botones con verbo ("Enviar a ChatGPT", "Crear notes.txt", "Ejecutar el comando"), errores sin primera persona y modos en tres líneas. `i18n-check.mjs` comprueba el largo y las palabras descartadas. Juan Diego aceptó los textos con riesgo el 2026-12-08 (`docs/validacion/textos-riesgo-TASK-063.md`).

TASK-073 quedó hecha (ADR-0049): GitHub Actions corre en cada push el motor en macOS, la compilación cruzada a macOS y Windows, `go test` en Windows contra una lista de fallos conocidos por paquete (`.github/windows-known-failures.txt`, 13 paquetes que TASK-043 a TASK-045 irán vaciando) y la extensión (`node --check` e idiomas). El motor ya compila y pasa `go vet` para Windows. `main` no debe quedar en rojo.

TASK-069 quedó hecha (ADR-0043; solo motor, sin cambio de esquema, de `ipc.ProtocolVersion` ni de extensión): la IA nombra el chat con un bloque `@title` (en bloque o línea suelta, con llamadas o con la final) en su primera respuesta; el primer mensaje de un chat nuevo del panel lo pide (+224 bytes). El nombre solo se guarda si el chat aún lleva el de las primeras palabras: no pisa al usuario ni a un nombre anterior de la IA, y un chat `site` no lo pide. Falta ver en un chat real que ChatGPT lo escribe (Juan Diego, al actualizar con `scripts/register-host.sh`).

TASK-070 quedó hecha (ADR-0043; extensión 0.33.0, protocolo IPC 4):

- El panel ya no muestra proyectos. Arriba está el nombre del chat (un clic para renombrar), "Chats recientes" y "Chat nuevo". Una conversación nueva del sitio no tiene chat hasta el primer mensaje, que lo crea con el nombre de ese mensaje y su carpeta en `~/Agent Helper/<nombre>`.
- "Ajustes del chat" (plegado) tiene la carpeta ("Dar acceso a una carpeta…" o volver a la propia), la memoria y exportar. Los adjuntos, el modo de permisos ("Como siempre" sigue el global) y las reglas son del chat. En Ayuda están el modo de permisos de siempre e importar un chat.
- Abrir un chat de "Chats recientes" lleva a su última conversación con marcas; si no la hay, abre una conversación nueva del sitio y el chat sigue ahí con el traspaso.
- El informe para soporte quita también la carpeta personal real cuando el motor corre con otra (`--home`, nuevo, solo para pruebas).
- **Ya puedes actualizar**: `scripts/register-host.sh` y recargar la extensión 0.33.0. Tus proyectos pasaron a chats con la migración de TASK-068.

TASK-068 quedó hecha (ADR-0043; esquema 18, `ipc.ProtocolVersion` 4, `projfile.Version` 2):

- El motor solo tiene chats: cada uno con su memoria, su carpeta, sus adjuntos, sus reglas y su modo de permisos (vacío = el global, en `settings.get|update`). La migración 0018 copia a cada chat lo de su proyecto.
- Un chat nuevo trabaja en `~/Agent Helper/<nombre>`, que el motor crea en su primera tarea (nombre único). `runs.start` sin chat crea uno con el nombre del primer mensaje.
- La API `projects.*` desaparece; `chats.*` la reemplaza. La herramienta `project_history` pasa a `chat_history` (el nombre viejo sigue aceptado). Exportar e importar es por chat; un archivo de proyecto de antes da un chat por cada chat suyo.
- La extensión de antes no funciona con este motor (versión del protocolo IPC); TASK-070 la pone al día.

TASK-067 quedó hecha (ADR-0042, decisión de Juan Diego; extensión 0.32.0, sin cambio de esquema ni de `ipc.ProtocolVersion`):

- El producto ya no supone cupos de mensajes por sitio: fuera `SITE_QUOTA`, el contador de mensajes, la línea "About N more messages are left" en los mensajes a la IA y el aviso antes de empezar.
- Cuando la página no deja enviar (aviso de límite), la tarea pasa a una conversación nueva del mismo sitio; si ahí tampoco deja, el panel lo dice y ofrece seguir en otro chat. Si el sitio vuelve a dejar, la tarea sigue sola.
- Queda abierta la decisión sobre los topes de tamaño por sitio y plan (próxima acción).

TASK-058 quedó hecha en código (ADR-0026, sección "Memoria por secciones y traspaso con estado del motor"; esquema 17, extensión 0.31.0, sin cambio de `ipc.ProtocolVersion`):

- La IA manda solo las secciones de la memoria que cambian (Goal, State, Decisions, Next steps) y el motor conserva las demás. Una `Decisions` más corta no se guarda sola: el panel la ofrece como propuesta ("La IA quiere quitar o acortar decisiones…") y el resto se guarda. Cada sección tiene su tope y el panel muestra la fecha de su último cambio.
- El traspaso lleva el `action_id` de cada llamada (con `read_more` la IA relee un resultado sin repetir la herramienta), el estado que mantiene el motor (archivos cambiados, último comando con su código, acciones esperando aprobación, procesos en marcha, conectores usados) y los extractos que la IA cita en sus notas con `@excerpt <action_id> <desde>-<hasta>`.
- Primer mensaje 11 835 bytes (+184); petición de notas 1 136 bytes (+~360). Falta medir con el banco (tarea 8) si bajan las llamadas repetidas tras un traspaso.

TASK-057 quedó hecha en código (ADR-0037, "Actualización 2026-12-06"; extensión 0.30.0, sin cambio de esquema ni de `ipc.ProtocolVersion`). Investigación en [docs/research/conectores-oficina.md](research/conectores-oficina.md):

- Entran al catálogo Canva, Trello, Todoist y Miro.
- Quedan como "aún no disponible", con su motivo: Google (Gmail, Calendar, Drive), Microsoft (Outlook, Teams, OneDrive), Slack, Asana, Dropbox y Box. La IA los ve marcados así en `mcp_search` y el panel los lista al final del catálogo.
- Dato para D8: de lo que pidió la beta, solo Canva (por confirmar) y Sentry se conectan con un inicio de sesión sencillo. Correo, Drive y mensajería de empresa no. La única vía encontrada al correo con cuenta personal es Zapier como intermediario (decisión de Juan Diego, en el documento).
- Falta que Juan Diego conecte cada entrada nueva una vez.

TASK-056 quedó hecha (ADR-0022, "Actualización 2026-12-06"; extensión 0.29.0, sin cambio de esquema ni de `ipc.ProtocolVersion`):

- Recursos: `mcp_list` dice qué servidores los tienen y, con `server`, lista hasta 50. `mcp_read {server, uri}` (clase `mcp`, con aprobación y guarda como `mcp_call`; tarjeta "Leer de un conector"). Un `resource_link` dice cómo leerlo.
- Binarios: imágenes, audio, recursos con `blob` y cuerpos binarios de `http_request` van a `<datos>/files/<tarea>/` (0600, sin cuarentena, hasta 32 MB); la IA recibe tipo, tamaño y ruta. Se borran a los 7 días de terminar la tarea (o si pasan de 1 GB), con la limpieza de las copias de deshacer.
- Progreso: `_meta.progressToken` en `mcp_call`; `Action.progress` mientras corre y tarjeta con barra en el panel; el resultado trae el último.
- `structuredContent` va aparte del texto salvo que repita el mismo JSON.
- Primer mensaje: 11651 bytes (+327). Tarjeta del protocolo: 586 bytes.

Pendiente de Juan Diego para TASK-055: volver a ejecutar `scripts/register-host.sh` (motor nuevo), recargar la extensión 0.28.0 y, en un chat real con una conversación nueva, pedir una tarea que necesite un conector remoto del catálogo (p. ej. "busca mis tareas abiertas en Linear"); comprobar que la IA lo busca, lo propone, se inicia sesión y la tarea sigue.

TASK-055 quedó hecha (ADR-0041; extensión 0.28.0, sin cambio de esquema ni de `ipc.ProtocolVersion`):

- `mcp_search {query}`: catálogo revisado y registro oficial de MCP (solo cuando la IA busca; 10 s; resultados del registro marcados "NOT reviewed" y como contenido externo). La consulta solo admite texto de nombre.
- `mcp_propose {id | url | command+args, secrets?, purpose?}`: no instala nada; deja una tarjeta en el panel con el servicio, quién lo publica, revisado o no, qué datos ve, la URL o el comando exacto y el paquete, los campos que pide (los secretos como contraseña) y un aviso si no está revisado o corre en el equipo. Si el usuario ya lo tiene, la IA recibe el nombre y usa `mcp_list`.
- Clase de permiso `connector`: pregunta en todos los modos, con guarda de contenido externo; no entra en "Aprobar todo" ni admite reglas. Solo el panel la aprueba (`runs.approve_connector`); `runs.decide` solo la rechaza.
- Al aprobar: se guarda, se prueba, se abre el inicio de sesión si hace falta (el panel abre la pestaña y muestra "Inicia sesión…") y la IA recibe "Connector … is added and works" con la lista de herramientas en el mismo ciclo. Las claves van del panel al llavero sin pasar por la propuesta, la base ni la IA.
- El catálogo pasa al motor (`engine/internal/connectors/catalog.json`) y el panel lo pide con `mcp.catalog`. `agentd serve --mcp-registry <url|off>` (o `AGENTD_MCP_REGISTRY`).
- Primer mensaje: 11324 bytes (+613). Tarjeta del protocolo: 577 bytes.

TASK-054 quedó hecha (ADR-0021, "Notas de implementación (TASK-054)"; extensión 0.27.0, sin cambio de esquema ni de `ipc.ProtocolVersion`):

- `run_command {background: true, wait_seconds?}`: misma aprobación, guarda y reglas que un comando; vuelve tras `wait_seconds` (5 por defecto) con `process_id`, `running` y la primera salida. Sin tiempo límite. Hasta 5 vivos por tarea.
- `process_read {process_id, start_line?, wait_seconds?}` (líneas nuevas numeradas y estado) y `process_stop {process_id}` (SIGINT, 2 s, SIGKILL al grupo). Son de lectura: no piden aprobación.
- Ciclo de vida: mueren al terminar, fallar o cancelar la tarea, al cerrar el motor y, si el motor murió de golpe, al arrancar el siguiente (registros en `<datos>/procs`, verificando que el pid sigue siendo el mismo proceso). Un proceso que termina sin que la IA lo pida le llega como `notice` en el siguiente resultado.
- Panel: "En marcha" bajo los pasos, con el comando, la hora y "Detener" (`runs.stop_process`, solo desde el panel); la tarjeta de aprobación dice que queda en marcha.
- Windows: Job Objects y la limpieza al arrancar, en TASK-043.
- Primer mensaje: 10711 bytes (+303). Tarjeta del protocolo: 582 bytes (+28).

TASK-052 quedó hecha (ADR-0018, "Protocolo v3: carpetas grandes"; sin cambio de API, base ni extensión):

- Ignorados por defecto en `list_dir`, `search_files` y `find_files`: `.git`, `node_modules`, `dist`, `build`, `out`, `target`, `.next`, `.nuxt`, `.venv`, `venv`, `__pycache__`, `.cache`, `coverage`, `.gradle`, `Pods`, `DerivedData` y, en un repositorio, el `.gitignore` de la raíz. `include_ignored: true` los incluye (menos el interior de `.git`). El resultado dice cuántas carpetas y archivos saltó.
- `find_files {pattern, path?}`: por nombre o glob (`**` cruza carpetas), a cualquier profundidad, con tamaños.
- Mapa de la carpeta en el primer mensaje de cada conversación y en el traspaso (≤ 1500 bytes; tipo de carpeta, árbol de dos niveles con conteos, archivos de instrucciones con la indicación de leerlos). Caché por proyecto en memoria; 20 000 archivos en ~0,4 s. En la carpeta personal solo nombra el primer nivel, para no abrir avisos de permisos de macOS.
- Primer mensaje: 10408 bytes (+560).

TASK-053 quedó hecha (ADR-0021, "Notas de implementación (TASK-053)"; extensión 0.26.0, base en el esquema 16, sin cambio de `ipc.ProtocolVersion`):

- Parche de varios archivos: `apply_patch {files: [...]}` (hasta 20). Se comprueban todas las versiones antes de escribir; si una falla, no se escribe ninguna. Una tarjeta con la lista y el diff de cada archivo; deshacer revierte archivo por archivo.
- Aprobar el paso: si un paso deja dos o más acciones esperando, el panel muestra "El agente quiere hacer N cosas" con "Aprobar todo (N)" y "Revisar una por una". Nada corre hasta decidir todas; se hacen en orden y, si una falla, las siguientes no se hacen y la IA lo sabe.
- Reglas de confianza: al aprobar un comando, "Permitir este comando aquí" hasta terminar la tarea o siempre en el proyecto, exacto o con su programa y subcomando (`go test …`). Se listan y se quitan en Permisos → "Comandos permitidos sin preguntar". `sudo`, tuberías a una shell y redirecciones fuera de la carpeta no admiten regla.
- La guarda de contenido externo (ADR-0029) no se salta: ni "Aprobar todo" ni una regla cubren una acción con guarda, y una acción aprobada por adelantado vuelve a preguntar si la IA lee contenido de fuera antes de ejecutarla.
- Métricas: columna de pausas (pasos que esperaron al usuario) junto a las aprobaciones.
- Primer mensaje: 9848 bytes (+257).

TASK-051 quedó hecha (ADR-0018, sección "Protocolo v3: estado explícito y herramientas unificadas"; extensión 0.25.0, sin cambios de esquema ni de `ipc.ProtocolVersion`):

- Terminal sin estado: cada `run_command` empieza en la carpeta del proyecto o en su `cwd`; un `cd` no pasa al siguiente. El traspaso ya no anuncia la carpeta de la terminal.
- Resultado de un comando con campos: `exit_code`, `timed_out`, `duration_ms`, `cwd` y `output_id`; el texto es solo la salida. Un comando que sale con 1 o vence su tiempo da `status: ok`; el panel muestra el código y el tiempo agotado en los pasos.
- Recortes: el aviso va en `more` (los argumentos de `read_more`), nunca dentro del texto. `read_more` reemplaza a `read_output` y `read_command_output`; `read_files {files:[{path, start_line, end_line}]}` reemplaza a `read_file`. Los tres nombres viejos se aceptan ocultos.
- Rechazar con motivo: el primer clic en "Rechazar" pide una línea opcional y el segundo rechaza; la IA la recibe en `reason` (`runs.decide {reason}`).
- Primer mensaje: 9591 bytes (+10).

TASK-050 quedó hecha (ADR-0018, sección "Protocolo v3: tarjeta, recuperación y presupuestos"; extensión 0.24.0, sin cambios de esquema ni de `ipc.ProtocolVersion`):

- Tarjeta del protocolo (576 bytes) al final de cada mensaje del motor después del primero de la conversación; sustituye al recordatorio de ciclo. En el banco simulado cuesta un 4,6 % de los bytes enviados.
- Herramienta `help`: lista las herramientas con su firma o explica una.
- Si la IA responde sin protocolo o pide una herramienta que no existe, recibe las instrucciones completas una vez por conversación. Con dos errores seguidos, la extensión no envía sola: el panel dice por qué y ofrece enviar la corrección, una conversación nueva u otro chat.
- Topes por sitio y plan: ChatGPT gratis 250 líneas por lectura, 30 resultados y 20 KB por salida; Gemini gratis 200, 25 y 14 KB; de pago y DeepSeek, sin topes propios. Conversación: 64 KB en los gratis.
- La IA sabe cuántos mensajes le quedan al sitio en cada mensaje, y el panel avisa antes de empezar si la tarea parece no caber, con "Empezar en <otro chat>".
- Las instrucciones dejan de decir "coding agent": asistente en el equipo del usuario, responde en su idioma, respuesta final para quien no vio los pasos; regla de rechazos (no repetir lo rechazado; corregir y repetir lo fallido).
- Primer mensaje: 9581 bytes (+697).
- El aviso de "el sitio pasó a un modelo menor" va aparte (necesita leer el aviso en cada sitio real).

TASK-049 quedó hecha (ADR-0018, sección "Protocolo v3: bloques"; extensión 0.23.0, `ipc.ProtocolVersion` 3, sin cambios de esquema):

- Llamadas en un bloque ```json como antes. La respuesta final va entre dos líneas de cuatro tildes con `@final` en la primera línea, la memoria en otro con `@memory`, y el contenido largo de `apply_patch` en bloques `@<nombre>` que la llamada usa con `content_block`, `old_text_block` o `new_text_block`. Nada se escapa; las cercas ``` de dentro no cierran el bloque.
- El lector une varios objetos `tool_calls`, repara saltos de línea sin escapar, barras invertidas sueltas y comas finales, ignora el texto alrededor y trata "llamadas y además final" como llamadas. Un objeto cortado o un bloque con nombre sin cerrar siguen siendo error y no se ejecuta nada. v2 se sigue aceptando.
- Tras el recordatorio de memoria basta el bloque `@memory`: la respuesta final se conserva.
- Marcas `[agent-helper:3 …]` (la extensión acepta también `:2`). La extensión lee los bloques de la página con su texto exacto (antes juntaba las líneas vacías seguidas del código).
- Primer mensaje: 8884 bytes (v2: 8110, +774).
- `E2E_ONLY=v3` en verde en ChatGPT, Gemini y DeepSeek del sitio de pruebas.

TASK-048 quedó hecha (ADR-0040, extensión 0.22.0, base en el esquema 15):

- El motor guarda cada mensaje a un chat web (sitio, plan, bytes enviados y recibidos, o rechazo por largo), el código de cada error de formato y qué aprobaciones esperaron al usuario y cuáles rechazó.
- `agentd stats --db <base> [--project <id>] [--json]` y Panel → Ayuda → "Copiar métricas" dan una fila por tarea y totales por sitio y plan, en tablas Markdown: mensajes, rechazos por largo, KB, errores de formato por código, recordatorios de memoria, notas, traspasos por motivo, acciones, aprobaciones y tiempo activo. Sin pedidos, respuestas, nombres ni rutas.
- Banco de ocho tareas con verificador: `scripts/bench.mjs` (generar, tareas, verificar), carpeta en `kit/practica/banco`, guía en `docs/validacion/banco-protocolo.md`, plantilla de resultados en `docs/validacion/resultados/`.
- El primer mensaje del protocolo v2 mide 8110 bytes; `TestFirstMessageSize` falla si cambia más de un 10 %.
- `E2E_ONLY=bench` corre las ocho tareas en Chrome real contra el sitio de pruebas (~2 min).

TASK-032 quedó hecha (ADR-0038, extensión 0.21.0, sin cambios de esquema):

- Historial → "Exportar este proyecto": Chrome descarga `<nombre>.agent-helper.zip` con la memoria, los chats y las tareas terminadas (pasos, acciones, resultados, traspasos). No lleva la carpeta ni sus archivos, secretos, conectores, adjuntos ni copias para deshacer; las rutas del equipo se cambian por `<project folder>`, `@attached/<nombre>` y `~`. El panel avisa que sí lleva las conversaciones.
- Selector de proyectos → "Importar proyecto…": se elige el .zip, el panel muestra qué trae (tareas, chats, memoria) con un aviso de confianza, y el usuario elige nombre y carpeta. Crea un proyecto nuevo en modo Preguntar; las tareas importadas son historial (no se deshacen ni se reanudan sus conversaciones).
- Un archivo que no es un proyecto, de una versión más nueva o dañado da un error claro en español.
- El archivo viaja a trozos de 512 KB entre el motor y el panel (`projects.export`, `projects.export_chunk`, `projects.upload`, `projects.import`, solo desde el panel): el motor no escribe ni lee fuera de su carpeta, así que no hay permisos nuevos de macOS y funciona igual en Windows.

TASK-036 quedó hecha (ADR-0037, extensión 0.20.0, sin cambios en el motor):

- Conectores → "Catálogo de conectores": lista curada dentro de la extensión (Notion, Linear, Sentry, Context7 y Fetch), remotos primero, cada una con quién la publica, qué datos ve y qué pide. "Añadir" la guarda y prueba; la tarjeta ofrece Conectar. Ninguno viene activado.
- `E2E_ONLY=catalog node scripts/extension-e2e.mjs` en verde. Entradas de desarrollo por `chrome.storage.local.devCatalog`.
- Pendiente de Juan Diego: revisar `sidepanel/catalog.js` (URL, descripciones, términos de cada servicio) antes de publicarla.

TASK-035 quedó hecha (ADR-0036, extensión 0.19.0, base en el esquema 14):

- Conectores → Añadir → "Remoto (por URL)": se pega la URL (o la configuración JSON con `url`, `type` y `headers`). El motor habla streamable HTTP y, si el servidor solo habla el HTTP+SSE antiguo, ese.
- Si el servicio pide iniciar sesión, la tarjeta dice "falta iniciar sesión" y ofrece Conectar: se abre la página del servicio en una pestaña, el usuario entra con su cuenta y la redirección vuelve a un puerto local del motor (OAuth 2.1 con PKCE, metadatos de RFC 9728/8414 y registro dinámico). La tarjeta pasa a "conectado", muestra dónde se inició la sesión y prueba el conector. Desconectar revoca y borra los tokens.
- Los tokens viven solo en el llavero; se renuevan solos y, si el servicio quita el acceso, la tarjeta dice "sesión vencida" y la IA recibe un error que dice qué hacer. Cambiar la URL o quitar el conector borra la sesión. Un servicio sin registro dinámico aún no se puede conectar (límite conocido).
- De paso: el llavero guarda en partes los valores de más de ~2 KB (antes fallaban), y `desinstalar.sh --borrar-datos` borra también los elementos del llavero.

TASK-033 quedó hecha (ADR-0025 actualizado): `search_files` busca también en el texto de PDF, Word y Excel con los mismos números de línea que `read_file`; la extracción cuenta contra los 10 s de la búsqueda y lo no revisado se nombra en el resumen. No cambia la extensión ni el esquema; la descripción nueva llega a un chat abierto solo con `fresh_conversation`.

TASK-047 quedó hecha en macOS (ADR-0035, extensión 0.18.0):

- Después de preparar Python, el motor descarga Node.js 26.14.0 LTS de nodejs.org (31 MB, sha256 fijado en `engine/internal/nodeenv/node-release.txt`) a `<datos>/nodeenv` (~160 MB en disco). Solo en una instalación con `uv` al lado; los motores de prueba no descargan nada.
- `node`, `npm` y `npx` van primero en el `PATH` de `run_command` y de los servidores MCP, con la caché de npm y `npm install -g` dentro de la carpeta del motor; un conector `npx -y …` arranca sin Node en el equipo. Mientras no está, avisan en vez de caer en otro Node.
- Panel → Ayuda → Node.js: estado, MB descargados y Preparar/Reintentar/Reparar. La IA lo sabe por las instrucciones del primer mensaje. Desinstalar lo borra.
- Juan Diego lo probó en su equipo (2026-12-05): Node 26.14.0 listo en 7 s y el conector `npx -y @modelcontextprotocol/server-everything` arranca con 16 herramientas.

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

Para Juan Diego, al final (decisión del 2026-12-09: pide bastante preparación): la prueba en limpio del instalador de macOS con `docs/validacion/macos-pkg-limpio.md` (~45 min más preparar una máquina virtual o un usuario nuevo en un Mac personal, nunca el del trabajo). Se puede hacer junto con TASK-085 en el mismo equipo limpio. Al terminar, deja la tabla de resultados en `docs/validacion/resultados/` y Claude escribe el veredicto en ADR-0051 y cierra TASK-079.

Para Juan Diego (decisión, antes de TASK-080): D14, dónde quedan Releases, Issues y documentación cuando el repositorio del código sea privado. Opciones y recomendación en `ROADMAP.md` (D14).

Para Claude, en una sesión nueva, en este orden (lo que depende de Polar quedó al final, ROADMAP F4-P): TASK-066 (segunda beta, Juan Diego) → Windows (TASK-043 a 046, desde un equipo Windows) → TASK-080 (releases) → F4-P cuando Polar responda.

Para Juan Diego, cuando pueda: `scripts/register-host.sh`, recargar la extensión 0.41.0 y correr la prueba de búsqueda de `docs/validacion/busqueda-web.md` en ChatGPT y Gemini gratis (~15 min por sitio): decide si la búsqueda queda con la del chat (ADR-0050). En la segunda beta (TASK-066), correr también la tarea 9 del banco.

Para Juan Diego, cuando pueda: `scripts/register-host.sh`, recargar la extensión 0.39.0 y, en ChatGPT real, Ajustes → Ayuda → "Ver la guía de inicio" y "Probar la tarea de ejemplo": debe crear `~/Agent Helper/Práctica/pendientes.md` tras enviar los mensajes y aprobar el archivo.

Para Juan Diego, cuando pueda: `scripts/register-host.sh`, recargar la extensión 0.38.0 y, en ChatGPT real con una carpeta de prueba, pedir "crea un archivo notas.txt con tres ideas". Mirar el panel nuevo (cabecera, Ajustes, línea de estado, la cola "te toca"), que los pasos salgan en palabras, la frase de la tarjeta, y pulsar "Abrir notas.txt" en "Archivos de esta tarea": debe abrirse con su programa.

Para Juan Diego, ahora: en una conversación ya empezada de ChatGPT gratis, pedir desde el panel que cree un archivo, seguir hablando a mano y comprobar que la IA responde normal, y volver a pedir algo desde el panel (debe funcionar sin errores de formato). Ese chat no debe salir en "Chats recientes" (prueba pendiente de TASK-071).

Para Juan Diego:

- Decisiones abiertas (opciones y recomendación en `ROADMAP.md`): D11 (nombre; antes de la ficha de la tienda y del producto de Polar), D12 (licencia del código; TASK-083), D8 (a quién se dirige el lanzamiento; solo afecta al texto) y D13 (revisión legal; con TASK-086). D5, D6 y D7 quedaron decididas el 2026-12-07. Ninguna bloquea TASK-073.
- Correr el banco con el protocolo v2 en ChatGPT gratis y Gemini gratis (línea base), y si puedes en sus planes de pago, siguiendo `docs/validacion/banco-protocolo.md` ("Cómo correrlo"). Como el motor ya habla v3, la línea base se mide con el commit `6dc3c0f` y la extensión 0.22.0 (la guía dice cómo); luego volver a `main`, `scripts/register-host.sh` y recargar la extensión 0.27.0.
- Actualizar el motor y la extensión (`scripts/register-host.sh` y recargar la extensión 0.27.0) antes de las pruebas con v3: TASK-051 a TASK-054 cambian herramientas, así que conviene empezar conversaciones nuevas. Con TASK-052 el primer mensaje trae el mapa de la carpeta: en las tareas 4 y 5 del banco, mirar si la IA explora menos (menos `list_dir` antes de leer). En la tarea 5 del banco, mirar si la IA usa `apply_patch` con `files` y cuántas pausas pide (columna nueva). En la tarea 6, si arranca el servidor con `background: true` y lo para con `process_stop` en vez de `&` y `kill`.
- Comprobar el protocolo v3 en los tres chats reales con `docs/validacion/protocolo-v3-sitios.md` (~10 min por sitio: pegar un mensaje y leer en la consola lo que ve la extensión) y correr el banco con v3 para compararlo con la línea base. En ChatGPT gratis, mirar sobre todo la tarea 8 (criterio de TASK-050): si termina o, si no, que las métricas muestren que el límite fue el cupo y no el protocolo; y el costo de la tarjeta, (mensajes − conversaciones) × 576 sobre los KB enviados.
- Las pruebas de la primera beta se hicieron con la carpeta personal de un equipo de trabajo como raíz: las IA leyeron repositorios ajenos y los enviaron a cuentas personales de chat. `feedback.txt` cita ese código y queda en `.gitignore`. Usar una carpeta de prueba en las siguientes.

- TASK-058: primer intento de la tarea 8 en ChatGPT gratis (2026-12-06) sin resultado útil: el proyecto trabajaba en la carpeta personal (no en la del banco), así que la carpeta `8-largo` no existía y la IA buscó por la carpeta personal; luego el motor rechazó once respuestas finales correctas porque ChatGPT las mostró sin las cercas `~~~~` (arreglado: `@final` suelto se acepta). Repetirla con un proyecto cuya carpeta sea la generada por `bench.mjs generar`. Tras `scripts/register-host.sh` y recargar la extensión 0.31.0, en la tarea 8 del banco con ChatGPT gratis, mirar tras cada cambio de conversación si la IA vuelve a leer lo que ya había leído o usa `read_more` con el `action_id`, y si sus notas citan extractos (`@excerpt`). Mirar también en el panel que la memoria salga por secciones y que una decisión quitada pida confirmación.
- TASK-057: con el motor y la extensión 0.30.0 al día, abrir Conectores → Catálogo de conectores y pulsar "Añadir y conectar" en Canva, Trello, Todoist y Miro con una cuenta gratuita. Luego pedir en un chat una tarea pequeña con cada uno (p. ej. "lista mis tableros de Trello"). Decirme cuáles fallan al iniciar sesión y con qué mensaje. Leer también la sección D8 de `docs/research/conectores-oficina.md` (Zapier para correo: ¿se evalúa o no?).

- TASK-067: tras `scripts/register-host.sh` y recargar la extensión 0.32.0, si ChatGPT muestra el aviso de límite a mitad de una tarea, comprobar que se abre una conversación nueva y, si también está limitada, que el panel lo dice y ofrece Gemini o DeepSeek.

Siguen pendientes de Juan Diego de antes, sin bloquear: actualizar el motor y la extensión (`scripts/register-host.sh`, recargar la extensión 0.33.0), conector remoto real (TASK-035), revisar el catálogo (TASK-036), exportar e importar (TASK-032), adjuntar con el diálogo real (TASK-037), deshacer (TASK-038) y TASK-030 (DeepSeek real) al final de todo.

En Windows (F4-W, después de la licencia; ADR-0049): TASK-043 a TASK-045, y el instalador TASK-046 en F4-D. Antes de la primera sesión ahí: Go 1.26, Node 22 y Google Chrome instalados, y la identidad y la llave SSH de git configuradas solo en el repo (CLAUDE.md, "Git").
