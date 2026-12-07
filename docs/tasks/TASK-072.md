# TASK-072: Interfaz en cuatro idiomas: base

- Estado: Pendiente
- Fase: F3-X (primera de la fase)
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0048: que ningún texto visible esté escrito en el código y que la extensión, el host y el motor muestren la interfaz en inglés, español, portugués de Brasil o francés. Va antes de TASK-062, TASK-063, TASK-061 y de la interfaz de licencia e instalación, para que esas tareas escriban claves y no cadenas.

## Alcance

- Catálogos `extension/agent-helper/_locales/{en,es,pt_BR,fr}/messages.json`; `default_locale: "en"`; nombre, descripción y título de la acción del manifiesto con `__MSG_…__`.
- Un `t(clave, parámetros)` compartido por el panel, los scripts de contenido y el service worker: idioma elegido, respaldo en inglés, parámetros con nombre, plurales con `Intl.PluralRules` (`_one` / `_other`), fechas y números con `Intl`.
- Ajuste "Idioma" en la ayuda (o en Ajustes, si TASK-062 ya existe): "Automático (el de Chrome)" con el mapeo de ADR-0048, o uno de los cuatro. Se guarda en `chrome.storage.local`, se comunica al motor (`settings.update {ui_language}`) y redibuja el panel y el indicador sin recargar.
- Extraer todas las cadenas visibles de `panel.js`, `panel.html`, `content.js`, `indicator.js`, `background.js` y `markdown.js`, incluidos el aviso de datos de cada sitio y los textos de los modos.
- Motor y host:
  - Inventario de lo que llega a la persona: errores de `service` y de `projfile` (importar), la página de vuelta del inicio de sesión de un conector (`mcp_auth.go`), estados de Python y Node, mensajes del host al panel, título de los diálogos de carpetas y archivos.
  - Los errores viajan con `code` y `params` y el panel los traduce; el texto en inglés queda para registros.
  - La página de vuelta de OAuth y los títulos de los diálogos usan `ui_language` con un catálogo pequeño incluido en el motor (paquete propio, p. ej. `internal/i18n`) y respaldo en inglés.
- El informe para soporte y las métricas copiadas pasan a etiquetas fijas en inglés (ADR-0048).
- `scripts/i18n-check.mjs`: cada clave en los cuatro catálogos con los mismos parámetros, ninguna clave sin uso, y una búsqueda heurística de cadenas visibles que se quedaron en el código (`textContent`, `h(…)`, `title`, `placeholder`, `aria-label` con letras).
- Traducciones: el español es el texto de hoy, sin reescribirlo (acortar y fijar el vocabulario es TASK-063). Inglés, portugués y francés los traduce Claude, sin cambiar el sentido de los avisos de riesgo.
- Pruebas: la batería E2E fija el idioma en español (sus comprobaciones de texto no cambian); escenario nuevo `E2E_ONLY=i18n`.
- `CLAUDE.md`: comando de verificación y regla de los cuatro idiomas.

## Criterios de aceptación

- [ ] `node scripts/i18n-check.mjs` en verde y en la verificación de la extensión de `CLAUDE.md`.
- [ ] `E2E_ONLY=i18n`: con clics reales cambia a inglés, francés y portugués; panel e indicador muestran textos de ese catálogo; la página de vuelta de OAuth del servidor de prueba sale en el idioma elegido.
- [ ] Batería E2E completa en verde con el idioma fijo.
- [ ] Pruebas del motor: un error de importar devuelve código y parámetros; la página de OAuth sale en el idioma configurado y en inglés sin él.
- [ ] Capturas (`E2E_SHOTS`) del panel en los cuatro idiomas, revisadas una por una: ningún texto en otro idioma ni cortado.
- [ ] Juan Diego revisa en inglés el aviso de datos y los avisos de los modos.

## Evidencia

## Notas

- Los scripts de contenido comparten ámbito global (aprendizaje del 2026-11-29): `t` va en `self.AH`, sin nombres de primer nivel nuevos.
- Cómo llegan los catálogos a los scripts de contenido: pasarlos desde el service worker al conectar o declararlos en `web_accessible_resources`. Preferir lo primero: un recurso accesible permite a la página detectar la extensión.
- Los textos que ve la IA no se traducen (siguen en inglés).
