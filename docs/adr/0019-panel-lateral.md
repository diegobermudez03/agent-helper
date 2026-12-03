# ADR-0019: Panel lateral como vista, controlador en la página y reconstrucción por marcas

- Fecha: 2026-12-01
- Estado: Aceptada (TASK-020). Detalla la parte "Experiencia" de ADR-0016 y reemplaza el panel flotante de ADR-0014 y ADR-0015.

## Contexto

ADR-0016 hace del panel lateral de Chrome (`chrome.sidePanel`) el chat del producto: el usuario escribe ahí, ve los pasos plegados, aprueba los cambios y recibe la respuesta final. Hasta TASK-019 toda la interfaz vivía en un panel flotante dentro de la página del proveedor (`content/panel.js`), junto al controlador que escribe en el cuadro del chat y lee las respuestas. Falta decidir dónde corre el controlador, cómo se habla con el panel y cómo se vuelve a mostrar un chat al recargar o al abrir la misma conversación en otra pestaña.

## Decisión

### Controlador en la página, panel como vista

- **El controlador sigue en el script de contenido** (`content/content.js`): inspecciona la página, escribe el texto pendiente, detecta el envío del usuario y la respuesta, y llama al motor. Así sigue funcionando con el panel cerrado (el usuario puede trabajar mirando el chat del proveedor) y sobrevive a recargas, como antes.
- **El panel (`sidepanel/panel.html?tab=<id>`) es la vista.** Abre un puerto `ah-panel` con `chrome.tabs.connect(tabId)` y recibe `{type: 'view'}` con todo lo que muestra (proyecto, carpeta, memoria, ciclos del chat con sus acciones, fase actual, si se puede enviar); manda órdenes `{type: 'cmd', id, name, …}` y recibe `{type: 'ack', id, error}`. La vista se envía solo si cambió.
  - Por qué no el controlador en el panel: el panel solo existe mientras está abierto; cerrarlo detendría la tarea a mitad de un paso.
  - Por qué no el controlador en el service worker: Chrome lo duerme y no puede leer la página sin pasar por el script de contenido igualmente.
- El script de contenido solo acepta puertos de la propia extensión cuya URL es la del panel. El panel puede pedir al motor (por el service worker) solo los métodos de lectura del historial, además de los de la lista `ALLOWED`; las órdenes que cambian el estado de la pestaña pasan por el script de contenido, que serializa órdenes y ciclo con un candado.
- **Un panel por pestaña del proveedor**: el script de contenido saluda al service worker (`hello`) y este activa `sidePanel.setOptions({tabId, path: 'sidepanel/panel.html?tab=<id>'})`. El ícono de la extensión abre el panel (`openPanelOnActionClick`). En otras pestañas, el panel genérico pide abrir una conversación.
- **En la página queda un indicador mínimo** (`content/indicator.js`): una etiqueta con la fase actual y sin controles. Nada en la página puede aprobar ni empezar una tarea. Los botones del panel exigen gestos reales (`isTrusted`).

### Chat del panel

- Un **ciclo** (ejecución) se muestra como el mensaje del usuario, el procesamiento plegable (pasos agrupados por `Action.Step`, una línea por acción) y la respuesta final como mensaje. Mientras el ciclo está en curso, el procesamiento se ve abierto y las aprobaciones (diff con aprobar y rechazar) van debajo. Al terminar se pliega, salvo que el usuario lo haya abierto.
- Al terminar un ciclo, la pestaña lo suelta: el siguiente mensaje abre otro ciclo en el mismo chat del motor (recordatorio corto del protocolo si la conversación ya tiene marcas).
- **Memoria**: el panel muestra la memoria del proyecto (solo lectura por ahora) y, si un ciclo dejó `memory_proposal` distinta de la memoria actual, una tarjeta para aceptarla (`projects.set_memory` con la revisión actual) o descartarla (se recuerda por pestaña).
- **Proyecto y carpeta**: se elige o crea el proyecto por nombre (`projects.create`); trabaja en la carpeta personal hasta que el usuario elige otra con el diálogo del sistema o escribiendo la ruta (`projects.update`). Mientras hay un ciclo en curso no se cambia de proyecto.

### Reconstrucción

- La pestaña recuerda en `chrome.storage.session` su chat, su proyecto, su ejecución en curso y la **conversación del sitio** que muestra (`conversationKey`: la ruta en ChatGPT; ruta y `?conv=` en el sitio de pruebas).
- Si la pestaña muestra otra conversación (pestaña nueva, navegación, la misma conversación en otra pestaña) y no hay ciclo en curso, se busca la **última marca** `[agent-helper:2 run=… step=…]` de los mensajes del usuario: con `runs.get` se adopta su chat y su proyecto, y el panel muestra los ciclos de ese chat (`runs.list`). Si ese ciclo no terminó y el último mensaje del usuario es su texto pendiente, se da por enviado y se espera la respuesta.
- Sin marcas (o con marcas que este motor no conoce), la conversación es un chat nuevo del mismo proyecto. Si las marcas aparecen después (ChatGPT cambia la URL antes de dibujar los mensajes), se adoptan igual, salvo que el usuario haya elegido otro proyecto en esa pestaña.

## Alternativas

- **Mantener el panel flotante**: tapa parte del chat del proveedor y no funciona como chat paralelo (ADR-0016).
- **Reconstruir leyendo los mensajes de la página**: depende de que el sitio tenga montados los mensajes viejos (ChatGPT los desmonta) y obliga a interpretar texto ajeno. El motor ya tiene los ciclos; la página solo aporta la marca que identifica el chat.

## Consecuencias

- La prueba de punta a punta abre el panel como pestaña (`panel.html?tab=<id>`): Chrome headless no muestra paneles laterales y `chrome.sidePanel.open` exige un gesto en la barra del navegador. Que el panel quede activado para la pestaña se comprueba con `sidePanel.getOptions`. La apertura con el ícono se revisa a mano.
- El kit de validación incluye `sidepanel/`; `LEEME.txt` explica el ícono.
- TASK-021 (modos de envío) añade al panel la aprobación de cada mensaje y el envío por la extensión sobre esta misma vista y estas órdenes.

## Nota (2026-12-02): respuesta final con formato

La respuesta final se muestra con formato Markdown (`sidepanel/markdown.js`: títulos, listas, tablas, código, citas, negrita, cursiva y enlaces). El texto viene del chat del proveedor, así que el renderizador arma todo con nodos del DOM y texto, nunca con `innerHTML`; los enlaces solo pueden ser http, https o mailto y se abren en otra pestaña. No se usa una biblioteca externa: MV3 no permite cargar código remoto, y un renderizador propio y pequeño es más fácil de revisar. Extensión 0.10.0.

