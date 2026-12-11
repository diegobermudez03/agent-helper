# Brief del proyecto

Versión de trabajo del documento rector. Reescrito el 2026-12-11 con el reenfoque de ADR-0053. Lo anterior (producto, licencia, distribución, cuatro idiomas, macOS) queda sin efecto; el Word `Proyecto_agente_local.docx` es histórico.

## Qué es

Una extensión de Chrome con un motor local que deja que el chat de IA que Juan Diego ya usa trabaje en su equipo.

La extensión **no reemplaza el chat**: le añade un botón. Con el botón apagado, la conversación es la de siempre. Con el botón encendido, el mensaje que se envía arrastra el protocolo y abre un ciclo de trabajo en esa misma conversación: la IA pide herramientas, el motor las ejecuta en el equipo y la extensión le devuelve los resultados, hasta que la IA cierra con una respuesta en prosa para la persona.

## Qué tipo de proyecto es

Proyecto **personal** de Juan Diego, para su propio equipo. No se vende, no se publica, no se distribuye, no tiene usuarios. No hay licencia, ni cuentas, ni servidores, ni telemetría, ni tienda. Lo único que importa es que funcione y sea eficiente.

## Para qué se optimiza

**Trabajo en bases de código**, como Claude Code: orientarse en un repositorio, leer los archivos que hacen falta, entender el contexto, cambiar archivos y correr comandos.

El motor conserva lo demás que ya sabe hacer (documentos, HTTP, servidores MCP), pero no se invierte en ello: son facilidades, no el objetivo.

Criterio transversal: **gastar el menor número de mensajes y de contexto del chat**. Cada byte del primer mensaje se paga en cada conversación.

## Plataforma

Solo **Windows**. Solo **Chrome**. Los chats admitidos son ChatGPT, Gemini y DeepSeek.

## Arquitectura

```
Chrome
 ├── extensión  botón en el cuadro de texto, script de contenido (lee y escribe
 │              en la página), panel lateral (aprobaciones, estado, ajustes)
 │                      │ Native Messaging
 └──────────────────────┴── agentd-host ──socket── agentd (motor)
                                                     ├── herramientas
                                                     ├── SQLite (ejecución en curso)
                                                     └── servidores MCP
```

- **Motor (`engine/`, Go)**: servicio local en segundo plano. Expone una API por socket de dominio Unix (Windows 10 1803+), protegido por la lista de control de acceso de su carpeta. Es quien ejecuta: nada se toca en el equipo fuera de él.
- **Host (`engine/cmd/agentd-host`)**: puente de Native Messaging entre Chrome y el socket. Arranca el motor si no está, lo cierra si su versión no coincide, abre los diálogos de carpeta y de archivo.
- **Extensión (`extension/agent-helper`)**: el script de contenido pone el botón, escribe en el cuadro de texto, pulsa enviar y lee las respuestas. El panel lateral solo muestra lo que no cabe en la página.

## Qué se guarda

Lo mínimo para que un ciclo funcione y se pueda deshacer, en SQLite dentro de `%LOCALAPPDATA%\agent-helper`:

- La **ejecución en curso** con sus pasos y acciones (para aprobaciones, `read_more` y recuperación tras un reinicio del motor).
- Los **registros de deshacer**, con la copia previa de cada archivo que se cambió.
- Los **ajustes** (carpeta por defecto, modo de permisos, envío, intervalo).
- Los **servidores MCP** que el usuario configure y sus secretos (estos, en el Administrador de credenciales de Windows).

No se guardan chats, memoria, historial de tareas, nombres ni transcripciones.

## Protocolo (v4)

Cada mensaje que el motor manda al chat lleva:

1. Una **línea de aviso para la persona**: este mensaje es automático, no hace falta leerlo.
2. La **marca** `[agent-helper:4 run=… step=…]`, que la extensión usa para reconocer sus propios mensajes.
3. El contenido: en el primer mensaje, las instrucciones completas, la descripción del equipo, las herramientas y el pedido del usuario; después, los resultados de las llamadas y una tarjeta corta del protocolo.

La IA responde de una de dos formas:

- **Llamadas a herramientas**: un objeto JSON en un bloque ```json. El texto largo (contenido de un archivo, `old_text`, `new_text`) va aparte, en bloques entre cuatro tildes con su etiqueta, para que llegue byte a byte.
- **Respuesta final**: prosa normal, sin bloque de llamadas. Cierra el ciclo y es lo que lee la persona.

Los mensajes de la persona **sin marca** no son del protocolo: la IA los responde conversando, como siempre.

## Permisos

Modo global, con tres valores (ADR-0021):

- **Preguntar**: toda acción con efectos pide aprobación en el panel.
- **Aceptar cambios**: los cambios de archivos corren solos; los comandos, la red y los conectores preguntan.
- **Sin preguntar**: todo corre solo, salvo lo que levante la guarda de contenido externo (ADR-0029).

Límites que no dependen del modo: la IA trabaja dentro de la carpeta elegida, no sale de ella, no lee archivos de secretos y no toca la carpeta personal completa (ADR-0017).

## Criterios de aceptación

El reenfoque está hecho cuando, en el equipo de Juan Diego:

1. Se instala con un comando y el motor queda registrado para su Chrome.
2. En una conversación cualquiera de ChatGPT, Gemini o DeepSeek, el botón del cuadro de texto enciende el protocolo y el siguiente mensaje abre un ciclo.
3. El ciclo recorre un repositorio real, lee archivos, propone cambios, los aplica tras aprobación y corre comandos de PowerShell, en la misma conversación.
4. Cada mensaje automático se reconoce de un vistazo como ignorable.
5. La IA cierra con una respuesta en prosa y la conversación sigue siendo normal después.
6. El primer mensaje del ciclo mide **7 KB o menos**.
7. `cd engine && go test ./... && go vet ./... && gofmt -l .` en verde, y la batería de punta a punta en Chrome real también.
