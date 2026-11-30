# ADR-0014: Extensión de Chrome en modo asistido

- Fecha: 2026-11-29
- Estado: Aceptada (TASK-015)

## Contexto

ADR-0011 pone el trabajo en el chat del proveedor: la extensión prepara cada mensaje y el usuario pulsa enviar. ADR-0012 dejó el motor esperando en `awaiting_reply` con el texto pendiente, y ADR-0013 el puente por Native Messaging. Faltaba decidir cómo la extensión reconoce la página, cuándo escribe, cómo sabe que el usuario envió y qué respuesta entregar, y dónde aprueba el usuario los cambios.

## Decisión

- **Estructura** (`extension/agent-helper`, MV3, sin compilación):
  - El service worker abre el puerto nativo, saluda (`hello`) y reenvía los métodos de `engine/api` que piden los scripts de contenido (lista permitida). Reintenta una vez solo las consultas idempotentes tras `engine_unavailable`.
  - Guarda el estado de cada pestaña en `chrome.storage.session`: ejecución, chat, proyecto, paso insertado, conteo de mensajes al insertar, paso entregado. Así sobrevive a recargas de la página y a que Chrome duerma el service worker.
  - Id fijo `hnpdfckddgpkleccllneojefccdpmefn` (campo `key`, solo la clave pública). `register-host.sh` lo autoriza por defecto.
- **Adaptadores por sitio y variante** (`content/adapters.js`). Cada variante sabe reconocerse y leer la página con sus propios selectores: cuadro de texto, mensajes por rol, respuesta en curso, sin sesión, límite y error.
  - Si ninguna variante se reconoce, la página es `ui_unrecognized` y la extensión no escribe nada, aunque haya una ejecución esperando texto.
  - ChatGPT tiene dos variantes. `chatgpt-testid` es la interfaz actual (`#prompt-textarea`, `data-testid`, `data-message-author-role`) y la imita la variante A del sitio de pruebas. `chatgpt-turns` es una maquetación alternativa, la variante B.
- **Escribir sin enviar.** La extensión escribe con `execCommand('insertText')`, el mismo camino que pegar, y si el editor no lo acepta, con un evento `paste`. Nunca pulsa enviar ni simula Enter. Si el cuadro ya tiene texto del usuario, no lo reemplaza: el panel ofrece "Insertar el mensaje". Si el texto desaparece (recarga, borrado), ofrece volver a escribirlo.
- **Saber que el usuario envió y qué entregar.** Al escribir se guarda el id del último mensaje del usuario (`keyOf` del adaptador; la posición si la variante no tiene ids). chatgpt.com desmonta los turnos que quedan fuera de la pantalla, así que contar mensajes no sirve.
  - Un último mensaje del usuario con otro id indica que el usuario envió.
  - La respuesta es el último mensaje del asistente que sigue a ese mensaje cuando la página ya no está respondiendo y el texto no cambió entre dos consultas (~0,6 s). Se entrega con `runs.reply {step}`, y `wrong_state` se toma como "ya entregada".
  - Los bloques de código renderizados vuelven a su cerca ```json, para que el formato de la página no altere el JSON.
- **Aprobaciones en el chat.** La tarjeta con el diff va justo después del mensaje del asistente que pidió el cambio, en shadow DOM. Se vuelve a colocar si el sitio la quita al redibujar. El panel flotante (arriba a la derecha: abajo tapaba el botón de enviar) muestra el estado y los botones generales (empezar, insertar, cancelar, reintentar, nueva tarea).
- **Solo clics reales.** Los botones de la extensión ignoran eventos con `isTrusted` falso. Un script de la página puede leer el panel (shadow DOM abierto, útil para las pruebas), pero no puede aprobar un cambio ni empezar una tarea.
- **Diagnóstico de la página.** Un botón del panel copia la forma de la página: etiquetas, clases, roles y atributos, y la cadena de contenedores de cada mensaje. Solo incluye valores de atributos con forma de id, sin texto de mensajes ni de la barra lateral. Sirve para ajustar una variante cuando el sitio cambia, sin pedirle al usuario el HTML de su conversación.
- **Elegir carpeta, de momento por ruta.** Mientras llega el diálogo del sistema (TASK-016), el panel acepta una ruta absoluta y lista los proyectos existentes. *Actualización 2026-11-30: el diálogo lo abre el host y la ruta escrita queda como alternativa (ADR-0015).*
- **Pruebas.** `scripts/extension-e2e.mjs` carga la extensión en Chrome real headless (CDP, `Extensions.loadUnpacked`). La prueba hace de usuario con clics reales contra `testsite/` y comprueba en el registro del sitio que cada envío vino de un clic. Los `matches` incluyen `http://127.0.0.1/{a,b,x}/*` solo para el sitio de pruebas; se quitan al empaquetar para la tienda (F3).

## Alternativas

- **Detectar el envío escuchando el clic en el botón de enviar o la tecla Enter**: más inmediato, pero depende de más selectores y no cubre otras formas de enviar. Contar mensajes solo usa lo que el adaptador ya lee.
- **Aprobar solo en el panel lateral**: más simple de colocar, pero separa el cambio de la respuesta que lo pidió. El historial irá al panel lateral (TASK-016).
- **Shadow DOM cerrado**: oculta el panel también a las pruebas. La protección que importa (no actuar por el usuario) ya la da `isTrusted`.
- **Playwright**: su Chromium sí carga extensiones con `--load-extension`, pero sería otra descarga y otro navegador distinto al del usuario. Se mantiene el patrón por CDP de ADR-0013.

## Consecuencias y riesgos

- Los selectores de chatgpt.com cambian sin aviso. Cuando la página deja de reconocerse, la extensión lo dice y no escribe, en vez de escribir en el lugar equivocado. Cada cambio de interfaz pide actualizar o añadir una variante.
- La detección de límite y de error en ChatGPT real es aproximada: no hay forma de reproducirla en pruebas. La prueba manual de Juan Diego la revisa.
- Una conversación que el sitio vuelve a dibujar con otro número de mensajes (p. ej. al recargar con la respuesta ya llegada) puede requerir reinsertar o esperar. No pierde texto del motor, que sigue en la base.
