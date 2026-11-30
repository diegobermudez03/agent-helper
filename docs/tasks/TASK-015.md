# TASK-015: Extensión: adaptador asistido de ChatGPT

- Estado: Hecha (2026-11-30)
- Fase: F2
- Depende de: TASK-012, TASK-013, TASK-014
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Extensión MV3 que, en la pestaña de ChatGPT del usuario, inserta el prompt inicial y los resultados de herramientas en el cuadro de texto (el usuario pulsa enviar), lee la respuesta visible cuando termina, se la entrega al motor y muestra tarjetas de aprobación para los cambios (ADR-0011).

## Alcance

- Adaptador por variante de interfaz con detección de estado (lista, sin sesión, límite, respuesta en curso) y `ui_unrecognized` si no reconoce la página.
- Nunca envía mensajes por su cuenta, nunca extrae tokens ni llama al backend privado del sitio (ver la investigación de extensiones).
- Tarjeta de aprobación con el diff junto a la respuesta que pidió el cambio.
- Primero contra el sitio de TASK-014; luego prueba manual en ChatGPT real con una cuenta gratuita de Juan Diego.

## Criterios de aceptación

- [x] E2E contra el sitio de pruebas: tarea completa con lectura, parche aprobado y respuesta final; ningún mensaje se envía sin un clic.
- [x] Interfaz desconocida → `ui_unrecognized`, sin insertar nada.
- [x] Prueba manual en ChatGPT real documentada por Juan Diego.

## Evidencia

2026-11-29. Decisiones en [ADR-0014](../adr/0014-extension-en-modo-asistido.md).

- `node scripts/extension-e2e.mjs`: `extension e2e: passed` (tres corridas seguidas, sin procesos `agentd` sueltos). Usa Chrome 158 headless, con perfil, binarios, motor y proyectos en `/tmp`, y la extensión `extension/agent-helper` cargada por CDP con id fijo `hnpdfckddgpkleccllneojefccdpmefn`. Comprueba:
  - Variantes A (`chatgpt-testid`) y B (`chatgpt-turns`): agregar la carpeta y escribir la tarea en el panel. Cada uno de los tres mensajes queda en el cuadro y, tras 1,5 s, el sitio no registró ningún envío. El clic real lo envía.
  - El 1.º mensaje trae el contrato y la tarea, el 2.º el resultado de `read_file` y el 3.º el del parche.
  - Tarjeta de aprobación con el diff (`+hola`), colocada después de la respuesta que pidió el parche. Un `.click()` de script no aprueba y nada se escribe antes del clic real. Después, `notes.txt` = `hola\n`.
  - El panel muestra la respuesta final y el estado `completed`. El registro del sitio tiene 3 envíos, todos `click`.
  - Recargar la pestaña antes de enviar: la ejecución sigue y el panel ofrece reinsertar.
  - Con texto del usuario en el cuadro, no lo reemplaza (`composer_busy`) y el texto queda intacto.
  - `/x/` → `ui_unrecognized` y el botón de empezar desactivado. Con una ejecución esperando texto y la pestaña en `/x/`: `waiting_page`, nada insertado. Cancelar desde el panel → `cancelled`.
  - `?state=logged_out` y `?state=limit` se reconocen y no dejan empezar. Fuera de los clics del usuario no hubo ningún envío.
- 2026-11-30, prueba manual en chatgpt.com (Juan Diego, cuenta gratuita, carpeta `~/agent-helper-prueba` con un README), tras ajustar la variante a los diagnósticos (ver Notas). Tarea: "Lee README.md y crea notes.txt con un resumen de una línea".
  - El panel mostró "Chat listo" y cada mensaje apareció en el cuadro; Juan Diego los envió.
  - La tarjeta mostró el cambio con el botón de aprobar. Al aprobar, el resultado quedó en el cuadro para enviarlo.
  - La tarea terminó con "Creé notes.txt con un resumen de una línea de README.md.", y `notes.txt` quedó escrito en la carpeta con una línea de resumen.
  - Los mensajes en el cuadro se veían bien.
  - Defecto visto: el panel final mostraba "undefined" (una ejecución sin `reason`). Corregido en `panel.js`; la prueba E2E ahora comprueba que el panel no muestre "undefined" ni "null" (falla sin la corrección, pasa con ella).
- `node scripts/extension-e2e.mjs` con las variantes A, B y C: `extension e2e: passed`. `node scripts/testsite-e2e.mjs`: `testsite e2e: passed`.
- Sin regresiones: `node scripts/host-e2e.mjs` → `host e2e: passed`. El motor no cambió.

## Notas

- 2026-11-29, primera prueba manual (Juan Diego): la extensión cargó y conectó con el motor, pero el panel mostró "No reconozco esta página" (`ui_unrecognized`). Ninguna variante coincide con la interfaz actual de chatgpt.com, y no se escribió nada, como se esperaba. Se añadió el botón "Copiar diagnóstico de la página": copia la forma de la página (etiquetas, ids, clases, `data-testid`, roles, etiquetas de los controles) sin texto de mensajes ni de la barra lateral. Con ese JSON se ajusta la variante `chatgpt-testid` o se añade una nueva. La prueba E2E comprueba que el diagnóstico no lleva texto de la conversación.
- 2026-11-30, diagnósticos en chatgpt.com (Juan Diego). La interfaz cambió respecto a lo que imitaba la variante A:
  - El cuadro es `form[data-composer-placement] div.ProseMirror[contenteditable][role=textbox][data-composer-markdown]`, sin `#prompt-textarea`.
  - Hay un segundo cuadro oculto, el del chat flotante.
  - Ya no existen `data-message-author-role` ni `data-turn`. Cada pregunta y su respuesta van en `div[data-turn-key]` dentro de `div[data-virtualized-turn]` (turnos que se desmontan fuera de pantalla). El usuario es `[data-chatgpt-search-message-ids].group/user-message` y la respuesta `[data-chatgpt-assistant-response]`.
  - El estado del turno está en `[data-talvt-turn-state=complete]`. El botón de parar es `button[aria-label=Stop]` y el código crudo va en `data-chatgpt-copy-code`.
  - El primer mensaje sí llegó a ChatGPT y la respuesta fue el bloque `tool_calls` esperado. Lo que no funcionaba era detectar el envío y la respuesta.

  Cambios:
  - La variante `chatgpt-testid` reconoce esa estructura y usa el cuadro visible.
  - Los mensajes se identifican por id y no por conteo, y la respuesta es el mensaje del asistente que sigue al último del usuario.
  - El código se lee de `data-chatgpt-copy-code`.
  - El panel pasa arriba a la derecha: abajo tapaba el botón de enviar cuando el cuadro crece.
  - El diagnóstico copia solo valores de atributos con forma de id. Antes copió los primeros 40 caracteres de `data-chatgpt-copy-code`.
  - El sitio de pruebas tiene la variante C, que imita esta estructura, y la prueba E2E la recorre: 86 comprobaciones.
- Visto en la variante C: `execCommand('insertText')` en un contenteditable convierte cada salto de línea en un párrafo, y el texto enviado lleva líneas en blanco de más. No cambia el contenido. Revisar cómo queda en ChatGPT real.
- Prueba manual en ChatGPT real (pendiente, Juan Diego), con una carpeta de prueba y nunca una con datos reales:
  1. `scripts/register-host.sh` (sin argumentos autoriza esta extensión y la de prueba; usa el motor y la base por defecto).
  2. En `chrome://extensions`, activar el modo de desarrollador, "Cargar descomprimida" y elegir `extension/agent-helper`. El id debe ser `hnpdfckddgpkleccllneojefccdpmefn`. Si Chrome pide acceso a Documentos, aceptarlo.
  3. Crear una carpeta de prueba (p. ej. `~/agent-helper-prueba` con un `README.md`) y abrir chatgpt.com con la cuenta gratuita. Abajo a la derecha aparece el panel "Agent Helper" con la insignia "Chat listo".
  4. Pegar la ruta de la carpeta, pulsar Agregar, escribir una tarea ("Lee README.md y crea notes.txt con un resumen de una línea") y pulsar "Preparar el primer mensaje".
  5. En cada mensaje que aparezca en el cuadro, revisar y pulsar enviar. Aprobar o rechazar la tarjeta del cambio.
  6. Anotar: si la insignia dijo "Chat listo"; si el texto apareció completo en el cuadro (ChatGPT usa un editor ProseMirror, distinto del sitio de pruebas); si la respuesta se entregó sola al terminar; dónde apareció la tarjeta; el texto final; y cualquier mensaje de error del panel. Si algo falla: captura de pantalla y el texto del panel. Con la consola de la página abierta (Cmd+Opt+J), los avisos llevan el prefijo `agent-helper`.
- Los `matches` del manifiesto incluyen `http://127.0.0.1/{a,b,x}/*` para el sitio de pruebas (`node testsite/server.mjs`). Hay que quitarlos al empaquetar para la tienda (F3).
- Para TASK-016: el panel actual vive dentro de la página (`content/panel.js`). El panel lateral (`chrome.sidePanel`) puede reutilizar `rpc` del service worker y el estado por pestaña (`tab:get`).
