# ADR-0043: Solo chats: el proyecto deja de ser un concepto del producto

- Fecha: 2026-12-06
- Estado: Aceptada (decisión de Juan Diego; el diseño de detalle es de Claude). Reemplaza el proyecto como unidad de ADR-0016 y ADR-0018 ("Proyecto ≠ directorio"), cambia ADR-0039 decisión 3 (carpeta elegida al crear el proyecto) y el alcance de TASK-061. ADR-0023 y ADR-0026 (varias conversaciones por chat, memoria) siguen, ahora por chat.

## Contexto

El producto es para gente común con una cuenta gratuita de chat, no para quien ya usa IA avanzada. Hoy, antes de escribir, hay que crear un proyecto con nombre y carpeta, elegirlo en el panel y entender que memoria, modo de permisos, adjuntos, reglas y exportación son "del proyecto". Es un concepto más que aprender antes de la primera tarea.

Claude Code no tiene proyectos: tiene chats con su contexto, y si alguien quiere organizar su trabajo como proyecto se lo pide a la IA (crear una carpeta, mantener notas). Juan Diego quiere lo mismo: abrir un chat y hablar; la complejidad la añade el usuario si quiere.

Lo que ya existe y se conserva: un chat del motor ya se extiende por varias conversaciones reales del sitio (ADR-0023), cada mensaje del motor lleva la marca `[agent-helper:3 run=… step=…]` y una pestaña que muestra una conversación con marcas adopta su chat entero (`followConversation`). Lo que sobra es el proyecto alrededor.

## Decisión

**El chat es la única unidad.** El motor guarda chats; el panel no muestra proyectos en ninguna parte.

- **Un chat nace al escribir el primer mensaje** en una conversación sin marcas. No hay formulario previo.
- **Nombre**: lo propone la IA en su primera respuesta, con un bloque opcional `@title` (máx. 60 caracteres, en el idioma del usuario). Si no lo trae, el nombre son las primeras palabras del primer mensaje. El usuario puede renombrarlo.
- **Marca en cada mensaje**: la de hoy (lleva la ejecución, y la ejecución su chat). Una conversación real con marcas de un chat carga el chat completo: todos sus ciclos de todas sus conversaciones. Sin cambios en el protocolo.
- **Lo que era del proyecto pasa al chat**: memoria por secciones (ADR-0026), carpeta de trabajo, adjuntos, reglas "siempre" (que pasan a ser "siempre en este chat"), historial de tareas anteriores (las del mismo chat) y exportar/importar (un chat).
- **Lo que pasa a ser global** (ajuste del usuario, no de cada chat): el modo de permisos por defecto y los modos de envío por sitio (ya lo son). Un chat puede cambiar su modo de permisos desde el panel; por defecto hereda el global.
- **Carpeta de trabajo**: cada chat nuevo trabaja en su propia carpeta, `~/Agent Helper/<nombre del chat>`, que el motor crea al primer uso (un sitio conocido para lo que produce la IA, como "outputs"). La IA no ve el resto de la carpeta personal salvo que el usuario se lo dé: "Dar acceso a una carpeta…" en el panel (diálogo del sistema, como hoy) o adjuntando archivos. Así se mantiene ADR-0039 decisión 3 (nunca toda la carpeta personal sin que el usuario lo decida) sin pedir nada antes de empezar. El mapa de la carpeta (TASK-052) solo va si la carpeta tiene archivos.
- **Lista de chats** en el panel ("Chats recientes"): nombre, sitio y fecha; abrir uno lleva a su última conversación real (o abre una nueva del sitio con el traspaso, si esa ya no existe). *Nota de implementación (TASK-070, 2026-12-06):* el motor no sabe direcciones de conversaciones; la extensión recuerda la última con marcas de cada chat (`chatUrls` en `chrome.storage.local`). Sin ella, el chat se abre en una conversación nueva del sitio y el siguiente mensaje lleva las instrucciones, la memoria y el resumen de sus tareas (`with_summary`). Para dar carpeta o modo antes del primer mensaje, el panel crea el chat sin nombre (`chats.create` sin `title`: "Chat nuevo" hasta el primer mensaje, que le pone nombre y carpeta propia).
- **Datos existentes**: una migración copia a cada chat la carpeta, la memoria y el modo de su proyecto. Si un proyecto tenía varios chats, cada uno se queda con una copia de la memoria. `runs.project_id` y la tabla `projects` quedan sin uso y se borran en una migración posterior, cuando nada los lea. *Nota de implementación (TASK-068, 2026-12-06):* `runs.project_id` y `chats.project_id` se quitaron ya en la migración 0018, porque la clave foránea compuesta obligaba a reconstruir `runs` de todos modos; solo la tabla `projects` queda para después. El chat recuerda además su carpeta propia (`own_workdir`) para volver a ella tras darle otra.
- **API**: los métodos `projects.*` se sustituyen por `chats.*` (`chats.list`, `chats.get`, `chats.update`, `chats.set_memory`, `chats.attachments`, `chats.export`…) y `runs.start` deja de pedir `project_id`. Motor y extensión cambian juntos (`ipc.ProtocolVersion` 4): un motor y una extensión de versiones distintas se rechazan con `protocol_mismatch`, como ya pasa.

## Alternativas

- **Mantener proyectos ocultos, uno por chat**: menos cambio en el motor, pero deja un concepto vivo en la API, las pruebas y el archivo exportado que nadie ve, y cada función nueva tendría que decidir si es "del proyecto" o "del chat".
- **Carpeta personal por defecto** (como antes de ADR-0039): es lo más parecido a Claude Code, pero la beta mostró a las IA recorriendo y enviando repositorios ajenos; para gente común, una carpeta propia por chat es más segura y deja claro dónde quedan los archivos.
- **Pedir la carpeta al crear el chat**: es la pregunta que se quiere quitar antes de la primera tarea.
- **Que la IA elija la carpeta**: la IA no debe poder ampliar su propio acceso; dar acceso sigue siendo un gesto del usuario en el panel.

## Consecuencias

- Cambio grande en motor, extensión y pruebas E2E: se divide en TASK-068 (motor), TASK-069 (nombre por la IA) y TASK-070 (extensión y panel). TASK-061 pierde la parte de "crear proyecto" y se queda con el primer uso guiado.
- Se pierde la memoria compartida entre chats de un mismo proyecto. Si un usuario la quiere, se la pide a la IA (un archivo de notas en una carpeta), como en Claude Code.
- El archivo exportado cambia de forma (`projfile.Version` sube; se siguen leyendo los anteriores, cada proyecto importado da sus chats).
- `@title` cuesta unos bytes en el primer mensaje: se mide con `TestFirstMessageSize`.
