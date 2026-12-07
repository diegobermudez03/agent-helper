# TASK-072: Interfaz en cuatro idiomas: base

- Estado: Hecha (2026-12-07; falta la revisión de Juan Diego del inglés, abajo)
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

- [x] `node scripts/i18n-check.mjs` en verde y en la verificación de la extensión de `CLAUDE.md`.
- [x] `E2E_ONLY=i18n`: con clics reales cambia a inglés, francés y portugués; panel e indicador muestran textos de ese catálogo; la página de vuelta de OAuth del servidor de prueba sale en el idioma elegido.
- [x] Batería E2E completa en verde con el idioma fijo.
- [x] Pruebas del motor: un error de importar devuelve código y parámetros; la página de OAuth sale en el idioma configurado y en inglés sin él.
- [x] Capturas (`E2E_SHOTS`) del panel en los cuatro idiomas, revisadas una por una: ningún texto en otro idioma ni cortado.
- [ ] Juan Diego revisa en inglés el aviso de datos y los avisos de los modos.

## Evidencia

Extensión 0.35.0. 687 claves (704 mensajes con las formas plurales) en `_locales/{en,es,pt_BR,fr}`; el español es el texto de antes, sin cambios.

- `node scripts/i18n-check.mjs` → `i18n: 687 claves en 4 idiomas, 10 del motor; sin problemas`. Se comprobó que detecta un texto en español añadido a mano a `content.js` (literal y plantilla).
- `cd engine && go test -race ./...` en verde; `go vet ./...` y `gofmt -l .` limpios. Nuevas o cambiadas: `internal/i18n` (`TestCatalogComplete`, `TestT`), `TestCatalogTranslations` (cada conector del catálogo y cada no disponible con textos en en, pt_BR y fr), `projfile_test` (importar devuelve `reason` como `import_not_chat`, `import_newer`, `import_damaged`), `attach_test` y la prueba de adjuntos del servicio (`ErrorCode` y `name`), `mcp_remote_test` (página de vuelta en inglés sin idioma, `lang="en"`; en español tras `settings.update {ui_language: "es"}`; idioma desconocido rechazado).
- `E2E_ONLY=i18n node scripts/extension-e2e.mjs` → `extension e2e: passed`: clics reales en Ayuda → Idioma pasan a inglés, francés y portugués; panel (pestañas, cuadro, Ayuda), estado de la tarea que escribe el script de contenido, texto y título del indicador de la página cambian sin recargar; el motor recibe `ui_language`; la página de vuelta de OAuth del servidor de prueba sale en francés (`lang="fr"`, "C’est fait : langues est connecté"); "Automático" sigue al idioma de Chrome; vuelta al español.
- Batería E2E completa (`caffeinate -i node scripts/extension-e2e.mjs`, idioma fijo en español): 1294 comprobaciones bien y un fallo, `node: botón Reintentar y detalle del error`, que era una línea perdida en la extracción (el detalle del error de Node); corregido y `E2E_ONLY=nodeenv` en verde.
- `scripts/build-tester-kit.sh && node scripts/kit-e2e.mjs` → `kit e2e: passed` (el kit ahora copia `i18n.js` y `_locales`). `node scripts/host-e2e.mjs` → `passed` (la extensión `host-test` hablaba aún el protocolo 3 desde TASK-070; pasa al 4).
- Capturas revisadas una por una: `60-idioma-<código>-chat`, `61-…-ayuda`, `62-…-datos` (aviso de datos de cada sitio), `63-…-envio` (modos de envío) en inglés, francés y portugués, `64-idioma-fr-oauth` y las de la batería en español. Sin textos de otro idioma ni cortados. En francés los dos puntos de "Manuel :" salen de la clave `label_colon`.

Cómo quedó:

- `extension/agent-helper/i18n.js` (`self.AHI18n`): `t`, `tn` (parámetros que son nodos), plurales con `Intl.PluralRules`, fechas y números con `Intl`, respaldo en inglés. El panel lo carga como script; los scripts de contenido piden los catálogos al service worker (`{type: 'i18n'}`); el service worker lo carga con `importScripts`.
- Manifiesto con `default_locale: "en"` y `__MSG_ext_name__`, `__MSG_ext_description__`, `__MSG_action_title__`.
- Errores con texto para la persona: `ipc.Error` lleva `reason` y `params` (importar, adjuntos, idioma desconocido); el host y el service worker los pasan tal cual y el panel los traduce (`errText`). El texto en inglés queda para registros.
- El rechazo del envío de un sitio se guarda como código (`send_not_accepted`, `no_send_button`) y se traduce al mostrarlo.
- Catálogo de conectores: `i18n` por entrada con título, resumen, qué ve y motivo; el motor elige con `ui_language`.
- Informe para soporte, sus marcas de limpieza (`<path>`, `<secret>`, `<text>`, `<user>`, `<email>`, `<connector>`) y métricas copiadas en inglés; el informe dice el idioma de la interfaz.
- Pendiente fuera del alcance: los mensajes de error del host y los de Python y Node que vienen del motor se muestran con el texto en inglés del motor (dentro de "Detalle" o tras un texto traducido); los títulos de los diálogos de carpetas y archivos llegan traducidos desde el panel.

Para Juan Diego (último criterio): revisar en inglés el aviso de datos (`62-idioma-en-datos`), los modos de envío (`63-idioma-en-envio`), los avisos de "Automatic" y "Don't ask" y las claves `data_chatgpt_off` y `data_gemini_off`, cuyos nombres de menús de ChatGPT y Gemini en inglés, portugués y francés son suposiciones sin comprobar en los sitios.

## Notas

- Los scripts de contenido comparten ámbito global (aprendizaje del 2026-11-29): `t` va en `self.AH`, sin nombres de primer nivel nuevos.
- Cómo llegan los catálogos a los scripts de contenido: pasarlos desde el service worker al conectar o declararlos en `web_accessible_resources`. Preferir lo primero: un recurso accesible permite a la página detectar la extensión.
- Los textos que ve la IA no se traducen (siguen en inglés).
