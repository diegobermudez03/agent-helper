# ADR-0048: Interfaz en cuatro idiomas: inglés, español, portugués y francés

- Fecha: 2026-12-07
- Estado: Aceptada (decisión de Juan Diego del 2026-12-07: la app no debe estar fija en español; diseño de Claude).

## Contexto

Todo lo que ve una persona está escrito en español dentro del código:

- Extensión: `sidepanel/panel.js` (~2600 líneas, la mayor parte de las cadenas), `panel.html`, `content/content.js` e `indicator.js` (indicador de la página), `background.js`, y el nombre, la descripción y el título de la acción en `manifest.json`.
- Motor: mensajes que llegan al usuario, como la página que ve al volver de iniciar sesión en un conector (`service/mcp_auth.go`) o los errores de importar un chat (`service/projfile.go`, "dice al usuario, en español…").
- Kit e instalador (`kit/LEEME.txt`, `instalar.sh`) y el aviso de datos de cada sitio.

Lo que ve la IA (instrucciones del protocolo, tarjeta, correcciones) está en inglés y le pide responder en el idioma del usuario (ADR-0018, TASK-050); eso funciona y no cambia.

El producto se publica para cualquiera (ADR-0045, ADR-0047). Juan Diego quiere inglés, español, portugués y francés.

## Decisión

### 1. Idiomas

| Idioma | Código de catálogo | Recibe también |
|---|---|---|
| Inglés (predeterminado y respaldo) | `en` | cualquier idioma no soportado |
| Español | `es` | `es-*` |
| Portugués de Brasil | `pt_BR` | `pt-*` (incluido `pt-PT`) |
| Francés | `fr` | `fr-*` |

Una sola variante por idioma. El español es neutro (sin voseo ni regionalismos).

### 2. Qué se traduce

Todo lo que ve una persona: panel, indicador de la página, notificaciones, nombre y descripción de la extensión (con `__MSG_…__` y `default_locale: "en"`), ficha de la Chrome Web Store, páginas y mensajes del motor que llegan al usuario, títulos de los diálogos del host, instaladores y desinstaladores, la documentación pública para usuarios y los textos de licencia y compra.

No se traduce:

- El protocolo con la IA (inglés).
- La documentación interna (`docs/`, `CLAUDE.md`, fichas, ADR, mensajes de commit: español, como hasta hoy).
- Los registros del motor y el informe para soporte: son para quien desarrolla y deben poder compararse entre usuarios; van en inglés con etiquetas fijas.

### 3. Mecanismo en la extensión

- Una sola fuente: `extension/agent-helper/_locales/<código>/messages.json`, en el formato de Chrome (lo necesitan el manifiesto y la tienda).
- Un `t(clave, parámetros)` propio que lee esos catálogos, porque `chrome.i18n.getMessage` solo sigue el idioma de Chrome y la persona debe poder elegir. Ajuste "Idioma": "Automático (el de Chrome)" o uno de los cuatro. Sin bibliotecas ni paso de compilación (la extensión no tiene, TASK-062).
- Parámetros con nombre (`{file}`), plurales con `Intl.PluralRules` (claves `_one` / `_other`), fechas y números con `Intl` en el idioma elegido.
- Cómo llegan los textos a los scripts de contenido (que comparten ámbito con la página, aprendizaje del 2026-11-29) se decide en TASK-072.

### 4. Mecanismo en el motor

- Lo que el motor quiere decirle a la persona viaja como **código y parámetros** (los errores de la API ya tienen `code`); el panel lo traduce. El texto en inglés que acompaña al código es para registros y para clientes sin catálogo.
- Lo poco que el motor o el host muestran por su cuenta (la página de vuelta del inicio de sesión de un conector, el título de los diálogos de carpetas y archivos) usa el idioma que el panel le comunica en los ajustes (`settings`), con un catálogo pequeño incluido y respaldo en inglés.

### 5. Reglas

- Ningún texto visible escrito en el código: todo pasa por los catálogos.
- Todo texto nuevo entra en los cuatro idiomas en la misma tarea (los traduce Claude). Un script (`scripts/i18n-check.mjs`, TASK-072) comprueba que cada clave exista en los cuatro catálogos, que coincidan los parámetros y que no queden claves sin uso; corre en CI (TASK-073).
- El vocabulario (una palabra por cosa) se fija por idioma en `docs/DESIGN.md` (TASK-063).
- Los textos con efecto legal o de riesgo (aviso de datos, modo automático, "Sin preguntar", condiciones de la licencia y de la compra) se traducen sin cambiar el sentido: Juan Diego revisa el español y el inglés; el portugués y el francés se revisan antes del lanzamiento (TASK-086).
- Las pruebas E2E fijan el idioma (español, para no reescribir sus comprobaciones de texto) y una prueba cambia de idioma.

## Alternativas descartadas

- **Solo `chrome.i18n`**: la persona no podría elegir idioma.
- **Una biblioteca como i18next**: añade una dependencia y obliga a un paso de compilación.
- **Español hasta el lanzamiento y traducir al final**: cada tarea de interfaz (TASK-061 a 064, la licencia, el asistente) escribiría textos que luego habría que extraer otra vez.
- **Portugués de Portugal y de Brasil por separado**: el doble de revisión para una diferencia que no impide entender.

## Consecuencias

- TASK-072 (base de idiomas) va antes de TASK-062 (panel), TASK-063 (texto), TASK-061 (primer uso) y de toda la interfaz de licencia e instalación.
- TASK-046 y TASK-079 (instaladores), TASK-082 (documentación) y TASK-084 (ficha de la tienda) entregan los cuatro idiomas.
- Las pruebas que buscan textos fijan el idioma.
