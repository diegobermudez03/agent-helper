# ADR-0034: Seguir una tarea en otro chat web y contador de mensajes

- Fecha: 2026-12-03
- Estado: Aceptada (TASK-040). Amplía ADR-0023 (varias conversaciones por chat lógico) con un motivo nuevo de traspaso: cambiar de sitio.

## Contexto

El cupo del plan gratuito es el cuello de botella real: ChatGPT gratis admite unos 10 mensajes cada 5 h con el modelo principal, y la tarea de la tesis (TASK-029) usó 10. El mismo proyecto ya funciona en varios chats (ADR-0016) y el motor sabe pasar una tarea a otra conversación con un traspaso (ADR-0023, ADR-0026). Falta aprovecharlo cuando un sitio se queda sin cupo, y que el usuario vea cuánto lleva gastado antes de llegar ahí.

## Decisión

### Motor

- Motivo de traspaso nuevo **`switch`**: el texto pendiente va a una conversación nueva de **otro proveedor**. `runs.new_conversation {run_id, step, reason: "switch", provider: "assisted:<sitio>", paid_plan}`.
  - El texto pendiente pasa a ser un traspaso (instrucciones completas, mensaje del usuario, contexto del proyecto, lo hecho y los resultados nuevos) que dice que la tarea empezó en otro chat (ChatGPT, …), que no pudo seguir y que el usuario la movió. Sin notas de la IA: el sitio de antes ya no responde.
  - La ejecución toma los topes del sitio nuevo (`max_message_bytes` y `conversation_budget` con su plan de pago): lo que bajaron los rechazos por largo en el sitio anterior no vale ahí.
  - Vale aunque el texto ya fuera un traspaso (el sitio llegó a su límite mientras se abría la conversación nueva) y para volver al sitio del chat antes de que el otro responda.
  - Solo entre chats web con sesión asistida: un modelo local o simulado no tiene a dónde pasar.
- El chat lógico **cambia de proveedor cuando el sitio nuevo responde** al traspaso, en la misma transacción que abre la conversación siguiente (`store.SetReply`). Si el usuario cancela antes, el chat sigue en el sitio de antes. Así se mantiene la regla de ADR-0023: el traspaso existe cuando el chat responde.
- `runs.start {provider}`: la extensión dice desde qué sitio escribe el usuario. Si no es el del chat (la tarea anterior siguió en otro sitio y el usuario vuelve al de antes), el ciclo empieza en una conversación nueva de ese sitio con todo lo de un primer ciclo (motivo `switch` en el paso 0).
- Esquema 13: `runs.handoff_provider`, `handoffs.provider` y `handoffs.from_provider`. `api.Run.handoff_provider` y `api.Handoff.provider/from_provider`. No sube `ipc.ProtocolVersion`: campos opcionales y un motivo nuevo que un motor viejo rechaza como `invalid`.

### Extensión

- Cuando la ejecución espera la respuesta y el chat llegó a su **límite de uso** (estado de página `limit`, fase `limit`), dio error, no se pudo escribir el mensaje o no se pudo abrir la conversación nueva, el panel ofrece **"Seguir en Gemini / ChatGPT / DeepSeek"** (los demás sitios). Solo con un clic real.
- Al pulsarlo, la pestaña pide el traspaso al motor y el service worker **abre una pestaña del sitio destino** (`tab:open`, junto a la actual) con el estado ya puesto: la ejecución y la conversación que se abre para el traspaso. La pestaña de antes suelta la tarea (`movedTo`) y su panel dice dónde sigue hasta que termine.
  - La pestaña nueva sigue con lo de siempre (ADR-0023): escribe el traspaso solo en esa conversación vacía y lo envía según el **modo de envío del sitio destino** (en "aprobar y enviar" se aprueba, salvo el primer mensaje del ciclo).
  - Si el aviso de datos del sitio destino no se aceptó (ADR-0029), no escribe nada hasta aceptarlo (fase `site_notice`).
  - Si la pestaña no se abrió, la de antes lo dice (fase `switch_elsewhere`) y "Seguir en …" la vuelve a abrir sin pedir otro traspaso.
  - `tab:open` solo abre los orígenes conocidos (chatgpt.com, gemini.google.com, chat.deepseek.com) o el sitio de pruebas.
  - Abrir el panel lateral de la pestaña nueva pide un gesto del usuario que ya se consumió: se intenta y, si Chrome no lo abre, el indicador de la página pide abrirlo con el ícono.
- **Un límite de uso no impide leer una respuesta que ya llegó**: el aviso suele aparecer justo después de la última respuesta. Bloquea escribir y enviar.

### Contador de mensajes

Retirado por ADR-0042 (extensión 0.32.0): no se cuentan mensajes ni se estiman cupos. Al ver el aviso de límite, la tarea prueba primero una conversación nueva del mismo sitio y solo si tampoco deja ofrece seguir en otro chat.

- El service worker cuenta cada respuesta entregada al motor por sitio (`usage[site].at`, últimas 24 h) y cuándo se vio el aviso de límite (`usage[site].limitAt`), en `chrome.storage.local`. Solo cuenta los mensajes del agente; los que el usuario escribe a mano en el chat no.
- Cupo estimado por sitio (`SITE_QUOTA`, provisional hasta TASK-025): ChatGPT, 10 mensajes en 5 h en el plan gratuito; Gemini y DeepSeek, sin cifra (ventana de 24 h). Con plan de pago no se estima.
- El panel muestra debajo del cuadro los mensajes del agente al sitio en su ventana y avisa (sin bloquear) si está cerca del cupo (80 %) o si vio el límite en la ventana, nombrando los otros chats. Cada tarea muestra cuántos mensajes del chat usó (`step_count`).

## Alternativas

- **Cambiar de sitio en la misma pestaña** (navegar a otro dominio): la pestaña dejaría la conversación del sitio de antes, que el usuario puede querer seguir cuando vuelva el cupo, y el panel lateral es por pestaña.
- **Cambiar el proveedor del chat al pedir el cambio**: si el usuario cancela antes de que el sitio nuevo responda, el chat quedaría en un sitio donde no pasó nada. Se cambia al responder, como el traspaso de ADR-0023.
- **Un chat del motor nuevo en el sitio destino**: el usuario vería la tarea partida en dos chats y el traspaso no tendría lo hecho en el ciclo.
- **Pedir notas a la IA antes de cambiar**: el sitio de antes llegó a su límite; no responde.
- **Ofrecerlo en cada envío** (como "Seguir en una conversación nueva"): dos botones más en cada aprobación son ruido; se ofrece cuando algo impide seguir (límite, error, mensaje que no se escribe, conversación que no se abre).
- **Contar en el motor**: el motor no sabe desde qué sitio se envió cada mensaje de una ejecución que cambió de sitio, y el contador es una ayuda de la interfaz.

## Consecuencias

- Las cifras de cupo son estimaciones; se ajustan con TASK-025. Los avisos de límite de Gemini y DeepSeek se reconocen por palabras (ADR-0024) y están sin confirmar en los sitios reales.
- `project_history` sigue mostrando por tarea el proveedor actual del chat, no el de cada mensaje.
- El sitio de pruebas admite `?limit_after=<variante>:<n>` (aviso de límite tras n respuestas en esa variante) y `?count_key=<nombre>` (el guion sigue entre variantes). Prueba: `E2E_ONLY=switch node scripts/extension-e2e.mjs`.
- Extensión 0.17.0.
