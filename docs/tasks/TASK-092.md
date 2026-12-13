# TASK-092: Extensión — el botón del cuadro de texto

- Estado: Hecha
- Fase: F7
- Depende de: TASK-091
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Convertir la extensión en lo que dice ADR-0053: un botón junto al cuadro de texto del chat que decide si el siguiente mensaje va bajo el protocolo, el ciclo corriendo en esa misma conversación y un panel lateral mínimo para aprobaciones, estado y ajustes.

## Alcance

**Script de contenido**
- **Botón**: se inserta junto al cuadro de texto (anclado con `adapters.composer()`), en shadow DOM, con dos estados (apagado / encendido). Encendido, dice qué carpeta se usará. Se apaga solo tras cada envío con protocolo.
- **Envío con protocolo**: al enviar con el botón encendido, la extensión toma el texto del cuadro, pide `runs.start {goal, folder, provider}` y escribe en el cuadro el primer mensaje del motor (aviso + marca + instrucciones + pedido), que se envía según el modo de envío.
- **Ciclo**: como hoy, pero sin gestión de conversación — se lee la respuesta de la IA, se entrega con `runs.reply`, se escribe el resultado siguiente, hasta que la ejecución termina. Si el sitio no deja enviar (límite de uso, conversación llena) el ciclo se detiene y se dice en el panel; no se abre nada nuevo.
- **Fin**: la ejecución termina cuando la IA responde sin bloque de llamadas. La extensión no escribe nada más: esa respuesta ya es para la persona.
- **La persona escribe a mano**: un mensaje del usuario sin marca mientras hay un ciclo lo detiene (`user_took_over`), como hoy.
- Fuera: `followConversation`, `chatUrls`, chats recientes, traspasos, `newConversation`, `limitReached` como cambio de conversación, modos de permisos por chat, adjuntos, memoria, propuestas de memoria, renombrar.

**Panel lateral**
- Se rehace sobre lo que queda: línea de estado (motor conectado, versión, página), **ciclo en curso** (pasos en palabras, como TASK-064), **lo que espera decisión** (aprobaciones de paso y de acción, "¿Se ejecutó?") y **ajustes**.
- Ajustes, los cuatro de ADR-0053: carpeta de trabajo (con el diálogo del sistema), envío automático sí/no, aprobación automática sí/no (modo de permisos) y segundos entre mensajes. Más una sección corta de servidores MCP.
- Fuera: vistas de Chat, Historial, Conectores con catálogo, Datos, Entorno, Idioma, Licencia, Ayuda, primer uso, exportar/importar.
- Todo el texto en español, escrito donde se usa.

**Carpeta por conversación**: `chrome.storage.local` guarda la última carpeta de cada conversación (clave: sitio + id de conversación) y la usa al encender el botón ahí. Sin registro, la carpeta por defecto de los ajustes.

**Idiomas**: se borran `extension/agent-helper/_locales/` (los cuatro), `i18n.js`, `install.js` y el primer uso guiado. Todo el texto del panel y del botón se escribe en español donde se usa.

**Manifiesto**: `manifest.json` pierde `_locales`, `default_locale` y los permisos que ya no se usen.

## Criterios de aceptación

- [x] En el sitio de pruebas, con el botón apagado, enviar un mensaje no provoca ninguna llamada al motor.
- [x] Con el botón encendido, el mensaje enviado lleva el aviso, la marca y las instrucciones, y abre un ciclo.
- [x] Cada mensaje automático empieza con la línea de aviso.
- [x] Una respuesta en prosa de la IA cierra el ciclo y el botón queda apagado.
- [x] Un paso con acciones con efectos espera decisión en el panel y corre al aprobarlo con un clic real.
- [x] Los cuatro ajustes cambian el comportamiento y no viven en el panel: quedan en la base del motor, y un panel nuevo los vuelve a leer de ahí.
- [x] La carpeta elegida en una conversación vuelve sola al volver a esa conversación.
- [x] `node scripts/css-check.mjs` en verde.

## Evidencia

Windows 11, 2026-12-12, Chrome real en modo headless contra el sitio de pruebas:

- `node scripts/extension-e2e.mjs` en verde (escenarios `basico` y `ajustes`, 48 comprobaciones). También cada uno por separado con `E2E_ONLY`.
  - `basico`: en la página solo queda el botón; nace apagado; con el botón apagado el mensaje se envía normal y no se abre ningún ciclo; un clic real lo enciende y dice la carpeta; el envío abre el ciclo y el botón se apaga solo; el mensaje empieza por `_Mensaje automático de Agent Helper; no hace falta leerlo._`, lleva `[agent-helper:4 run=… step=1]`, el pedido y las instrucciones; el parche espera aprobación en el panel y no se escribe nada hasta aprobarlo con un clic real; la respuesta en prosa cierra el ciclo; `notes.txt` queda con `hola\n`; el ciclo gasta tres mensajes del chat.
  - `ajustes`: carpeta por defecto y carpeta de la conversación (diálogo del sistema simulado); los cuatro ajustes quedan en el motor (`{"workdir":"…/proj-a","auto_send":false,"permission_mode":"accept_edits","message_delay_seconds":7}`) y en su base (`settings` de `agentd.db`); un panel nuevo los vuelve a leer; al volver a la conversación vuelve su carpeta; sin envío automático cada mensaje espera aprobación en el panel y en "Aceptar cambios de archivos" el parche no pide ninguna.
- `node scripts/css-check.mjs`: "css: panel.css usa solo las variables de DESIGN.md".
- `node --check` de `background.js`, `content/adapters.js`, `content/button.js`, `content/content.js`, `sidepanel/panel.js` y `scripts/extension-e2e.mjs`.
- Capturas revisadas una a una con `E2E_SHOTS`: `boton-encendido`, `panel-sin-ciclo`, `panel-aprobacion`, `panel-ciclo-terminado`, `panel-ajustes`.
- Sin motores de prueba huérfanos al terminar (`Get-CimInstance Win32_Process -Filter "Name='agentd.exe'"` → 0).

Lo que queda para TASK-093: el resto de la batería (permisos, comandos, código, interrupción, MCP) y la poda del sitio de pruebas. `docs/DESIGN.md` secciones 1 y 2 reescritas aquí.

## Notas

- El controlador sigue en el script de contenido y el panel sigue siendo solo vista (ADR-0019 en esa parte sigue valiendo: cerrar el panel no puede parar un ciclo).
- Los botones del panel solo responden a clics reales; el sitio de pruebas rechaza el clic de la extensión en enviar salvo con `?accept_synthetic=1`.
- Sin camuflaje: un clic de DOM y nada más (ADR-0016 en esa parte sigue valiendo).
