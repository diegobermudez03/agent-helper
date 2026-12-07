# Roadmap

Plazos acumulados desde el inicio del repositorio (29 nov 2026), con Claude implementando y Juan Diego dedicando 20–25 h/semana a coordinar, probar y decidir. No incluyen tiempos de aprobación de Paddle, proveedores, OAuth, firma o tiendas. Se reestima al cerrar cada fase.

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

- Instalador macOS del motor y del host nativo, sin app con ventana (sin firma pública o con firma si ya hay cuenta de Apple Developer).
- Herramientas de archivos frecuentes: leer PDF, DOCX y XLSX (TASK-029, ADR-0025; **Hecha** el 2026-12-02); buscar dentro de ellos (TASK-033; **Hecha** el 2026-12-05). Crear y editar Word y Excel lo hace la IA con scripts y el Python incluido (ADR-0027).
- Contexto entre conversaciones escrito por la IA, historial bajo demanda y conversaciones más largas en planes de pago (TASK-034, ADR-0026; **Hecha** el 2026-12-03).
- Entorno de trabajo incluido y descripción del equipo para la IA (TASK-042 **Hecha**; ADR-0027): `uv` y Python con bibliotecas de documentos (TASK-031 **Hecha** en macOS, ADR-0031; el motor corre bajo launchd, ADR-0032), Node para MCP de `npx` (TASK-047 **Hecha** en macOS, ADR-0035).
- Antes de la validación con personas: deshacer cambios y borrar a la papelera (TASK-038, ADR-0028; **Hecha** en macOS el 2026-12-03, Windows en TASK-046), aviso de datos y defensa contra instrucciones inyectadas (TASK-039, ADR-0029; **Hecha** el 2026-12-03), actualizaciones e informe para soporte (TASK-041, ADR-0030; **Hecha** en macOS el 2026-12-03).
- Seguir en otro proveedor al llegar al límite del plan gratuito y contador de mensajes (TASK-040, ADR-0034; **Hecha** el 2026-12-03); adjuntar archivos desde el panel (TASK-037, ADR-0033; **Hecha** en macOS el 2026-12-03).
- MCP por HTTP con OAuth + PKCE (TASK-035 **Hecha**, ADR-0036; falta la prueba con un conector remoto real de Juan Diego); catálogo de conectores en el panel (TASK-036 **Hecha**, ADR-0037; falta que Juan Diego revise la lista). El cliente stdio llegó en F2 (TASK-023).
- Exportación e importación de proyectos (TASK-032, ADR-0038; **Hecha** el 2026-12-05).
- Telemetría: solo si se decide activar una cohorte (por defecto, apagada y sin receptor).

Hito: primera demostración completa del profesor (PDF → guía → otro chat → exportar).

## F3-P. Protocolo v3 (tras la beta del 2026-12-05)

Replanificación de ADR-0039, con la [auditoría](auditoria/2026-12-05-beta-y-producto.md) como contexto. La beta del protocolo v2 funcionó en planes de pago y falló en ChatGPT gratis. Va antes que Windows y que la validación con personas.

Orden:

1. Medir: métricas por tarea y banco de ocho tareas (TASK-048, hecha, ADR-0040; sustituye a TASK-025). Línea base v2 de Juan Diego.
2. Protocolo v3, una sola versión: formato de respuesta sin JSON para textos largos y lector tolerante (TASK-049, hecha); instrucciones presentes en toda la conversación y presupuestos por sitio y plan (TASK-050, hecha el 2026-12-06: tarjeta del protocolo, `help`, recuperación, topes por sitio y plan, cupo de mensajes, retirado por TASK-067 y ADR-0042: el producto no supone cupos y reacciona al aviso de la página; los topes de tamaño se confirman con el banco); estado de ejecución explícito y herramientas unificadas (TASK-051, hecha el 2026-12-06: terminal sin estado, resultado del comando con `exit_code`/`timed_out` como campos, recortes en `more` con `read_more`, `read_files` con rangos y rechazo con motivo).
3. Aprobar por intención: parche de varios archivos, aprobar el paso y reglas de confianza (TASK-053, hecha el 2026-12-06: `apply_patch` con `files`, todo o nada; las acciones de un paso se aprueban juntas y, si una falla, las siguientes no corren; reglas por comando exacto o programa y subcomando, por tarea o por proyecto, que nunca saltan la guarda; la medida en la tarea 5 del banco con chats reales queda para la segunda beta, TASK-066).
4. Capacidades, por impacto: carpetas grandes (TASK-052, hecha el 2026-12-06: ignorados por defecto y `.gitignore`, `find_files` y mapa de la carpeta en el primer mensaje), procesos en segundo plano (TASK-054, hecha el 2026-12-06: `run_command` con `background`, `process_read`, `process_stop`, "En marcha" en el panel y muerte al terminar la tarea o reiniciar el motor), la IA propone conectores (TASK-055, hecha el 2026-12-06: `mcp_search` en el catálogo y el registro oficial, `mcp_propose` con tarjeta en el panel, inicio de sesión y resultado en el mismo ciclo; ADR-0041), MCP completo (TASK-056, hecha el 2026-12-06: recursos con `mcp_read`, imágenes y binarios guardados como archivos de la tarea, progreso en el panel y `structuredContent` aparte), catálogo de oficina (TASK-057, hecha en código el 2026-12-06: Canva, Trello, Todoist y Miro; Google, Microsoft, Slack, Asana, Dropbox y Box como "aún no disponible"; conexión real de Juan Diego pendiente), memoria por secciones y traspaso con estado (TASK-058, hecha en código el 2026-12-06: solo las secciones que cambian, `Decisions` solo crece salvo confirmación, `action_id` y estado del motor en el traspaso, extractos citados en las notas; medición con el banco de Juan Diego pendiente), web legible y búsqueda (TASK-059), PowerPoint y fórmulas de Excel (TASK-060).
5. Segunda beta con el banco (TASK-066).

Hito: en al menos un plan gratuito, seis de las ocho tareas del banco terminan sin intervención fuera de las aprobaciones, con menos de un error de formato por tarea de media. Si no se cumple, el lanzamiento se dirige a quien ya paga un plan de chat (decisión D8).

## F3-X. Experiencia (en paralelo con F3-P desde el paso 3)

- **Solo chats, sin proyectos (ADR-0043, primero de F3-X)**: el motor guarda chats con su memoria, carpeta y permisos (TASK-068, hecha el 2026-12-06), la IA les pone nombre (TASK-069) y el panel deja de mostrar proyectos (TASK-070, hecha el 2026-12-06).
- **Chats híbridos (ADR-0044)**: conversar a mano en el chat y pedir desde el panel en la misma conversación (TASK-071, hecha el 2026-12-07).
- Primer uso guiado (TASK-061, tras TASK-070).
- Panel reorganizado alrededor de la conversación, con `docs/DESIGN.md` (TASK-062).
- Texto de la interfaz (TASK-063).
- Pasos y entregables legibles para quien no programa (TASK-064).

Hito: una persona que no vio el producto completa el primer uso y la tarea de ejemplo sin ayuda; después, la validación con 3 a 5 personas (TASK-017), que pasa a depender de TASK-061 a 064, TASK-068 a 070 y de TASK-066.

## F3-W. Windows (después del protocolo v3, desde un equipo Windows)

ADR-0027: Windows es plataforma de primera. Hoy el motor no compila para Windows. Va después de F3-P (ADR-0039): TASK-043 porta el paquete `command`, que TASK-051 y TASK-054 cambian; portarlo antes sería hacerlo dos veces. Toda función nueva de F3-P se diseña ya para los dos sistemas.

- Núcleo del motor: compilar, procesos con Job Objects, PowerShell, rutas y secretos propios de Windows (TASK-043).
- Canal del motor, host de Native Messaging en el registro, diálogos y Administrador de credenciales (TASK-044).
- Pruebas de punta a punta y scripts de desarrollo portables (TASK-045).
- Kit de prueba e instalador por usuario, SmartScreen y Mark of the Web (TASK-046).

Hito: la misma demostración de F3 en un Windows real, y la batería de la extensión en verde en los dos sistemas.

## F4. Primera versión pública (semanas 9–14)

- Windows: pasó a F3-W (ADR-0027).
- Distribución para personas no técnicas: Chrome Web Store (primero una ficha no listada para conocer la revisión) e instalador firmado sin Terminal (TASK-065; decisiones D9, D6 y D11).
- Backend de cuentas: Firebase Auth, Cloud Run, Firestore; prueba de 14 días, licencias Ed25519, activación y recuperación.
- Paddle: checkout, webhooks idempotentes, reembolsos, cambio de pasarela.
- Términos, privacidad, release reproducible (versión, checksums, changelog, rollback).

- Al final de todo, antes de publicar: prueba manual de DeepSeek real (TASK-030, decisión de Juan Diego).

Condicionado a: aprobación de Paddle y de las integraciones anunciadas; precio decidido.

## Después (sin ficha todavía)

- Enseñar imágenes al modelo cuando el plan del chat admite adjuntos (prueba de concepto por sitio).
- Instantánea de git antes de una tarea, para deshacer también el efecto de los comandos cuando la carpeta es un repositorio.
- Aviso en el panel cuando el sitio pasa a un modelo menor.

## F5. Panel de VS Code (2–4 semanas extra)

Mismo motor y proyectos por IPC, contexto del editor, diffs nativos, Workspace Trust.

## Decisiones bloqueantes

| # | Decisión | Dueño | Bloquea | Estado |
|---|---|---|---|---|
| D1 | Beta funciona sin receptor de telemetría | Claude | — | Decidida, ADR-0003 |
| D2 | Licencia verificada offline, sin consultar al backend en cada sesión | Claude | F4 | Decidida (diseño del Word), se implementa en F4 |
| D3 | Vía para conectar la cuenta gratuita del usuario | Juan Diego con ADR-0010 (TASK-011) | Alcance de F2 | Decidida: modo asistido en el chat del proveedor, el usuario envía cada mensaje; escritorio solo motor (ADR-0011) |
| D4 | Modelo para el desarrollo: Ollama local o API oficial | Juan Diego | TASK-006 | Decidida: Ollama local, solo para pruebas (ADR-0004, ADR-0009) |
| D5 | Precio final y cuenta de Paddle | Juan Diego | F4 | Abierta. Recomendación de la auditoría: pago único de USD 19 a 29 con un año de actualizaciones, no USD 3 a 4,99 |
| D6 | Apple Developer Program (USD 99/año) | Juan Diego | Instalador firmado (F3/F4) | Más adelante |
| D7 | Certificado de firma de código para Windows (Authenticode) | Juan Diego | Instalador de Windows sin aviso de SmartScreen (F4) | Más adelante |
| D8 | A quién se le vende primero: quien ya paga un plan de chat, o público no técnico con cuenta gratuita | Juan Diego | Promesa del lanzamiento, prioridad de TASK-057 y TASK-065 | Abierta. Recomendación: primero quien ya paga; el otro cuando TASK-066 pase en un plan gratuito. Dato de TASK-057: correo, calendario, Drive y mensajería de empresa no se pueden conectar hoy con un inicio de sesión sencillo (`docs/research/conectores-oficina.md`) |
| D9 | Cuenta de la Chrome Web Store (USD 5) y ficha no listada de prueba | Juan Diego | TASK-065 | Abierta. Recomendación: abrirla ya |
| D10 | Preguntar el modo de envío en el primer uso, con su riesgo, en vez de dejar el automático escondido | Juan Diego | TASK-061 | Abierta. Recomendación: preguntarlo |
| D11 | Nombre y marca del producto | Juan Diego | TASK-065, `docs/DESIGN.md` | Abierta |
