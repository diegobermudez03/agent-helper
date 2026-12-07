# Auditoría: beta del protocolo y producto completo

Fecha: 2026-12-05. Autor: Claude, en papel de consultor externo (no da por buenas las decisiones anteriores, tampoco las de Juan Diego).

Fuentes: las cuatro pruebas de la beta (el archivo de transcripciones queda fuera del repositorio, ver "Sobre la prueba"), el código del motor y de la extensión en `dd972f1`, capturas del panel tomadas con `E2E_SHOTS`, y las guías de diseño que pasó Juan Diego (impeccable.style y los repositorios "anti-slop"). El plan que sale de aquí está en [ROADMAP.md](../ROADMAP.md) (fases F3-P y F3-X) y en las fichas TASK-048 a TASK-066; las decisiones, en [ADR-0039](../adr/0039-replanificacion-tras-la-beta.md).

> **Nota del 2026-12-07.** El texto de esta auditoría se conserva tal como se escribió. Juan Diego cambió después la estrategia comercial y de distribución, y esas decisiones mandan sobre lo que aquí se recomienda: [ADR-0045](../adr/0045-proyecto-personal-pago-unico-con-polar.md) (proyecto personal, pago único "paga lo que quieras" desde USD 3,99 con Polar, sin backend) descarta la recomendación de precio de D5 (USD 19–29 con un año de actualizaciones) y la conclusión 8; [ADR-0047](../adr/0047-distribucion-gratuita.md) (Chrome Web Store, GitHub Releases, instaladores sin firma comercial) descarta la recomendación de D6 (Apple Developer y firma) y el "instalador firmado" de la sección de distribución. Siguen vigentes los hallazgos del protocolo, el producto y la interfaz, y la recomendación de abrir pronto la cuenta de la tienda.

## Conclusiones

1. **El protocolo funciona en los planes de pago y falla en ChatGPT gratis**, que es el caso que el producto pone en el centro. ChatGPT empresarial hizo un cambio de código de punta a punta y un encargo de oficina completo; los dos Gemini completaron la evaluación; ChatGPT gratis abrió siete conversaciones para una sola pregunta, no terminó y acabó diciendo que ya no tenía herramientas.
2. **La causa más probable del fallo es de diseño, no del modelo**: las instrucciones y la lista de herramientas se envían una sola vez por conversación. Cuando el chat deja de recordar el principio (o cambia a un modelo menor), la IA sigue recibiendo resultados pero ya no sabe qué herramientas existen. Hoy no hay forma de confirmarlo porque el motor no mide nada por tarea: lo primero es medir.
3. **El formato de respuesta cuesta mensajes.** Exigir que todo vaya en un objeto JSON, incluida una respuesta final larga con Markdown, produjo errores en tres pasos seguidos de una prueba y en otra. Cada error gasta un mensaje del cupo, que es el recurso escaso.
4. **La experiencia por defecto no es la de un agente.** Con los valores de fábrica, una tarea de diez pasos pide diez clics de "Enviar al chat" más un clic por cada cambio o comando. Tres de las cuatro IA pidieron aprobar por lote o por intención.
5. **El panel funciona pero está organizado al revés**: la conversación, que es el producto, ocupa un tercio de la altura; el resto son la cabecera del proyecto y un pie con ajustes, avisos y ayuda. No tiene estética de plantilla generada (no hay degradados ni brillos), pero tampoco identidad ni jerarquía.
6. **La promesa "asistente de oficina" depende de conectores que hoy no están**: correo, Drive, calendario, Canva, mensajería. El catálogo tiene cinco entradas y ninguna es de esas. Además la IA no puede proponer un conector: dos pruebas respondieron cosas opuestas a "conéctate con Canva", y una inventó un archivo de configuración que no existe.
7. **La distribución es el mayor riesgo que no está en el plan**: instalar exige Terminal y el modo de desarrollador de Chrome. Para el público que describe el brief (profesor, oficina) eso es un muro antes de ver el producto. La Chrome Web Store no aparece en ninguna fase.
8. **El precio previsto (pago único de USD 3 a 4,99) no cubre un producto cuyos adaptadores se rompen cada vez que ChatGPT o Gemini cambian su página.** Es una decisión de Juan Diego; la recomendación está al final.

## Sobre la prueba

La misma pregunta abierta ("prueba todo y dame feedback") en cuatro combinaciones:

| Prueba | Resultado | Lo más útil que dejó |
|---|---|---|
| Gemini empresarial, razonamiento bajo | Completó. Errores de JSON en los pasos 7, 8 y 9. | Formato de salida; rangos en `read_files`; procesos en segundo plano; parche de varios archivos; recursos de MCP. |
| Gemini personal gratis | Completó, con más análisis que uso real. | Carpeta personal como raíz; fatiga de aprobación; no hay forma de añadir un conector; buscar archivos por nombre. |
| ChatGPT empresarial, razonamiento alto | Completó, con trabajo real: cambio de código con pruebas, HTTP, documentos, MCP, cambio de conversación. | Estado de ejecución ambiguo (carpeta de la terminal, `status: ok` con código de salida 1); aprobar por intención; estado estructurado del trabajo. |
| ChatGPT personal gratis | **No completó.** Siete conversaciones, dos objetos JSON en una respuesta, y al final "no tengo disponibles las herramientas". | El fallo en sí. |

Tres límites de la prueba que conviene corregir antes de repetirla:

- **Una pregunta abierta es el peor caso** (decenas de mensajes) y no se parece a una tarea de usuario. No sirve para comparar antes y después.
- **Nada quedó medido.** No se sabe cuántos mensajes, errores de formato ni cambios de conversación tuvo cada prueba; solo lo que la IA contó de sí misma. TASK-025 (medir en ChatGPT gratis) lleva pendiente desde el protocolo v2 y esta beta confirma que era la tarea que no se podía saltar.
- **La raíz fue la carpeta personal de un equipo de trabajo**, así que las IA leyeron repositorios del empleador y los mandaron a cuentas personales de Gemini y ChatGPT. Es el efecto esperado del valor por defecto (carpeta personal) y por sí solo justifica cambiarlo. El archivo de transcripciones cita ese código: queda en `.gitignore` porque el repositorio es público.

## Hallazgos de la beta, contrastados con el código

Cada hallazgo dice qué se vio, dónde está la causa y qué tarea lo cambia. Prioridad: P0 impide terminar tareas; P1 gasta mensajes o clics en cada tarea; P2 amplía capacidades.

### P0-1. La IA pierde las instrucciones a mitad de camino

- Visto: ChatGPT gratis, tras varias conversaciones, responde en prosa que "sigue recibiendo el texto del protocolo pero no tiene acceso a su catálogo de herramientas".
- Causa: `WebSystemPromptEnv` (reglas y herramientas) va en el primer mensaje de cada conversación del proveedor. Los ciclos siguientes en la misma conversación reciben solo `WebCycleReminder`, una línea sin herramientas (`run/prompt.go`, `runner.go: request`). Dentro de un ciclo largo no se repite nada. El tope de conversación de ChatGPT gratis (64 KB en `service/providers.go`) es una estimación que el propio código marca como "ninguno está medido"; si el contexto real es menor, las instrucciones salen de la ventana mucho antes del traspaso. El plan gratuito además pasa a un modelo menor tras unos 10 mensajes, que sigue peor un contrato que ya no ve.
- Agravante: con 64 KB por conversación y mensajes de hasta 24 KB, una conversación dura tres o cuatro intercambios. Cada traspaso cuesta un mensaje extra (las notas) y vuelve a enviar las instrucciones completas. En un plan de 10 mensajes cada 5 horas, una parte grande del cupo se va en sostener el protocolo.
- Cambio: una tarjeta corta del protocolo (formato y nombres de herramientas) en **cada** mensaje del motor; catálogo completo al abrir conversación y cuando el motor detecta que la IA dejó de seguirlo (respuesta en prosa, herramienta inexistente); topes de conversación y de lectura por sitio y plan fijados con mediciones; presupuesto de mensajes dicho a la IA. TASK-048 (medir) y TASK-050.

### P0-2. JSON estricto para todo

- Visto: errores de análisis en tres pasos seguidos (Gemini empresarial) al cerrar con una respuesta larga; "la respuesta anterior incluía dos objetos JSON" (ChatGPT gratis).
- Causa: `{"type":"final","text":"…"}` obliga a escapar comillas, saltos de línea y bloques de código de hasta 32 000 caracteres; `apply_patch` hace lo mismo con el contenido de un archivo entero. `ExtractJSON` rechaza dos objetos aunque los dos sean llamadas válidas. Cada rechazo es un mensaje de corrección (`ContractError.Feedback`), y a la tercera la tarea se pausa.
- Cambio (protocolo v3): JSON solo para argumentos cortos. La respuesta final va como texto libre en un bloque delimitado, la memoria en otro, y el contenido largo de un archivo o de un parche en bloques con nombre que el JSON referencia. El lector acepta varios objetos `tool_calls` y los une, y repara lo reparable sin gastar un mensaje. TASK-049.
- Nota de diseño: el script de contenido lee la respuesta del DOM ya convertido de Markdown, por eso hoy se exige una cerca de código. El texto libre tiene que ir dentro de una cerca que admita cercas anidadas (por ejemplo `~~~~`), no como prosa suelta.

### P1-3. Estado de ejecución ambiguo

- Visto: un comando buscó `fixture/fixture`; `status: ok` con código de salida 1 y con tiempo agotado; el identificador para leer una salida recortada llega dentro del texto recortado.
- Causa: las herramientas de archivos resuelven desde la raíz del proyecto y `run_command` desde donde terminó el comando anterior (así lo dice su descripción). `ToolResult.Status` describe la llamada, no el proceso. Hay dos herramientas para lo mismo (`read_output`, `read_command_output`) y otras dos para leer (`read_file` con rangos, `read_files` sin ellos).
- Cambio: cada comando arranca en la carpeta del proyecto salvo que pida `cwd`; el resultado trae `exit_code`, `timed_out`, `duration_ms`, `cwd` y `output_id` como campos; una sola herramienta de lectura con rangos por archivo y una sola para leer más de un resultado. Rechazo del usuario con motivo opcional, que llega a la IA como dirección. TASK-051.

### P1-4. Aprobar acción por acción

- Visto: pedido por tres de cuatro pruebas. Un cambio de nombre en ocho archivos son ocho llamadas y ocho tarjetas.
- Causa: `apply_patch` toma un archivo; `awaitOrApprove` decide por acción; los tres modos de permisos son todo o nada por clase de herramienta.
- Cambio: parche de varios archivos con una sola revisión y verificación de todas las versiones antes de escribir; "Aprobar todo" para las acciones de un paso; reglas de confianza acotadas ("este comando, en esta carpeta, hasta que termine la tarea" o "siempre en este proyecto"). La guarda de contenido externo (ADR-0029) sigue por encima de cualquier regla. TASK-053.

### P1-5. Carpetas grandes

- Visto: `list_dir` con profundidad 3 topa en 500 entradas desde la carpeta personal; piden ignorar `dist`, `.next`, `.venv`, `coverage`; buscar archivos por nombre; un mapa del proyecto; leer las reglas del repositorio.
- Causa: `skipDirs` solo trae `.git` y `node_modules`; no hay búsqueda por nombre fuera de `list_dir` con `glob` (profundidad máxima 6); el primer mensaje no dice nada de la carpeta.
- Cambio: lista de ignorados más amplia y respeto de `.gitignore`; `find_files`; un mapa corto de la carpeta en el primer mensaje (árbol resumido, tipo de proyecto, archivos de reglas como `AGENTS.md` o `CLAUDE.md` si existen). TASK-052.
- No recomendado ahora: índice de símbolos o referencias cruzadas. Es específico de cada lenguaje (lo que ADR-0021 descarta con razón) y `search_files` más la terminal lo cubren. Se revisa si las mediciones muestran que la exploración domina el gasto de mensajes.

### P1-6. Procesos en segundo plano

- Visto: `run_command` bloquea; para probar un servidor local hubo que lanzarlo a mano y preparar su cierre.
- Cambio: `run_command` con `background`, lectura de su salida y parada por identificador; el panel los muestra con "Detener" y mueren al terminar la tarea. TASK-054.

### P1-7. Conectores: la IA no puede añadir ninguno

- Visto: a "conéctate con Canva", una IA dijo que editaría un archivo de configuración (no existe) y otra que no podía. Ninguna supo que el usuario los añade en el panel. Faltan recursos de MCP, el progreso de operaciones largas y las imágenes (llegan como descripción).
- Causa: el protocolo solo tiene `mcp_list` y `mcp_call`; las instrucciones no dicen cómo se añade un conector.
- Cambio: la IA propone un conector (del catálogo, del registro oficial o por URL) y el panel muestra una tarjeta para aprobar, iniciar sesión y seguir en el mismo ciclo (TASK-055). Recursos, imágenes y binarios guardados como archivos, y progreso (TASK-056). Catálogo con lo que pide el trabajo de oficina (TASK-057). Proponer un conector es una acción con guarda: una página web no debe poder hacer que la IA instale uno.

### P2-8. Memoria y traspaso

- Visto: al cambiar de conversación se pierde el contenido leído; reescribir toda la memoria en cada cierre gasta y puede borrar decisiones; piden un estado estructurado que no dependa del resumen de la IA.
- Causa: las instrucciones piden la memoria completa "en menos de unos 3000 caracteres" (el tope real es 16 KB); la lista de lo hecho en el traspaso no trae el `action_id`, así que la IA repite la llamada en vez de releer el resultado guardado.
- Cambio: memoria por secciones que se actualizan por separado; `action_id` en la lista del traspaso para releer sin repetir; estado que mantiene el motor (archivos cambiados, última verificación, aprobaciones pendientes). TASK-058.

### P2-9. Web y documentos

- Visto: buscar en Bing, DuckDuckGo y Google por HTTP no sirvió; `http_request` devuelve HTML crudo; Excel sin fórmulas; PowerPoint no se lee; una página escaneada sale vacía sin decirlo.
- Cambio: texto legible de una página en vez de HTML, descargas a archivo y una vía de búsqueda (TASK-059); texto de `.pptx` por diapositiva, fórmulas de Excel y aviso de página sin texto (TASK-060).

### Lo que piden y no recomiendo

- **Sandbox o worktree por defecto.** Deshacer ya cubre los cambios de archivos. Lo que falta es deshacer el efecto de un comando; una instantánea de git antes de la tarea, cuando la carpeta es un repositorio, lo resuelve con mucho menos. Queda en la lista de después.
- **Adjuntar imágenes nativas al chat** para modelos con visión. Vale la pena, pero ChatGPT gratis admite unas tres subidas al día y cada sitio tiene su mecanismo. Queda como prueba de concepto después del protocolo v3.
- **Un metadato `plan_tier` que la IA interprete.** Lo que sirve es que el motor adapte tamaños y diga el presupuesto de mensajes; va en TASK-050.

## Auditoría del producto

### A quién sirve hoy, de verdad

El brief habla de profesores, estudiantes y oficina con cuentas gratuitas. La beta dice otra cosa: quien obtiene resultado es quien tiene un plan de pago del chat y sabe leer un diff o un comando. Hay dos productos posibles con el mismo motor:

- **"Tu suscripción de ChatGPT o Gemini, convertida en agente en tu equipo."** Para quien ya paga un plan y no quiere pagar además una API o un agente de código. Funciona hoy, el argumento de ahorro es claro y ese público tolera la instalación actual.
- **"Un asistente gratis para tu trabajo de oficina."** Necesita que el plan gratuito aguante una tarea real, conectores de oficina, instalación sin Terminal y un panel que no hable de parches ni de comandos. Hoy no cumple ninguna de las cuatro.

Recomendación: lanzar con el primero y llegar al segundo con las mediciones en la mano. No es un cambio de motor, es un cambio de orden y de lo que se promete.

### Primer uso

- Instalar pide Terminal, arrastrar un script y cargar la extensión en modo de desarrollador, y la extensión cargada así no se actualiza sola.
- El panel vacío dice "Elige o crea un proyecto para empezar" sobre una pantalla en blanco. No explica qué es un proyecto, qué va a pasar con la pestaña del chat ni qué puede pedir.
- Crear un proyecto solo pide un nombre y trabaja en la carpeta personal. El aviso de datos aparece después, como bloque de texto.
- El modo de envío (la decisión que más cambia la experiencia) está en un desplegable del pie.

Cambio: primer uso guiado de tres pasos (carpeta, qué se envía al proveedor, cómo se envían los mensajes) y una tarea de ejemplo sobre la carpeta de práctica; el proyecto siempre nace con una carpeta elegida. TASK-061.

### Durante una tarea

- Dos colas de aprobación distintas (enviar el mensaje al chat, aprobar la acción) con botones parecidos. Para quien no conoce el diseño interno son el mismo "¿puedo seguir?" preguntado dos veces.
- Los pasos se muestran como `read_file README.md: hecho` en letra monoespaciada. Es un registro para depurar, no un progreso para una persona.
- Lo que la tarea produjo no se ve como resultado: si la IA creó `informe.docx`, el panel no ofrece abrirlo ni mostrarlo en la carpeta.
- Rechazar no deja decir por qué.

Cambio: pasos en lenguaje llano con el detalle técnico plegado, entregables con "Abrir" y "Mostrar en la carpeta", y rechazo con motivo. TASK-064 (y TASK-051 para el motivo).

### Confianza

Lo mejor resuelto del producto: aprobación previa, deshacer, papelera, guarda tras contenido externo, secretos en el llavero, informe de soporte sin datos personales. Dos huecos:

- La carpeta personal como raíz por defecto contradice todo lo demás.
- Los avisos son largos y se apilan (datos del sitio, modo automático, sin preguntar). Un aviso de cien palabras se acepta sin leer; uno de una frase con "ver detalle" se lee.

### Distribución y negocio

- **Chrome Web Store.** Sin ella no hay instalación para personas no técnicas ni actualización automática de la extensión. Hay riesgo de revisión por automatizar sitios de terceros, y conviene conocerlo pronto: una ficha privada o no listada cuesta poco y responde la pregunta. No está en ninguna fase del plan anterior.
- **Instalador firmado** (Apple Developer, USD 99 al año): sin firma, macOS mata los binarios con cuarentena y el instalador actual lo esquiva con `xattr` desde Terminal.
- **Precio.** Con Paddle (5 % más USD 0,50 por venta) y la reserva de USD 0,50 por compra del brief, de un pago de USD 3 quedan cerca de USD 1,85. El costo real no es la infraestructura: es mantener cuatro adaptadores contra páginas que cambian sin aviso y atender a quien se le rompió. Un pago único bajo sin renovación no paga eso.
- **Dependencia de terceros.** El producto vive de páginas que no controla y cuyos términos restringen la automatización (ADR-0010). No hay mitigación técnica completa; la hay de producto: adaptador manual siempre disponible, aviso claro y varios proveedores.
- **Windows.** Las fichas TASK-043 a TASK-046 portan el paquete `command`, que TASK-051 y TASK-054 cambian. Portar antes es portar dos veces.

## Auditoría de la interfaz

Criterios: el catálogo de señales de impeccable.style y las reglas de interfaz de las guías "anti-slop" (jerarquía, un acento usado poco, tamaños mínimos, nada de movimiento decorativo, texto de interfaz corto). Las galerías de páginas de precios y portadas sirven para la página de aterrizaje, que aún no existe.

Lo que está bien y se conserva: sin degradados, brillos, vidrio ni emojis como iconos; tema claro y oscuro por preferencia del sistema; un solo color de acento; `prefers-reduced-motion` respetado; el texto de la IA nunca pasa por `innerHTML`.

Lo que hay que cambiar (capturas `0-sin-proyecto`, `1-aprobacion`, `2-terminada`):

| Problema | Dónde se ve | Cambio |
|---|---|---|
| La conversación ocupa un tercio del panel. Cabecera (selector, ruta, tres enlaces, memoria) y pie (cuadro, adjuntar, dos líneas de avisos, tres desplegables) se quedan el resto; el pie puede crecer hasta el 40 % de la altura. | `1-aprobacion`: la tarjeta que el usuario debe revisar queda en una franja con desplazamiento. | Cabecera de una línea (proyecto y carpeta en un control), ajustes en una vista propia, pie solo con el cuadro de texto. |
| Ajustes dentro del pie como `<details>`. Abrir "Envío" empuja el cuadro de texto y tapa el chat. | `2-terminada` | Vista "Ajustes" con Permisos, Envío, Entorno (Python, Node, versiones) y Ayuda. |
| Sin jerarquía tipográfica: casi todo a 12 o 13 px con el mismo peso; títulos de tarjeta de 13 px. | Todas | Escala de cuatro tamaños y dos pesos, documentada. |
| Texto por debajo del mínimo legible (11 px en insignias, pasos y mensajes pendientes). | `.badge`, `.steps`, `.pending pre` | Mínimo 12 px. |
| Registro técnico como contenido principal: rutas absolutas en monoespaciado, nombres de herramientas, `(+1 −0)`. | `1-aprobacion` | Lenguaje llano primero, detalle plegado (TASK-064). |
| Cinco enlaces de texto azules sin agrupar ("Cambiar…", "Escribir la ruta", "Usar la carpeta personal", "Adjuntar archivo…", "Deshacer…"). | Cabecera y pie | Un menú por objeto; acción principal como botón. |
| Estado vacío sin contenido. | `0-sin-proyecto` | Qué hace el producto en una frase, tres ejemplos de tareas que se pueden pulsar y el primer paso. |
| Contador de cupo siempre visible, incluso con cero mensajes. | Pie | Mostrarlo solo cuando importa (cerca del límite o al empezar una tarea larga). |
| Avisos como bloques de texto apilados encima del chat. | `send-notice`, `perm-notice` | Una línea con estado y "ver detalle". |
| Sin identidad: tipografía del sistema, azul genérico, sin marca. Es el "predeterminado estéril" que las guías señalan como la otra cara del problema. | Todas | Una decisión de marca mínima en `DESIGN.md`: nombre, color de acento propio, una familia tipográfica elegida con motivo. |
| Objetivos táctiles y foco: botones de enlace con 2 px de relleno, sin anillo de foco propio. | `button.link` | Altura mínima de 28 px en el panel, foco visible. |
| Lo mismo dicho dos veces: el comando aparece en la línea del paso y otra vez en la tarjeta; bajo la tarjeta, "Revisa el comando propuesto en el panel y apruébalo o recházalo", un texto pensado para el indicador de la página que no aporta dentro del panel. | `11-comando`, `1-aprobacion` | Una sola aparición; la guía va en el título de la tarjeta. |
| Enlaces sin estilo: "Más información" sale en el azul por defecto del navegador, casi ilegible sobre fondo oscuro. Título "Catálogo de conectores" en el tamaño por defecto de `h2`, mayor que el nombre del producto. | `43-catalogo` | Enlaces y títulos dentro de la escala de `DESIGN.md`; contraste AA comprobado en los dos temas. |
| Aviso de datos: 95 palabras en naranja sobre marrón antes de poder hacer nada, y empuja el selector de proyecto fuera de su sitio. | `20-aviso-datos` | Paso propio del primer uso (TASK-061), con una frase y el detalle plegado. |
| Texto de advertencia en naranja usado para tres cosas distintas (cupo del chat, riesgo de un comando, aviso de datos). | `11-comando`, `20-aviso-datos` | El color de aviso se reserva para riesgo; el cupo es información. |

Texto de la interfaz: los avisos de riesgo tienen entre 60 y 110 palabras, la explicación de cada modo va en una frase larga tras dos puntos, y conviven "agente", "IA", "chat", "extensión" y "Agent Helper" para el mismo actor. TASK-063 fija un vocabulario y acorta.

## Plan

Orden, con el motivo de cada bloque. El detalle está en las fichas.

1. **Medir** (TASK-048). Sin números, cada cambio siguiente es una opinión. Sustituye a TASK-025.
2. **Protocolo v3** (TASK-049, 050, 051): formato tolerante, instrucciones siempre presentes, estado explícito. Es lo que decide si un plan gratuito termina una tarea. Un solo cambio de versión del protocolo para las tres.
3. **Menos clics** (TASK-053) y **carpeta elegida con primer uso guiado** (TASK-061).
4. **Panel** (TASK-062, 063, 064): estructura, texto, pasos y entregables.
5. **Capacidades** (TASK-052, 054, 055, 056, 057, 058, 059, 060), en ese orden de impacto: carpetas grandes, segundo plano, conectores, memoria, web, documentos.
6. **Segunda beta con el banco de pruebas** (TASK-066) y, con sus resultados, la validación con personas (TASK-017).
7. **Windows** (TASK-043 a 046), después del protocolo v3.
8. **Distribución** (TASK-065), en paralelo desde que Juan Diego decida las cuentas.

## Decisiones de Juan Diego

| # | Decisión | Opciones y efecto | Recomendación |
|---|---|---|---|
| D8 | A quién se le vende primero | (a) Quien ya paga un plan de chat: funciona hoy y tolera la instalación. (b) Público no técnico con cuenta gratuita: exige que la segunda beta salga bien, conectores de oficina e instalador. | (a) primero; (b) cuando el banco de pruebas pase en un plan gratuito. |
| D5 | Precio | (a) Pago único de USD 3 a 4,99 como en el brief: no paga el mantenimiento. (b) Pago único de USD 19 a 29 con un año de actualizaciones. (c) Suscripción baja (USD 3 a 5 al mes). | (b): mantiene "sin suscripción" como argumento frente a pagar una API, y financia los adaptadores. |
| D9 | Chrome Web Store | Cuenta de desarrollador (USD 5, pago único) y una ficha no listada para probar la revisión. Sin ella, solo instalación manual. | Abrirla ya; la revisión es el riesgo que conviene conocer antes de invertir en el instalador. |
| D6 | Apple Developer (USD 99 al año) | Con firma, instalador de doble clic; sin firma, Terminal. | Tras D9: si la tienda acepta la extensión, firmar. |
| D10 | Modo de envío al empezar | (a) Seguir con "Aprobar y enviar" por defecto y el automático escondido. (b) Preguntarlo en el primer uso con el riesgo explicado. | (b): el riesgo para la cuenta lo asume el usuario y hoy elige sin saber que hay elección. No cambia la regla de no camuflar. |
| D11 | Nombre y marca | "Agent Helper" es descriptivo y difícil de buscar o registrar. | Decidirlo antes de la tienda; el identificador de la extensión publicada cambia igual. |
