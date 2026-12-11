# ADR-0053: La extensión extiende el chat, no lo reemplaza

- Fecha: 2026-12-11
- Estado: Aceptada (decisión de Juan Diego; el diseño de detalle es de Claude).
- Reemplaza: ADR-0011 y ADR-0016 (forma del producto), ADR-0019 (el panel es el chat), ADR-0023 (varias conversaciones por chat), ADR-0026 (memoria y traspaso con notas), ADR-0034 (seguir en otro chat), ADR-0038 (exportar e importar), ADR-0042 (fases de límite de uso), ADR-0043 (chats como unidad), ADR-0044 (chats híbridos), ADR-0045, ADR-0046 y ADR-0047 (modelo comercial, licencia y distribución), ADR-0048 (cuatro idiomas), ADR-0027, ADR-0049 y ADR-0051 (macOS y multiplataforma), ADR-0031 y ADR-0035 (Python y Node incluidos), ADR-0041 (la IA propone conectores), ADR-0040 (métricas y banco).
- Siguen en pie: ADR-0013 (host de Native Messaging), ADR-0017 (protección de la carpeta personal), ADR-0021 (alcance de las herramientas y modos de permisos), ADR-0022 (MCP), ADR-0025 (documentos), ADR-0028 (deshacer y papelera), ADR-0029 (contenido externo), ADR-0030 (versiones del motor), ADR-0050 (web legible), ADR-0052 (motor en Windows).

## Contexto

Agent Helper se diseñó como un **chat paralelo**: el usuario abría un chat en el panel lateral de Chrome, el motor lo guardaba (nombre, carpeta, memoria, adjuntos, reglas, historial), lo repartía entre varias conversaciones del sitio, pedía notas antes de llenarse una conversación, abría otras nuevas, detectaba límites de uso y ofrecía seguir en otro proveedor. Encima de eso creció el producto: licencia, prueba de 14 días, tienda, instaladores firmados, cuatro idiomas, primer uso guiado, tarea de práctica, Python y Node incluidos, catálogo de conectores.

Dos cosas cambian a la vez:

1. **Deja de ser un producto.** No se lanza, no se vende, no se distribuye. Es una herramienta personal de Juan Diego, en su equipo Windows.
2. **Deja de ser un chat.** El usuario ya tiene su chat y sabe usarlo. Lo que le falta no es otra interfaz de conversación: es poder decir, en medio de esa conversación, "esto hazlo en mi computador".

Todo el aparato de gestión (chats guardados, memoria, traspasos, conversaciones nuevas, cupos, nombres, exportación) existe para sostener la ilusión de que el panel es el chat. Si la extensión vuelve a ser una extensión, ese aparato sobra entero.

## Decisión

**La extensión añade un botón al cuadro de texto del chat. Ese botón decide si el siguiente mensaje se envía bajo el protocolo.** No hay nada más.

### El flujo

1. El usuario abre ChatGPT, Gemini o DeepSeek y conversa normalmente. La extensión no interviene.
2. Cuando quiere que la IA trabaje en su equipo, **activa el botón** del cuadro de texto, escribe lo que quiere y envía.
3. La extensión intercepta ese envío: el mensaje que llega al chat es el del usuario **más el protocolo** (instrucciones, descripción del equipo, herramientas, carpeta de trabajo). Ahí empieza el ciclo.
4. La IA responde con llamadas a herramientas; el motor las ejecuta (pidiendo aprobación cuando toca) y la extensión escribe el resultado como un mensaje más **de la misma conversación**. Así hasta que la IA termine.
5. **Cada mensaje automático empieza con una línea de aviso** que le dice a la persona que ese mensaje no es suyo y no hace falta leerlo.
6. **El ciclo termina cuando la IA responde en prosa**, sin bloque de llamadas. Esa respuesta es la respuesta para el usuario: en lenguaje normal, sin JSON, sin bloques, sin etiquetas. El usuario la lee y sigue conversando como siempre; si quiere otra orden para el equipo, vuelve a activar el botón.

El botón vuelve a apagarse al terminar cada envío con protocolo: el modo normal es conversar.

### Lo que desaparece

- **Chats del motor.** No hay unidad "chat", ni lista de chats, ni nombre, ni `chats.*` en la API, ni tabla `chats`. Un ciclo es una ejecución suelta: nace con el mensaje del usuario y muere con la respuesta final. Lo único que se guarda es lo que hace falta para que el ciclo funcione y se pueda deshacer.
- **Memoria y contexto gestionados.** No hay `@memory`, ni secciones, ni propuestas de memoria, ni resumen de tareas anteriores. Si el usuario quiere continuidad, se la da él: "trabajamos en este directorio, lee `AGENTS.md` y sigue esas instrucciones". La IA leerá el archivo y seguirá el formato, la memoria o el flujo que ese archivo pida. Eso es trabajo del usuario, no del producto.
- **Gestión de conversaciones.** No se abren conversaciones nuevas, no hay traspasos, ni notas antes del traspaso, ni `@title`, ni "seguir en otro chat", ni detección de conversación llena, ni fases de límite de uso. Si el chat se llena o se agota el cupo, el usuario lo ve en su propia pantalla y decide; la extensión solo detiene el ciclo y lo dice.
- **El panel como chat.** No se escribe en el panel: se escribe en el chat. El panel lateral queda solo para lo que no cabe en la página: aprobaciones, el estado del ciclo en curso y los ajustes.
- **Lo comercial.** Licencia, prueba, Polar, tienda, instaladores firmados, avisos legales, informe para soporte, métricas y banco de protocolo.
- **macOS.** Solo Windows: se borran launchd, el `.pkg`, el kit de validación, los scripts de shell y los archivos `_darwin.go`.
- **Idiomas.** La interfaz queda solo en español. El protocolo con la IA sigue en inglés.
- **Primer uso, tarea de práctica y asistente de instalación.**
- **Python y Node incluidos.** El usuario es desarrollador y tiene su propio entorno; descargar `uv` y Node era para gente sin herramientas.
- **Catálogo de conectores, `mcp_search` y `mcp_propose`.** Quien quiera un servidor MCP lo configura él.
- **La app de escritorio Wails** (`desktop/`), que ya no se mantenía.

### Lo que se conserva

- **El motor y sus herramientas**, que son el valor real: leer, buscar y recorrer archivos; parchear, borrar y mover; ejecutar cualquier comando de terminal (con procesos en segundo plano); peticiones HTTP; documentos (PDF, DOCX, XLSX, PPTX); deshacer y papelera; límites de la carpeta personal; guarda de contenido externo; servidores MCP configurados por el usuario.
- **Los modos de permisos** de ADR-0021, reducidos a un ajuste global.
- **El host de Native Messaging** y el canal por socket.
- **El protocolo de bloques** para texto largo (`content_block` entre `~~~~`), que es lo que permite escribir archivos byte a byte.

### Los ajustes

Son cuatro, globales, en el panel:

| Ajuste | Qué hace |
|---|---|
| Carpeta de trabajo | Raíz del ciclo. El usuario la elige con el diálogo del sistema. La extensión recuerda la última de cada conversación, así que volver a una conversación vuelve a su carpeta. |
| Envío automático | Si la extensión pulsa enviar sola o el usuario aprueba cada mensaje en el panel. |
| Aprobación automática | Si los comandos y los cambios de archivos corren sin preguntar (modo de permisos). |
| Segundos entre mensajes | Hoy fijo en 5; pasa a ser del usuario (mínimo 3). |

### Enfoque: trabajo en bases de código

El protocolo sube a **v4** y se escribe para lo que Claude Code hace bien: orientarse en un repositorio, leer lo justo, cambiar archivos y correr comandos. Cada byte del primer mensaje se paga en todas las conversaciones, así que:

- Fuera las instrucciones de `@final`, `@memory`, `@title` y `@notes`: la respuesta final es prosa, que es lo que el modelo hace por defecto.
- **Regla única de cierre**: una respuesta sin bloque de llamadas termina el ciclo. Sirve de contrato y de red de seguridad (una respuesta en prosa a mitad ya no gasta un mensaje en correcciones: cierra).
- Descripciones de herramientas cortas, orientadas a código.
- El mapa de la carpeta sigue (orienta en un repositorio) con un tope.
- Objetivo medido: el primer mensaje baja de 12 539 bytes a **7 KB o menos**, con `TestFirstMessageSize` vigilándolo.

## Alternativas

- **Dejar el chat paralelo y solo quitar lo comercial.** Mantiene miles de líneas (chats, memoria, traspasos, cupos) al servicio de una interfaz que el usuario no quiere usar, y cada función nueva seguiría pagando ese peso.
- **Hacerlo todo dentro de la página, sin panel lateral.** Es lo más fiel a "una extensión", pero las aprobaciones y los ajustes quedarían en un elemento flotante que pelea con el DOM del sitio y se rompe cada vez que el sitio cambia. El panel lateral es una superficie estable de Chrome y ya tiene las vistas de aprobación. Se queda, mínimo.
- **Guardar los ciclos en una base para poder consultarlos.** Se guarda lo mínimo (ejecución, pasos, acciones, registros de deshacer), que es lo que necesitan las aprobaciones, `read_more` y deshacer. Nada de historial navegable.
- **Mantener la memoria automática porque ahorra mensajes.** La ahorra a costa de un concepto que el usuario no pidió y que el repositorio del propio usuario resuelve mejor con un `AGENTS.md`.
- **Dejar Python y Node incluidos por si acaso.** Son ~80 MB de descarga, cuarentena, shims y avisos de licencias para un usuario que ya tiene ambos instalados.

## Consecuencias

- Es un cambio grande y destructivo: desaparecen paquetes enteros del motor (`memsec`, `practice`, `projfile`, `support`, `metrics`, `connectors`, `pyenv`, `nodeenv`, `shim`, `quarantine`, `trust`, `i18n`), la mitad de `service` y de `run`, y casi todo el panel. Se hace por fases, con el repositorio compilando y en verde al final de cada una.
- **La base de datos se rehace desde cero**: esquema nuevo con una sola migración base. Los datos de desarrollo se pierden; no hay nada que conservar.
- `ipc.ProtocolVersion` sube a **4**. Motor y extensión cambian juntos.
- La integración continua queda solo con Windows.
- Se pierde la posibilidad de retomar el producto sin volver a escribir lo que se borre. La historia de git lo conserva; el `main` anterior al reenfoque queda etiquetado.
- El repositorio sigue público (aprendizaje del 2026-11-29): nada de claves ni datos personales.
