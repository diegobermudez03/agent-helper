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

Hito: demostración de desarrollo completa en la app de macOS (corregir archivo, aprobar diff, validar prueba) y cambio entre dos chats sin mover la ejecución.

## F2. Puente de Chrome (semanas 4–5)

- Host de Native Messaging, emparejamiento autenticado, protocolo versionado.
- Extensión MV3 con adaptadores por variante, clasificación de estados, `ui_unrecognized`.
- Sitio controlado con variantes y E2E con Playwright.
- Descarga o importación de recursos (imágenes) al proyecto.

Depende de: D3 (ADR-0010). TASK-011 no encontró ningún proveedor que permita que una extensión opere su chat web. Opciones para conectar la cuenta gratuita del usuario (ADR-0009): copiar y pegar, el chat llama a la app por MCP, o extensión que opera la pestaña. Mientras se decide, la extensión se prueba solo contra el sitio controlado.

## F3. Beta privada (semanas 6–8)

- Instalador macOS (sin firma pública o con firma si ya hay cuenta de Apple Developer).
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
| D3 | Vía para conectar la cuenta gratuita del usuario: copiar y pegar, MCP desde el chat o extensión que opera la pestaña | Juan Diego con ADR-0010 (TASK-011) | Alcance de F2, qué consultar con un abogado | Pendiente. Núcleo decidido (ADR-0009); recomendación en ADR-0010 |
| D4 | Modelo para el desarrollo: Ollama local o API oficial | Juan Diego | TASK-006 | Decidida: Ollama local, solo para pruebas (ADR-0004, ADR-0009) |
| D5 | Precio final y cuenta de Paddle | Juan Diego | F4 | Más adelante |
| D6 | Apple Developer Program (USD 99/año) | Juan Diego | Instalador firmado (F3/F4) | Más adelante |
