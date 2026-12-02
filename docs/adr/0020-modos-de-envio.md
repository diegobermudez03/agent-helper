# ADR-0020: Modos de envío en la extensión

- Fecha: 2026-12-01
- Estado: Aceptada (TASK-021). Detalla la parte "Modos de envío" de ADR-0016 sobre la vista de ADR-0019.

## Contexto

ADR-0016 fija tres modos: (a) manual, (b) aprobar en el panel y que la extensión envíe (por defecto) y (c) automático, opcional por proveedor (ChatGPT, Gemini, DeepSeek; nunca Claude), con aviso de riesgo, intervalo mínimo entre mensajes (5 s por defecto), cuenta regresiva y botón de detener, y sin camuflaje. Hasta TASK-020 la extensión solo escribía el mensaje en el cuadro del chat y el usuario pulsaba enviar. Falta decidir cómo envía la extensión, dónde se guarda el modo, cómo cuenta el intervalo, qué significa detener y cómo se detecta que un sitio rechaza el envío.

## Decisión

- **Cómo envía**: el adaptador de cada variante expone `sendButton()` y la extensión llama a `button.click()`. Nada más: sin Enter simulado, sin tecleo por partes, sin aleatoriedad, sin `chrome.debugger`. El texto se escribe como hasta ahora (`insertText`).
- **Modo por sitio**, en `chrome.storage.local` (`sendPrefs[site] = {mode, interval, rejected}`); vale para todas las pestañas del sitio. Por defecto `approve` y 5 s. El intervalo va de 3 a 600 s. El modo automático solo se guarda para los sitios de `AUTO_SITES` y con la confirmación del aviso desde el panel (clic real); mientras está activo, el panel muestra el aviso de riesgo fuera de los ajustes, siempre visible.
- **Aprobar y enviar**: el panel muestra el mensaje del paso (plegable, con su tamaño) y "Enviar al chat". El primer mensaje del ciclo no se aprueba aparte: el usuario acaba de escribirlo y pulsar Enviar en el panel. Un mensaje rehecho por largo se aprueba otra vez.
- **Intervalo**: empieza cuando el mensaje queda escrito en el cuadro, es decir, después del procesamiento del motor; la extensión no envía antes de `readyAt + intervalo`. Aplica a todo envío de la extensión salvo el primer mensaje del ciclo. En "aprobar y enviar", si el usuario aprueba antes de que pase, el panel muestra la cuenta regresiva.
- **Detener**: retiene el envío del lado de la extensión; la ejecución del motor no cambia (sigue en `awaiting_reply`, reanudable). En automático, el envío queda detenido hasta "Seguir", que vuelve a contar el intervalo; en "aprobar y enviar", Detener retira la aprobación. El usuario siempre puede enviar él mismo en el chat: la extensión detecta el mensaje igual que en modo manual.
- **Rechazo del sitio**: antes de pulsar se guarda `clicked {step, at}` en el estado de la pestaña. Si a los 4 s el texto sigue en el cuadro y el chat no muestra un mensaje nuevo del usuario, o si no aparece un botón de enviar utilizable, el sitio queda en modo manual (`rejected`) con un aviso en el panel y la opción "Volver a probar". No se reintenta el clic: un segundo intento podría duplicar el mensaje.
- Los cambios a archivos siguen pidiendo aprobación en todos los modos. Delegar esa aprobación (ADR-0016) queda fuera de esta tarea.

## Alternativas

- **`form.requestSubmit()` o un `KeyboardEvent` de Enter**: el primero depende de que el sitio use un formulario con `submit`; el segundo es simular una tecla, más cerca del camuflaje que ADR-0016 descarta. El botón es lo que el sitio ofrece para enviar.
- **Modo guardado en el motor**: lo usaría también la consola de desarrollo, pero el modo es una preferencia del navegador por sitio y el motor no sabe de sitios. Si hace falta compartirlo entre navegadores se mueve después.
- **Detener con una pausa en el motor**: obligaría a una transición nueva (`awaiting_reply` → `paused`) para algo que solo afecta a quién pulsa enviar.
- **Reintentar el clic si el sitio no lo acepta**: riesgo de mensajes duplicados que gastan el plan gratuito.

## Consecuencias

- El sitio de pruebas acepta el clic de la extensión con `?accept_synthetic=1`; sin él lo rechaza, lo que prueba la caída a manual. La prueba de punta a punta recorre los tres modos.
- Falta comprobar en ChatGPT real que acepta `button.click()` en su botón de enviar (prueba manual de TASK-021). Si no lo acepta, ChatGPT queda en modo manual con el aviso, sin intentar otra forma.
- Gemini y DeepSeek (TASK-024) necesitan `sendButton()` en sus adaptadores.
- La validación con personas (TASK-017) debe actualizar su guion: ya no se pulsa enviar en el chat por defecto.
