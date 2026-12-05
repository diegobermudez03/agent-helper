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

## F3-W. Windows (en paralelo, desde un equipo Windows)

ADR-0027: Windows es plataforma de primera. Hoy el motor no compila para Windows.

- Núcleo del motor: compilar, procesos con Job Objects, PowerShell, rutas y secretos propios de Windows (TASK-043).
- Canal del motor, host de Native Messaging en el registro, diálogos y Administrador de credenciales (TASK-044).
- Pruebas de punta a punta y scripts de desarrollo portables (TASK-045).
- Kit de prueba e instalador por usuario, SmartScreen y Mark of the Web (TASK-046).

Hito: la misma demostración de F3 en un Windows real, y la batería de la extensión en verde en los dos sistemas.

## F4. Primera versión pública (semanas 9–14)

- Windows: pasó a F3-W (ADR-0027).
- Backend de cuentas: Firebase Auth, Cloud Run, Firestore; prueba de 14 días, licencias Ed25519, activación y recuperación.
- Paddle: checkout, webhooks idempotentes, reembolsos, cambio de pasarela.
- Términos, privacidad, release reproducible (versión, checksums, changelog, rollback).

- Al final de todo, antes de publicar: prueba manual de DeepSeek real (TASK-030, decisión de Juan Diego).

Condicionado a: aprobación de Paddle y de las integraciones anunciadas; precio decidido.

## F5. Panel de VS Code (2–4 semanas extra)

Mismo motor y proyectos por IPC, contexto del editor, diffs nativos, Workspace Trust.

## Decisiones bloqueantes

| # | Decisión | Dueño | Bloquea | Estado |
|---|---|---|---|---|
| D1 | Beta funciona sin receptor de telemetría | Claude | — | Decidida, ADR-0003 |
| D2 | Licencia verificada offline, sin consultar al backend en cada sesión | Claude | F4 | Decidida (diseño del Word), se implementa en F4 |
| D3 | Vía para conectar la cuenta gratuita del usuario | Juan Diego con ADR-0010 (TASK-011) | Alcance de F2 | Decidida: modo asistido en el chat del proveedor, el usuario envía cada mensaje; escritorio solo motor (ADR-0011) |
| D4 | Modelo para el desarrollo: Ollama local o API oficial | Juan Diego | TASK-006 | Decidida: Ollama local, solo para pruebas (ADR-0004, ADR-0009) |
| D5 | Precio final y cuenta de Paddle | Juan Diego | F4 | Más adelante |
| D6 | Apple Developer Program (USD 99/año) | Juan Diego | Instalador firmado (F3/F4) | Más adelante |
| D7 | Certificado de firma de código para Windows (Authenticode) | Juan Diego | Instalador de Windows sin aviso de SmartScreen (F4) | Más adelante |
