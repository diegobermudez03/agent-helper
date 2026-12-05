# TASK-057: Catálogo de conectores para trabajo de oficina

- Estado: Pendiente
- Fase: F3-P
- Depende de: TASK-055
- Modelo sugerido: Opus, esfuerzo medio (investigación con búsqueda web)

## Objetivo

Que el catálogo responda a lo que pide un empleado de oficina. La beta preguntó por Canva, Google Drive, correo, mensajería de la empresa y un panel de registros; el catálogo actual (Notion, Linear, Sentry, Context7, Fetch) no cubre ninguno.

## Alcance

- Investigación en `docs/research/conectores-oficina.md`, con fecha y fuentes primarias: qué servidores MCP oficiales existen hoy para correo y calendario (Google, Microsoft), almacenamiento (Drive, OneDrive), diseño (Canva), mensajería (Slack, Teams), tareas (Notion, Asana, Trello) y cuáles cumplen los tres criterios del brief: tarea cotidiana demostrable desde instalación nueva, inicio de sesión que entiende una persona no técnica (OAuth con registro dinámico, sin crear una "app" ni pegar claves), y disponible para cuentas personales o gratuitas.
- Para cada candidato: URL, quién lo publica, qué datos ve, qué pide, términos, y resultado de una conexión real hecha por Juan Diego.
- Entradas nuevas en `sidepanel/catalog.js` solo para los que pasen los tres criterios; el resto queda en el documento con el motivo.
- Cuando un servicio muy pedido no tenga servidor oficial utilizable, decirlo en el catálogo ("aún no disponible") en vez de callarlo, para que la IA no lo prometa.

## Criterios de aceptación

- [ ] Documento de investigación con al menos correo, calendario, almacenamiento, diseño y mensajería evaluados.
- [ ] Cada entrada nueva conectada y usada una vez por Juan Diego desde el panel.
- [ ] `E2E_ONLY=catalog` en verde con el catálogo ampliado.

## Evidencia

## Notas

- Sin búsqueda desde la sesión, no afirmar que un servidor existe: los datos de entrenamiento pueden estar viejos. Verificar cada URL.
- Si casi ninguno cumple el criterio de inicio de sesión sencillo, es un dato para la decisión D8 (a quién se le vende primero): anotarlo.
