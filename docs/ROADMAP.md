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

## F2. Modo asistido en el chat del proveedor (semanas 4–6)

Centro del producto (ADR-0011): el usuario trabaja en su chat gratuito (ChatGPT primero) y la extensión prepara cada mensaje; el usuario pulsa enviar.

- Motor como servicio de fondo y puente de Native Messaging con la extensión (TASK-012, hecha; ADR-0013).
- Sesión asistida en el motor: estado `awaiting_reply` con el texto a insertar, `runs.reply`, resumen de proyecto; la extensión consulta, sin notificaciones empujadas (TASK-013, hecha; ADR-0012).
- Sitio de pruebas controlado que imita un chat, con variantes (TASK-014); el E2E con la extensión cargada se hace en TASK-015.
- Extensión MV3: adaptador asistido para ChatGPT (insertar prompt y resultados, leer la respuesta visible, tarjetas de aprobación, `ui_unrecognized`) (TASK-015).
- Panel lateral: proyecto, carpetas autorizadas (diálogo del sistema vía host), historial y resumen para continuar en otro chat (TASK-016, hecha el 2026-12-01; ADR-0015). El panel sigue dentro de la página; `chrome.sidePanel` se reconsidera tras TASK-017.
- Validación con 3–5 personas no técnicas en una tarea real (TASK-017, Juan Diego). Guion y kit de instalación sin Go listos el 2026-12-01; faltan las sesiones.
- Después de validar: adaptadores de Gemini y DeepSeek.

Hito: una persona no técnica completa una tarea real (editar un archivo de su carpeta con aprobación) desde su cuenta gratuita de ChatGPT, con un clic de enviar por paso.

## F3. Beta privada (semanas 6–8)

- Instalador macOS del motor y del host nativo, sin app con ventana (sin firma pública o con firma si ya hay cuenta de Apple Developer).
- Herramientas de archivos frecuentes: XLSX, DOCX, PDF.
- Cliente MCP (stdio y HTTP con OAuth + PKCE) y un conector autenticado (Google Drive/Docs).
- Exportación e importación de proyectos.
- Telemetría: solo si se decide activar una cohorte (por defecto, apagada y sin receptor).

Hito: primera demostración completa del profesor (PDF → guía → otro chat → exportar).

## F4. Primera versión pública (semanas 9–14)

- Windows (named pipes con ACL, instalador).
- Backend de cuentas: Firebase Auth, Cloud Run, Firestore; prueba de 14 días, licencias Ed25519, activación y recuperación.
- Paddle: checkout, webhooks idempotentes, reembolsos, cambio de pasarela.
- Términos, privacidad, release reproducible (versión, checksums, changelog, rollback).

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
