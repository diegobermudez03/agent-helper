# Roadmap

Plazos acumulados desde el inicio del repositorio (29 nov 2026), con Claude implementando y Juan Diego dedicando 20–25 h/semana a coordinar, probar y decidir. No incluyen tiempos de aprobación de Polar, proveedores, OAuth o la tienda. Se reestima al cerrar cada fase. Desde el 2026-12-07 la estimación de lo pendiente va en sesiones (sección "Estimación revisada").

## F0. Prueba de viabilidad (semana 1)

Objetivo: núcleo del motor funcionando con un modelo real, sin credenciales ni gasto.

- Monorepo, módulo Go del motor y contrato del protocolo de ejecución (TASK-002).
- Herramientas de lectura con límites de raíz (TASK-003) y `apply_patch` con versión base (TASK-004).
- Bucle de ejecución con modelo simulado y persistencia SQLite (TASK-005).
- Ejecutor de pruebas acotado (TASK-007), adelantado desde F1 porque el hito lo exige.
- Adaptador de un modelo real: Ollama local o API oficial (TASK-006).
- En paralelo: investigación del canal permitido para el primer chat web (TASK-011).

Hito: desde un CLI de desarrollo, el motor recibe una tarea, lee archivos, propone un parche, lo aplica tras aprobación y corre `go test`, con un modelo real. **Cumplido el 2026-11-29** (TASK-007), dentro de la semana 1.

## F1. Prototipo (semanas 2–3)

- Spike de Wails v3 en macOS y IPC app ↔ motor (TASK-008). **Hecha** el 2026-11-29: Wails v3.1.0 estable, socket 0600 con instancia única (ADR-0007).
- UI: chat, proyectos, cambio entre conversaciones, diff y aprobación (TASK-009). **Hecha** el 2026-11-29: las ejecuciones las conduce el motor y la UI consulta por IPC (ADR-0008).
- Adaptador manual de texto para chats web elegidos por el usuario (TASK-010): primer camino real del producto (ADR-0009).

Hito: demostración de desarrollo completa (corregir archivo, aprobar diff, validar prueba) y cambio entre dos chats sin mover la ejecución. **Cumplido el 2026-11-29** con la consola de desarrollo y el modelo simulado (TASK-009) y el adaptador manual (TASK-010). Con ADR-0011 la app de escritorio queda como consola de desarrollo, no como interfaz del producto.

## F2. Chat paralelo sobre el chat del proveedor (semanas 4–8)

Centro del producto (ADR-0011, ADR-0016): el usuario conversa en el panel lateral de Chrome; la extensión lleva cada mensaje al chat gratuito del proveedor (ChatGPT primero) y el motor ejecuta las herramientas en su equipo.

Hecho (base reutilizable):
- Motor de fondo y puente de Native Messaging (TASK-012, ADR-0013).
- Sesión asistida en el motor: `awaiting_reply`, `runs.reply`, resumen de proyecto (TASK-013, ADR-0012).
- Sitio de pruebas con variantes (TASK-014) y adaptador de ChatGPT con aprobaciones y diagnóstico (TASK-015, ADR-0014), probado en ChatGPT real.
- Historial del proyecto, diálogo de carpetas desde el host y resumen para otro chat (TASK-016, ADR-0015).
- Proyecto separado del directorio, con memoria versionada; directorio por defecto en la carpeta personal, con sus zonas sensibles excluidas (TASK-018, ADR-0017). **Hecha** el 2026-12-01.
- Protocolo v2: ciclo con marcas, final con memoria, herramientas que hacen más por llamada, tope de tamaño por sitio con `read_output` y rechazo por largo (TASK-019, ADR-0018). **Hecha** el 2026-12-01.

Siguiente (ADR-0016):
- Panel lateral de Chrome como chat paralelo (TASK-020).
- Modos de envío: aprobar y enviar (por defecto) y automático con aviso; intervalo mínimo entre mensajes (TASK-021, ADR-0020). **Hecha** el 2026-12-02 (probada en ChatGPT real).
- Terminal completa como un agente de código: `run_command` y retiro de `run_tests` (TASK-026), modos de permisos (TASK-027), borrar/mover y HTTP (TASK-028). Nada específico de un lenguaje (ADR-0021).
- Varias sesiones por chat lógico con traspaso (TASK-022, ADR-0023): el motor cuenta el tamaño de la conversación del proveedor y arma el traspaso; la extensión abre la conversación nueva. **Hecha** el 2026-12-02.
- MCP en el motor, configurados desde el panel (TASK-023, adelantado desde F3; ADR-0022): servidores stdio globales, `mcp_list` y `mcp_call` con aprobación, secretos en el llavero. **Hecha** el 2026-12-02.
- Adaptadores de Gemini y DeepSeek (TASK-024, ADR-0024). **Hecha** el 2026-12-02 (Gemini probado en el sitio real). La prueba de DeepSeek real queda para el final de todo (TASK-030).
- Medición del protocolo v2 en ChatGPT gratis y ajuste de topes por sitio; la hace Juan Diego, en cualquier momento (TASK-025).
- Al final: validación con 3–5 personas no técnicas sobre esta experiencia (TASK-017).

Hito: una persona no técnica completa una tarea real desde el panel con su cuenta gratuita de ChatGPT o Gemini, aprobando en el panel, y la continúa en otro proveedor con el mismo proyecto.

## F3. Beta privada (semanas 6–8)

- Instalador macOS del motor y del host nativo: no se hizo en F3; pasa a F4-D con firma ad hoc y prueba de viabilidad (TASK-079, ADR-0047). Para desarrollo y pruebas sigue el kit (TASK-017).
- Herramientas de archivos frecuentes: leer PDF, DOCX y XLSX (TASK-029, ADR-0025; **Hecha** el 2026-12-02); buscar dentro de ellos (TASK-033; **Hecha** el 2026-12-05). Crear y editar Word y Excel lo hace la IA con scripts y el Python incluido (ADR-0027).
- Contexto entre conversaciones escrito por la IA, historial bajo demanda y conversaciones más largas en planes de pago (TASK-034, ADR-0026; **Hecha** el 2026-12-03).
- Entorno de trabajo incluido y descripción del equipo para la IA (TASK-042 **Hecha**; ADR-0027): `uv` y Python con bibliotecas de documentos (TASK-031 **Hecha** en macOS, ADR-0031; el motor corre bajo launchd, ADR-0032), Node para MCP de `npx` (TASK-047 **Hecha** en macOS, ADR-0035).
- Antes de la validación con personas: deshacer cambios y borrar a la papelera (TASK-038, ADR-0028; **Hecha** en macOS el 2026-12-03 y en Windows el 2026-12-09), aviso de datos y defensa contra instrucciones inyectadas (TASK-039, ADR-0029; **Hecha** el 2026-12-03), actualizaciones e informe para soporte (TASK-041, ADR-0030; **Hecha** en macOS el 2026-12-03).
- Seguir en otro proveedor al llegar al límite del plan gratuito y contador de mensajes (TASK-040, ADR-0034; **Hecha** el 2026-12-03); adjuntar archivos desde el panel (TASK-037, ADR-0033; **Hecha** en macOS el 2026-12-03).
- MCP por HTTP con OAuth + PKCE (TASK-035 **Hecha**, ADR-0036; falta la prueba con un conector remoto real de Juan Diego); catálogo de conectores en el panel (TASK-036 **Hecha**, ADR-0037; falta que Juan Diego revise la lista). El cliente stdio llegó en F2 (TASK-023).
- Exportación e importación de proyectos (TASK-032, ADR-0038; **Hecha** el 2026-12-05).
- Telemetría: descartada (ADR-0045): sin receptor ni telemetría remota; las métricas de ADR-0040 se quedan en el equipo.

Hito: primera demostración completa del profesor (PDF → guía → otro chat → exportar).

## F3-P. Protocolo v3 (tras la beta del 2026-12-05)

Replanificación de ADR-0039, con la [auditoría](auditoria/2026-12-05-beta-y-producto.md) como contexto. La beta del protocolo v2 funcionó en planes de pago y falló en ChatGPT gratis. Va antes que Windows y que la validación con personas. Lo que queda (TASK-059, 060, 066) está en "F3-P (lo que queda)", más abajo.

Orden:

1. Medir: métricas por tarea y banco de ocho tareas (TASK-048, hecha, ADR-0040; sustituye a TASK-025). Línea base v2 de Juan Diego.
2. Protocolo v3, una sola versión: formato de respuesta sin JSON para textos largos y lector tolerante (TASK-049, hecha); instrucciones presentes en toda la conversación y presupuestos por sitio y plan (TASK-050, hecha el 2026-12-06: tarjeta del protocolo, `help`, recuperación, topes por sitio y plan, cupo de mensajes, retirado por TASK-067 y ADR-0042: el producto no supone cupos y reacciona al aviso de la página; los topes de tamaño se confirman con el banco); estado de ejecución explícito y herramientas unificadas (TASK-051, hecha el 2026-12-06: terminal sin estado, resultado del comando con `exit_code`/`timed_out` como campos, recortes en `more` con `read_more`, `read_files` con rangos y rechazo con motivo).
3. Aprobar por intención: parche de varios archivos, aprobar el paso y reglas de confianza (TASK-053, hecha el 2026-12-06: `apply_patch` con `files`, todo o nada; las acciones de un paso se aprueban juntas y, si una falla, las siguientes no corren; reglas por comando exacto o programa y subcomando, por tarea o por proyecto, que nunca saltan la guarda; la medida en la tarea 5 del banco con chats reales queda para la segunda beta, TASK-066).
4. Capacidades, por impacto: carpetas grandes (TASK-052, hecha el 2026-12-06: ignorados por defecto y `.gitignore`, `find_files` y mapa de la carpeta en el primer mensaje), procesos en segundo plano (TASK-054, hecha el 2026-12-06: `run_command` con `background`, `process_read`, `process_stop`, "En marcha" en el panel y muerte al terminar la tarea o reiniciar el motor), la IA propone conectores (TASK-055, hecha el 2026-12-06: `mcp_search` en el catálogo y el registro oficial, `mcp_propose` con tarjeta en el panel, inicio de sesión y resultado en el mismo ciclo; ADR-0041), MCP completo (TASK-056, hecha el 2026-12-06: recursos con `mcp_read`, imágenes y binarios guardados como archivos de la tarea, progreso en el panel y `structuredContent` aparte), catálogo de oficina (TASK-057, hecha en código el 2026-12-06: Canva, Trello, Todoist y Miro; Google, Microsoft, Slack, Asana, Dropbox y Box como "aún no disponible"; conexión real de Juan Diego pendiente), memoria por secciones y traspaso con estado (TASK-058, hecha en código el 2026-12-06: solo las secciones que cambian, `Decisions` solo crece salvo confirmación, `action_id` y estado del motor en el traspaso, extractos citados en las notas; medición con el banco de Juan Diego pendiente), web legible y búsqueda (TASK-059, hecha en código el 2026-12-09: páginas como texto legible con enlaces numerados, `save_as` con aprobación y deshacer, tarea 9 del banco; búsqueda con la del chat propuesta en ADR-0050, prueba real de Juan Diego pendiente), PowerPoint y fórmulas de Excel (TASK-060, hecha el 2026-12-09: `.pptx` por diapositiva con notas, `formulas: true` en `read_files` y aviso de páginas de PDF sin texto; ADR-0025).
5. Segunda beta con el banco (TASK-066).

Hito: en al menos un plan gratuito, seis de las ocho tareas del banco terminan sin intervención fuera de las aprobaciones, con menos de un error de formato por tarea de media. Si no se cumple, el lanzamiento se dirige a quien ya paga un plan de chat (decisión D8).

## Replanificación del 2026-12-07 (ADR-0045 a ADR-0049)

Juan Diego cambió la filosofía comercial: Agent Helper es un proyecto personal, con pago único "paga lo que quieras" desde USD 3,99 en Polar, prueba de 14 días, licencia local sin vencimiento y **sin infraestructura propia** (ADR-0045, ADR-0046). Se distribuye gratis por la Chrome Web Store y GitHub Releases, con instaladores sin firma comercial (ADR-0047); la interfaz va en cuatro idiomas (ADR-0048); el desarrollo sigue en macOS y Windows se adapta al final, con integración continua desde ya (ADR-0049). La fase comercial de antes (backend con Firebase, Cloud Run y Firestore, Paddle, licencias Ed25519, instalador firmado) desaparece.

Orden de aquí en adelante (reordenado el 2026-12-09: lo que espera la respuesta de Polar va al final, para no frenar el resto):

1. **Desarrollo principal en macOS**: terminar F3-X (experiencia, empezando por los idiomas) y lo que queda de F3-P; la integración continua (F3-M) en paralelo para no añadir acoplamientos con macOS.
2. **Licencia, lo que no depende de Polar** (F4-L): validación documental (TASK-074) y prueba local (TASK-076), hechas.
3. **Adaptación a Windows** (F4-W).
4. **Distribución sin Polar** (F4-D): instaladores, releases y asistente de instalación (TASK-046, 079, 080, 081 y 083; D14 decide el repositorio público de distribución).
5. **Lo que depende de Polar** (F4-P, nueva): sandbox, activación, panel de licencia, documentos legales, tienda, validación en equipos limpios y condiciones antes del lanzamiento (TASK-075, 077, 078, 082, 084, 085, 086). Empieza cuando soporte de Polar responda las preguntas de `docs/research/polar.md`.
6. **Lanzamiento** (F5).

Se pueden adelantar sin romper el orden, porque no cambian código del producto o responden preguntas de riesgo: la validación documental de Polar (TASK-074), la prueba de viabilidad del instalador de macOS (TASK-079), la licencia del código (TASK-083) y la ficha no listada de la tienda (TASK-084, en cuanto exista el asistente).

## F3-X. Experiencia (en macOS)

- **Solo chats, sin proyectos (ADR-0043)**: el motor guarda chats con su memoria, carpeta y permisos (TASK-068, hecha el 2026-12-06), la IA les pone nombre (TASK-069, hecha el 2026-12-07) y el panel deja de mostrar proyectos (TASK-070, hecha el 2026-12-06).
- **Chats híbridos (ADR-0044)**: conversar a mano en el chat y pedir desde el panel en la misma conversación (TASK-071, hecha el 2026-12-07).
- **Interfaz en cuatro idiomas, base (TASK-072, ADR-0048)** (hecha el 2026-12-07): primera de lo que queda de la fase, para que las tareas de interfaz siguientes escriban claves y no cadenas.
- La IA le pone nombre al chat (TASK-069, hecha el 2026-12-07).
- Panel reorganizado alrededor de la conversación, con `docs/DESIGN.md` (TASK-062, hecha el 2026-12-08).
- Texto de la interfaz, en los cuatro idiomas (TASK-063, hecha el 2026-12-08).
- Pasos y entregables legibles para quien no programa (TASK-064, hecha el 2026-12-08).
- Primer uso guiado (TASK-061, hecha el 2026-12-08; el caso "sin motor" pasa a TASK-081).

Hito: una persona que no vio el producto completa el primer uso y la tarea de ejemplo sin ayuda, en cualquiera de los cuatro idiomas; después, la validación con 3 a 5 personas (TASK-017), que depende de TASK-061 a 064 y de TASK-066.

## F3-M. Multiplataforma temprana (desde macOS)

- Integración continua en GitHub Actions (TASK-073, ADR-0049): pruebas en macOS, compilación cruzada para macOS y Windows, pruebas portables en Windows con una lista de fallos conocidos, y comprobación de los catálogos de idiomas. Hecha (2026-12-08): el motor compila en Windows y la CI está en verde.

Hito: `main` en verde en la integración, con la lista de fallos de Windows escrita.

## F3-P (lo que queda)

- Web legible y búsqueda (TASK-059, hecha en código; falta la prueba de búsqueda en ChatGPT y Gemini reales); PowerPoint, fórmulas de Excel y páginas sin texto (TASK-060, hecha).
- Segunda beta con el banco (TASK-066, Juan Diego), con su hito (arriba, en F3-P).

## F4-L. Licencia y monetización (ADR-0045, ADR-0046)

- Validar Polar en su documentación: "Pay What You Want" con claves de licencia, validación pública por producto, pagos a Colombia, comisiones, políticas y recuperación (TASK-074). Si no es viable: alternativa con las mismas prioridades y un ADR nuevo.
- Prueba gratuita local y estado de la licencia en el motor (TASK-076, hecha el 2026-12-09; no depende de Polar).
- El resto de la licencia (sandbox, activación, panel, escenarios con instaladores reales) depende de la respuesta de Polar y pasó a F4-P, antes del lanzamiento.

## F4-W. Windows (ADR-0027, ADR-0049, ADR-0052) — **hecha el 2026-12-09**

- Núcleo del motor: procesos con Job Objects, PowerShell, rutas y secretos propios de Windows, carpeta de datos (TASK-043). **Hecha**: el motor pasa todas sus pruebas en Windows y la lista de fallos conocidos queda vacía.
- Canal del motor, host de Native Messaging, diálogos y Administrador de credenciales (también para la licencia) (TASK-044). **Hecha**: el canal es el mismo socket que en macOS, protegido con una lista de control de acceso propia.
- Pruebas de punta a punta y scripts de desarrollo portables (TASK-045). **Hecha**: la batería de la extensión corre entera en Chrome real de Windows, salvo el escenario del banco, que mide el protocolo con guiones de Unix y se salta ahí.

Hito alcanzado en lo que depende de Claude. Lo que falta es de Juan Diego: volver a correr la batería en macOS (necesita Chrome y no entra en la integración continua) y la prueba en un Windows limpio (TASK-085).

## F4-D. Distribución (ADR-0047)

- Instalador de Windows con Inno Setup, por usuario, sin firma (TASK-046). **Hecho en lo automático el 2026-12-09**: instala, actualiza con el motor en marcha y desinstala con y sin datos; falta la prueba en un equipo limpio con el aviso de SmartScreen (TASK-085).
- Instalador `.pkg` de macOS con firma ad hoc y **prueba de viabilidad en un equipo limpio** (TASK-079): decide si macOS sale en el lanzamiento.
- Releases en GitHub Actions con sumas, notas y solo plataformas validadas (TASK-080).
- Asistente de instalación y versiones del motor en la extensión (TASK-081).
- Licencia del código fuente y avisos de terceros (TASK-083, decisión D12).
- La documentación pública y legal (TASK-082), la ficha de la tienda (TASK-084) y la validación en equipos limpios (TASK-085) mencionan precio, reembolsos y activación: esperan a Polar y pasaron a F4-P.

Hito: los instaladores de Windows (y de macOS si TASK-079 fue viable) se construyen en GitHub Actions, con sumas y notas, y la extensión guía la instalación del motor.

## F4-P. Lo que depende de Polar (al final, antes del lanzamiento)

Todo esto espera la respuesta de soporte de Polar a las preguntas de [docs/research/polar.md](research/polar.md) (¿acepta el producto? ¿archivar deja las claves validando? ¿cuenta de pagos desde Colombia?). Si Polar lo rechaza, esta fase se reescribe con otro proveedor y un ADR nuevo; nada de las fases anteriores se pierde.

Orden:

1. Cuenta y producto en el sandbox de Polar, compras de prueba y revisión de la organización (TASK-075, Juan Diego con lo que deja Claude).
2. Activación con la API pública de Polar: validación directa, sin "activar" (TASK-077).
3. Panel: licencia, apoyo y desbloqueo (TASK-078).
4. Documentación pública y documentos de privacidad, condiciones, licencia y reembolsos, en cuatro idiomas (TASK-082).
5. Ficha de la Chrome Web Store, primero no listada (TASK-084).
6. Validación en equipos limpios: instalar, activar, actualizar y desinstalar (TASK-085).
7. Condiciones antes del lanzamiento (TASK-086).

Hito: en un Windows limpio (y en un Mac limpio si TASK-079 fue viable), alguien sin herramientas de desarrollo instala la extensión de la tienda y el motor de GitHub Releases, hace una tarea, vence la prueba, compra con el mínimo en el sandbox de Polar, activa, actualiza sin perder nada, sigue activado sin red y desinstala.

## F5. Lanzamiento

- Condiciones antes del lanzamiento (TASK-086, ya en F4-P): términos de los sitios de IA, políticas de la tienda, aceptación de Polar en producción, privacidad y revisión de traducciones.
- Prueba manual de DeepSeek real (TASK-030, decisión de Juan Diego: al final de todo).
- Lanzamiento: Windows y, si superó la prueba, macOS (TASK-087). Recomendada antes: la validación con personas (TASK-017).

Promoción orgánica (TikTok, YouTube, comunidades de desarrolladores). Sin publicidad pagada ni metas comerciales obligatorias.

## Estimación revisada (2026-12-07)

En sesiones de Claude, al ritmo de las últimas fases; no incluye las esperas de terceros ni el trabajo de Juan Diego.

| Fase | Sesiones | Esperas y trabajo de Juan Diego |
|---|---|---|
| F3-X (072, 069, 062, 063, 064, 061) | 7–9 | Revisar `DESIGN.md` y textos con riesgo |
| F3-M (073) | 1 | — |
| F3-P restante (059, 060) | 2 | Banco con chats reales (066) |
| F4-L (074, 076, hechas) | 2 | — |
| F4-W (043 a 045) | 0 | **Hecha** el 2026-12-09 |
| F4-D (046, 079 a 081, 083) | 4–5 | Prueba en limpio de macOS y Windows, decisión D12 |
| F4-P (075, 077, 078, 082, 084 a 086) | 5–6 | Respuesta de soporte de Polar, cuenta del sandbox y de la tienda, compras de prueba, revisión de la tienda (días a semanas) |
| F5 (086, 030, 087) | 2 | Aprobación de Polar en producción, compra real, publicar |

## Después (sin ficha todavía)

- Enseñar imágenes al modelo cuando el plan del chat admite adjuntos (prueba de concepto por sitio).
- Instantánea de git antes de una tarea, para deshacer también el efecto de los comandos cuando la carpeta es un repositorio.
- Aviso en el panel cuando el sitio pasa a un modelo menor.
- Windows ARM64 y macOS Intel, si se pueden probar (ADR-0047).
- Firma comercial (Authenticode, Developer ID y notarización) solo si el proyecto genera interés o ingresos que la justifiquen (ADR-0047).
- Microsoft Store, Homebrew o winget.
- Una última versión sin restricciones comerciales si algún día se abandona la monetización (ADR-0045, punto 9; posibilidad, no compromiso).

## F6. Panel de VS Code (2–4 semanas extra)

Mismo motor y chats por IPC, contexto del editor, diffs nativos, Workspace Trust.

## Decisiones bloqueantes

| # | Decisión | Dueño | Bloquea | Estado |
|---|---|---|---|---|
| D1 | Beta funciona sin receptor de telemetría | Claude | — | Decidida, ADR-0003; ampliada por ADR-0045: sin telemetría remota en ningún caso |
| D2 | Licencia verificada offline, sin consultar al backend en cada sesión | Claude | F4-L | Redefinida por ADR-0046: sin backend; validación con Polar una sola vez al activar y nunca después |
| D3 | Vía para conectar la cuenta gratuita del usuario | Juan Diego con ADR-0010 (TASK-011) | Alcance de F2 | Decidida: modo asistido en el chat del proveedor (ADR-0011, ADR-0016) |
| D4 | Modelo para el desarrollo: Ollama local o API oficial | Juan Diego | TASK-006 | Decidida: Ollama local, solo para pruebas (ADR-0004, ADR-0009) |
| D5 | Precio y proveedor de pagos | Juan Diego | F4-L | **Decidida** (ADR-0045): pago único "paga lo que quieras" desde USD 3,99 en Polar, documentación de Polar validada el 2026-12-09 (TASK-074), falta sandbox y revisión de la organización. Supera la recomendación de la auditoría (USD 19–29) |
| D6 | Apple Developer Program (USD 99/año) | Juan Diego | Instalador de macOS | **Decidida** (ADR-0047): no al inicio; `.pkg` con firma ad hoc si TASK-079 lo da por viable |
| D7 | Certificado de firma de código para Windows (Authenticode) | Juan Diego | Instalador de Windows | **Decidida** (ADR-0047): no al inicio; avisos de SmartScreen documentados |
| D8 | A quién se dirige primero el lanzamiento: quien ya paga un plan de chat, o público no técnico con cuenta gratuita | Juan Diego | Texto del lanzamiento y de la ficha de la tienda (TASK-084, TASK-087) | Abierta; ya no afecta al precio ni bloquea código. Recomendación: decidirla con el resultado de TASK-066. Dato de TASK-057: correo, calendario, Drive y mensajería de empresa no se pueden conectar hoy con un inicio de sesión sencillo |
| D9 | Cuenta de la Chrome Web Store (USD 5) y ficha no listada de prueba | Juan Diego | TASK-084 | Aprobada en el presupuesto (ADR-0045); falta abrir la cuenta. Recomendación: abrirla cuando exista el asistente (TASK-081) y probar la revisión con una ficha no listada |
| D10 | Preguntar el modo de envío en el primer uso, con su riesgo, en vez de dejar el automático escondido | Juan Diego | TASK-061 | Decidida el 2026-12-08: el primer uso lo pregunta, con las tres opciones y su riesgo a la vista; "Aprobar y enviar" viene marcada |
| D11 | Nombre y marca del producto | Juan Diego | TASK-084, producto de Polar, `docs/DESIGN.md` | Abierta. El plan usa "Agent Helper" (y "Agent Helper License" en Polar); si cambia, debe ser antes de la ficha de la tienda y del producto de producción en Polar |
| D12 | Licencia del código fuente del repositorio | Juan Diego | TASK-083, TASK-087 | **Decidida** el 2026-12-09: sin licencia (todos los derechos reservados, sin `LICENSE`) y el repositorio pasa a privado al lanzar. Proteger el código no le interesa; solo no quiere más que eso. Los avisos de terceros siguen (`THIRD_PARTY_NOTICES.txt`) |
| D14 | Dónde quedan Releases, Issues y documentación si el repositorio del código es privado | Juan Diego | TASK-080, TASK-081, TASK-082, TASK-087 | Abierta (surge de D12). Hoy el asistente enlaza las Releases y los Issues de este repositorio y la documentación iba en su GitHub Pages; con el repositorio privado no los vería nadie, Pages pediría un plan de pago y Actions tendría minutos limitados (los de macOS cuentan diez veces). Recomendación de Claude: un repositorio público aparte, solo para distribución (Releases, Issues y Pages, sin código), y compilar en el privado o en local |
| D13 | Revisión legal profesional de condiciones, privacidad y riesgos de los sitios de IA antes del lanzamiento | Juan Diego | TASK-086 | Abierta. No está presupuestada (ADR-0045). Recomendación: decidirla con el informe de TASK-086 |

## Bloqueantes del lanzamiento

Hechos que pueden impedir el lanzamiento público y no dependen solo de escribir código. Se revisan en TASK-086.

| # | Bloqueante | Tarea | Bloquea | Estado |
|---|---|---|---|---|
| B1 | Polar admite el producto, el precio variable con claves de licencia y los pagos a Colombia | TASK-074, TASK-075, TASK-086 | Todo el lanzamiento (si falla: otro proveedor y ADR nuevo) | Documentación validada el 2026-12-09 (TASK-074: viable con condiciones); falta la política de uso (soporte de Polar), el sandbox y la cuenta de pagos desde Colombia |
| B2 | Condiciones de uso de ChatGPT, Gemini y DeepSeek (ADR-0010) | TASK-086 | El sitio afectado, o todo | Riesgo conocido; revisión antes del lanzamiento |
| B3 | Revisión de la Chrome Web Store | TASK-084 | Todo el lanzamiento (sin tienda, solo público técnico) | Sin probar |
| B4 | Instalación limpia en Windows sin firma | TASK-046, TASK-085 | Todo el lanzamiento | Instalador hecho y probado en el equipo de desarrollo; falta un Windows limpio |
| B5 | Distribución gratuita de macOS viable | TASK-079 | Solo macOS (si falla, el lanzamiento es solo Windows) | Paquete y prueba automática hechos (ADR-0051, 2026-12-09); falta la prueba en un Mac limpio |
| B6 | Privacidad, condiciones de uso, licencia y reembolsos publicados | TASK-082 | Todo el lanzamiento | Pendiente |
| B7 | Licencia del código fuente decidida | TASK-083 (D12) | Todo el lanzamiento | Cerrado (2026-12-09): sin licencia, repositorio privado al lanzar; queda D14 |
| B8 | Interfaz completa en los cuatro idiomas | TASK-072 y siguientes | Todo el lanzamiento | En curso (base hecha en TASK-072) |
