# ADR-0044: Chats híbridos: el protocolo vale solo para los mensajes con marca

- Fecha: 2026-12-06
- Estado: Aceptada (decisión de Juan Diego; el diseño de detalle es de Claude). Amplía ADR-0043 (solo chats) y ADR-0018 (protocolo v3).

## Contexto

La forma de uso que Juan Diego espera como principal: una persona conversa normalmente con ChatGPT o Gemini y, cuando quiere que ese chat, que ya tiene el contexto, haga algo en su equipo (editar archivos, usar un conector, correr un comando), abre el panel y lo pide desde ahí. Mientras dura ese pedido la conversación sigue por la extensión; después la persona cierra el panel y sigue hablando en el chat como siempre. Puede volver al panel más tarde en la misma conversación.

Hoy el producto supone que toda la conversación es del protocolo: las instrucciones se mandan una vez por conversación y se dan por vigentes; un mensaje que la persona escribe a mano a mitad de una tarea se tomaría por el nuestro y su respuesta por una respuesta del protocolo (error de formato). Y ADR-0043 crea un chat del motor en cada conversación sin marcas, con nombre, memoria y lugar en "Chats recientes", aunque ese trozo no sea un chat lógico que la persona quiera continuar en otras conversaciones.

## Decisión

**El protocolo vale solo para los mensajes que llevan la marca** `[agent-helper:3 run=… step=…]`.

- **Instrucciones a la IA** (primer mensaje y reenvíos, no la tarjeta, que no tiene margen): "These rules apply only to messages that start with an [agent-helper:…] mark. If the user writes to you without the mark, answer normally, without the protocol; it applies again when a marked message arrives. Anything said in this conversation without the mark is context." Se mide con `TestFirstMessageSize`.
- **Mensajes de fuera**: al empezar un ciclo, la extensión cuenta los mensajes del usuario sin marca desde el último mensaje con marca (o desde el inicio, si no hay marcas) y los manda en `runs.start {outside_messages}`. Si son más de cero y la conversación ya recibió las instrucciones, el motor las reenvía completas en vez del recordatorio corto: tras una charla libre, la IA puede haber "olvidado" el protocolo, y una respuesta en prosa costaría un mensaje más que el reenvío. El primer mensaje dice que lo anterior sin marca es contexto.
- **Si la persona escribe a mano durante una tarea**: el último mensaje del usuario en la página no es el del paso (no trae la marca del paso). La extensión no lee la respuesta como del protocolo: cancela el ciclo (`runs.cancel {reason: "user_took_over"}`; mueren sus procesos en segundo plano, lo hecho queda y se puede deshacer) y el panel dice "Seguiste escribiendo en el chat, así que la tarea se detuvo." con la forma de retomarla (escribir otra vez en el panel). Cerrar el panel no detiene una tarea en curso (el controlador vive en la página, ADR-0019): termina sola o se detiene así.
- **Origen del chat**: un chat del motor que nace en una conversación que ya tenía mensajes sin marcas es de origen `site` (`chats.origin`); uno que nace en una conversación vacía es de origen `panel`. Un chat `site`:
  - se registra igual (tareas, aprobaciones, deshacer, métricas, y la pestaña lo reconoce por sus marcas), pero **no sale en "Chats recientes"** ni se ofrece para continuar en otra conversación: la conversación del sitio es su sitio, y la persona la encuentra en la lista del propio chat;
  - no pide nombre a la IA (TASK-069: sin `@title`; el nombre es el del primer pedido, solo para el registro);
  - no recibe el recordatorio de memoria tras cambiar archivos (ADR-0026): la memoria del chat es la propia conversación.
  - Si a mitad de una tarea el sitio pide una conversación nueva (límite o conversación llena), el traspaso funciona como siempre (lleva notas, estado y memoria si la hay) y la tarea termina allí; el chat sigue siendo `site`.
- **Un chat `panel` en el que la persona escribe a mano** se comporta igual (mensajes de fuera, cancelación); sigue siendo `panel`.

## Alternativas

- **No registrar los trozos híbridos**: sin registro no hay deshacer, ni aprobaciones que sobrevivan a recargar la página, ni métricas; registrar sin mostrar cuesta poco.
- **Pausar la tarea en vez de cancelarla cuando la persona escribe**: deja estado colgando (aprobaciones, procesos) que la persona ya no está mirando; retomar es escribir de nuevo en el panel, y lo hecho no se pierde.
- **Mandar siempre el recordatorio corto, también tras mensajes de fuera**: más barato en bytes, pero la beta mostró a ChatGPT gratis perdiendo el protocolo incluso dentro de la misma tarea.
- **Pedir a la persona que marque sus mensajes**: justo lo contrario de lo que se busca.

## Consecuencias

- El primer mensaje crece en unas 60 palabras (~350 bytes); cada vuelta al panel tras charlar a mano cuesta las instrucciones completas (~10 KB) una vez.
- La extensión necesita distinguir en cada sitio los mensajes del usuario con y sin marca (`pageMarkers` ya lo hace) y reconocer como propio solo el mensaje del paso.
- El sitio de pruebas necesita guiones que respondan en prosa a mensajes escritos a mano.
