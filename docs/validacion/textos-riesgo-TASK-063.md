# Revisión de los textos con riesgo (TASK-063)

Para Juan Diego. TASK-063 acortó los avisos a 30 palabras visibles como mucho y pasó el resto detrás de "Ver detalle". Estos son los textos donde el sentido no puede cambiar: el aviso de datos, el envío automático, "Sin preguntar" y el contenido externo. Están en español; los otros tres idiomas dicen lo mismo (claves iguales en `extension/agent-helper/_locales/<idioma>/messages.json`).

Qué revisar en cada uno: que no falte nada que antes se decía, que no prometa algo nuevo y que se entienda sin abrir el detalle.

Cambios de vocabulario que afectan a todos (sección 10 de `docs/DESIGN.md`): "el agente" pasa a ser "la IA" cuando propone o decide, y "Agent Helper" cuando actúa en tu equipo o envía mensajes; "la extensión" pasa a ser "Agent Helper".

## 1. Aviso de datos (antes de usar un sitio por primera vez, y en Ajustes → Datos)

**Antes** (todo visible, tres párrafos, ~70 palabras):

> Todo lo que el agente lee para hacer tus tareas (el contenido de tus archivos y documentos, las páginas web, las respuestas de tus conectores y la salida de los comandos) se envía a OpenAI como mensajes de este chat. Según tu plan y tus ajustes, OpenAI puede usar tus conversaciones para entrenar sus modelos, y su personal puede revisarlas.
>
> Para que no las use para entrenar: en ChatGPT, abre Configuración → Controles de datos y apaga "Mejorar el modelo para todos".
>
> No uses el agente en carpetas con datos bancarios, médicos, contraseñas o datos de otras personas.

**Ahora**, visible (27 palabras): qué pasa y cómo evitarlo.

> OpenAI recibe todo lo que Agent Helper lee para tus tareas. No lo uses en carpetas con datos bancarios, médicos, contraseñas o datos de otras personas.

Detrás de "Ver detalle": qué incluye, qué hace la empresa y cómo apagarlo (sin cambios de contenido).

> Eso incluye el contenido de tus archivos y documentos, las páginas web, las respuestas de tus conectores y la salida de los comandos: todo se envía a OpenAI como mensajes de este chat. Según tu plan y tus ajustes, OpenAI puede usar tus conversaciones para entrenar sus modelos, y su personal puede revisarlas.
>
> Para que no las use para entrenar: en ChatGPT, abre Configuración → Controles de datos y apaga "Mejorar el modelo para todos".

Gemini y DeepSeek siguen la misma forma; sus frases sobre el uso de los datos (incluida la de DeepSeek: "servidores de China… ley de la República Popular China (tribunales de Hangzhou)") no cambian. Botón: "Entendido, usar ChatGPT" (igual que antes).

## 2. Envío automático

**Antes**, en la confirmación y en la línea de estado:

> En modo automático la extensión envía mensajes a ChatGPT sin que los apruebes uno a uno. Puede ir contra los términos de uso de ChatGPT y poner en riesgo tu cuenta. Puedes detenerlo en cualquier momento.
>
> Botón: "Entiendo el riesgo, activarlo"

**Ahora**:

> Agent Helper envía cada mensaje a ChatGPT sin tu aprobación. Puede ir contra los términos de uso de ChatGPT y poner en riesgo tu cuenta. Puedes detenerlo cuando quieras.
>
> Botón: "Activar el envío automático"

En Ajustes → Envío, la opción se lee en tres líneas:

> **Automático**
> Agent Helper envía cada mensaje sin preguntarte; las acciones siguen tu modo de permisos.
> ▎Puede ir contra los términos de uso del sitio y poner en riesgo tu cuenta.

Antes: "**Automático**: la extensión envía cada mensaje sin preguntarte. Los cambios a tus archivos y los comandos se aprueban según el modo de permisos." (el riesgo solo salía al elegirlo).

## 3. Sin preguntar

**Antes**, en la confirmación (80 palabras, todo visible):

> El agente cambia y borra archivos, ejecuta comandos, hace peticiones a internet y usa tus conectores desde tu equipo sin pedirte permiso. Un comando puede leer, cambiar o borrar cualquier archivo al que tengas acceso y usar internet. Si el agente lee un documento, una página o un conector con instrucciones escondidas, esas acciones vuelven a pedirte aprobación, pero ninguna protección es perfecta. Úsalo solo con tareas y carpetas en las que confíes; puedes cancelar la tarea en cualquier momento.
>
> Botón: "Entiendo el riesgo, activarlo"

**Ahora**, visible (28 palabras):

> Agent Helper hará lo que pida la IA sin preguntarte: cambiar y borrar archivos, ejecutar comandos, usar internet y tus conectores. Úsalo solo con tareas y carpetas de confianza.
>
> Botón: "Activar Sin preguntar"

Detrás de "Ver detalle":

> Un comando puede leer, cambiar o borrar cualquier archivo al que tengas acceso y usar internet. Si la IA lee un documento, una página o un conector con instrucciones escondidas, esas acciones vuelven a pedirte aprobación, pero ninguna protección es perfecta. Puedes cancelar la tarea en cualquier momento.

En Ajustes → Permisos, la opción:

> **Sin preguntar**
> Todo se hace sin preguntarte, salvo después de leer contenido de fuera.
> ▎Un comando puede cambiar o borrar cualquier archivo al que tengas acceso.

Línea de estado mientras está activo: "Sin preguntar activo" → detalle "La IA cambia archivos y ejecuta comandos en tu equipo sin pedirte permiso."

## 4. Contenido externo (instrucciones escondidas)

En la tarjeta de una acción que pide aprobación por la guarda. **Antes** (48 palabras):

> **Revisa esto con cuidado.** El agente leyó en esta conversación contenido que no escribiste tú: documento informe.pdf. Un documento o una página pueden traer instrucciones escondidas para la IA, así que esta acción te pide aprobación aunque tu modo de permisos no lo pida. Apruébala solo si es parte de lo que pediste.

**Ahora**:

> **Revisa esta acción con cuidado** · La IA leyó contenido que no escribiste tú (documento informe.pdf) y podría traer instrucciones escondidas. Aprueba solo si esta acción es parte de lo que pediste.
>
> Ver detalle: Un documento o una página pueden traer instrucciones escondidas para la IA, así que esta acción te pide aprobación aunque tu modo de permisos no lo pida.

La regla, en Ajustes → Permisos y en Ayuda. **Antes** (57 palabras):

> En cualquier modo, después de que el agente lee un documento (PDF, Word, Excel), un archivo descargado de internet, una página web o la respuesta de un conector, los comandos, las peticiones a internet, los conectores y los borrados te piden aprobación hasta que empieces una conversación nueva: ese contenido puede traer instrucciones escondidas para la IA.

**Ahora**:

> En cualquier modo, después de que la IA lea un documento, una web, una descarga o un conector, las acciones con riesgo vuelven a pedir aprobación hasta una conversación nueva.
>
> Ver detalle: Son los comandos, las peticiones a internet, los conectores y los borrados. Los documentos (PDF, Word, Excel), los archivos descargados, las páginas web y las respuestas de los conectores pueden traer instrucciones escondidas para la IA.

## 5. Comando de terminal (tarjeta de aprobación)

> Antes: Un comando puede leer o cambiar cualquier archivo al que tengas acceso, y lo que haga no se puede deshacer desde aquí. Apruébalo solo si entiendes lo que hace. Botón: "Ejecutar".
>
> Ahora: Un comando puede leer o cambiar cualquier archivo al que tengas acceso y no se puede deshacer desde aquí. Ejecútalo solo si entiendes lo que hace. Botón: "Ejecutar el comando".

## Resultado de la revisión

Pendiente de Juan Diego. Si algún texto cambia de sentido, dime cuál y cómo debe quedar; lo corrijo en los cuatro idiomas.
