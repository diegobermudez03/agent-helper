# ADR-0024: Adaptadores de Gemini y DeepSeek

- Fecha: 2026-12-02
- Estado: Aceptada (TASK-024). Extiende los adaptadores de la extensión (ADR-0014, ADR-0019) y los modos de envío (ADR-0020) a los otros dos sitios de ADR-0016.

## Contexto

ADR-0016 nombra tres chats para el modo asistido y el automático: ChatGPT, Gemini y DeepSeek. Hasta TASK-022 la extensión solo conocía ChatGPT. El motor ya tenía `assisted:gemini` y `assisted:deepseek` con sus topes de mensaje y de conversación. ADR-0010 pide avisar al usuario de que DeepSeek procesa los datos en China y se rige por ley china. Desde el portátil de trabajo no se puede abrir DeepSeek (dominios bloqueados) y, por las reglas del proyecto, la sesión no opera los sitios reales: la estructura de cada página se toma de lo conocido y se confirma con el diagnóstico del panel en la prueba manual.

## Decisión

- **Un adaptador por sitio, con el mismo contrato** (`adapters.js`). Gemini (`gemini-web`) se reconoce por sus elementos propios de Angular (`user-query`, `model-response`, `message-content`, `rich-textarea .ql-editor`), más estables que sus clases. DeepSeek (`deepseek-web`) usa las clases del sistema de diseño (`ds-message`, `ds-markdown`, `ds-icon-button`), el `textarea` del cuadro y `data-virtual-list-item-key` como id de mensaje; sus otras clases son de CSS modules y cambian.
- **El razonamiento visible no es la respuesta.** Gemini lo muestra en `model-thoughts` (fuera de `message-content`) y DeepSeek en `.ds-think-content`: `messageText` los descarta. Si el motor los leyera, un bloque ```json del razonamiento podría tomarse por la acción de la IA.
- **Enviar y detener son el mismo botón** en los dos sitios. El adaptador nunca devuelve como botón de enviar uno que está en modo "detener": en Gemini por su clase y etiqueta (`.send-button.stop`), en DeepSeek porque está activo con el cuadro vacío. Esa misma regla es la señal de "respondiendo" en DeepSeek, que no tiene otra estable.
- **Conversación nueva** (ADR-0023): `/app` en Gemini y `/` en DeepSeek.
- **Modo de envío por sitio**, como ya decía ADR-0020: Gemini y DeepSeek empiezan en "aprobar y enviar" aunque ChatGPT esté en otro modo, y el automático pide su propio aviso de riesgo.
- **Aviso de DeepSeek obligatorio una vez.** En una página de DeepSeek el panel muestra el aviso (servidores en China, ley de la República Popular China, tribunales de Hangzhou; lo que lea el agente sale del equipo) y no deja empezar una tarea hasta que el usuario pulsa "Entendido, usar DeepSeek" (clic real). Se guarda en `sendPrefs.deepseek.noticeAckAt` y no vuelve a salir en ese navegador.
- **Sitio de pruebas**: `/g/` imita la estructura de Gemini y `/d/` la de DeepSeek; en `127.0.0.1` la ruta decide el sitio (`siteFor`), así que cada variante tiene su propio modo de envío y su aviso, como el sitio real.

## Alternativas

- **Un adaptador genérico de "cualquier chat"** (cuadro y último mensaje por heurística): sirve para el diagnóstico, no para leer respuestas con fiabilidad; mezclaría el razonamiento con la respuesta.
- **Aviso de DeepSeek solo informativo, sin bloquear**: ADR-0010 lo marca como riesgo propio del sitio (jurisdicción y datos), distinto del de los términos; que el usuario lo vea al menos una vez antes de mandar archivos justifica un clic.
- **Pedir el aviso en cada tarea**: cansa y se acaba ignorando.
- **Detectar "respondiendo" en DeepSeek por los botones de acción del último mensaje**: dependería de clases cifradas que cambian con cada versión.

## Consecuencias

- Los selectores de los dos sitios no están confirmados en las páginas reales. La prueba manual (Juan Diego; DeepSeek desde un equipo personal) debe hacer una tarea completa y, si algo falla, copiar el diagnóstico del panel (ahora incluye los mensajes que reconoce cada variante, los `role=button` y `aria-disabled`) para ajustar el adaptador y la variante del sitio de pruebas.
- Si un usuario escribe en el cuadro de DeepSeek mientras el chat responde, la extensión lo verá como "listo" (la señal de respondiendo es el cuadro vacío). No llega a pulsar "detener" por eso: la extensión solo escribe y envía su mensaje después de entregar la respuesta anterior (que se entrega cuando deja de cambiar), y no escribe sobre texto ajeno en el cuadro.
- Los términos de Gemini (robots.txt que excluye `/app/`) siguen siendo de riesgo alto según ADR-0010; el aviso del modo automático lo cubre igual que en ChatGPT. La decisión D3 sigue siendo de Juan Diego.

## Prueba manual de Gemini (2026-12-02, TASK-029)

Al terminar cada ciclo en Gemini real, el panel se vaciaba y el mensaje siguiente abría otro chat del proyecto. Gemini cambia la dirección de `/app` a `/app/<id>` tras la primera respuesta; al terminar el ciclo la extensión vuelve a buscar el chat por la marca `[agent-helper:2 …]` del último mensaje del usuario, y no la encontraba: el texto oculto para lectores de pantalla ("Dijiste") va pegado delante de la primera línea, y con `textContent` la marca dejaba de estar al principio. `pageMarkers` lee ahora el texto visible (`messageText`, que quita lo oculto, también `.sr-only`). El sitio de pruebas lo reproduce con `/g/?conv_on_reply=1&hidden_in_query=1` (`E2E_ONLY=convurl`), que fallaba antes del arreglo. Extensión 0.9.1.
