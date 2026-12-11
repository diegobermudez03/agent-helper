# TASK-092: Extensión — el botón del cuadro de texto

- Estado: Pendiente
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

- [ ] En el sitio de pruebas, con el botón apagado, enviar un mensaje no provoca ninguna llamada al motor.
- [ ] Con el botón encendido, el mensaje enviado lleva el aviso, la marca y las instrucciones, y abre un ciclo.
- [ ] Cada mensaje automático empieza con la línea de aviso.
- [ ] Una respuesta en prosa de la IA cierra el ciclo y el botón queda apagado.
- [ ] Un paso con acciones con efectos espera decisión en el panel y corre al aprobarlo con un clic real.
- [ ] Los cuatro ajustes cambian el comportamiento y sobreviven a recargar la extensión.
- [ ] La carpeta elegida en una conversación vuelve sola al volver a esa conversación.
- [ ] `node scripts/css-check.mjs` en verde.

## Evidencia

## Notas

- El controlador sigue en el script de contenido y el panel sigue siendo solo vista (ADR-0019 en esa parte sigue valiendo: cerrar el panel no puede parar un ciclo).
- Los botones del panel solo responden a clics reales; el sitio de pruebas rechaza el clic de la extensión en enviar salvo con `?accept_synthetic=1`.
- Sin camuflaje: un clic de DOM y nada más (ADR-0016 en esa parte sigue valiendo).
