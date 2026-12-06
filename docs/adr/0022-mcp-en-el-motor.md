# ADR-0022: MCP en el motor (servidores stdio, descubrimiento bajo demanda, secretos en el llavero)

- Fecha: 2026-12-02
- Estado: Aceptada (diseño de Claude dentro del alcance de ADR-0016 y ADR-0021). Implementada en TASK-023.

## Contexto

ADR-0016 decidió que el motor ejecuta los servidores MCP, que se configuran desde el panel y que el protocolo le dice a la IA que existen y le da una herramienta para consultarlos y llamarlos, **sin listarlos todos de entrada** (los mensajes del chat web son escasos y el primer mensaje ya lleva instrucciones, memoria y herramientas). ADR-0021 clasificó las llamadas MCP como una clase de permiso propia, que en Preguntar y en Aceptar cambios se aprueba en el panel. `PROJECT.md` pide un cliente MCP con `tools/list`, validación por esquema y `tools/call`, stdio local y, más adelante, HTTP con OAuth + PKCE.

## Decisión

### Dos herramientas del protocolo, no una por herramienta del servidor

- **`mcp_list {server?, tool?}`** (lectura, sin aprobación): sin argumentos, cada servidor habilitado con sus nombres de herramientas; con `server`, sus herramientas con argumentos en una línea (la misma notación compacta de las herramientas propias) y una descripción corta; con `server` y `tool`, la descripción completa y el esquema JSON. Lanza los servidores que haga falta para responder.
- **`mcp_call {server, tool, arguments, timeout_seconds?}`** (clase `mcp`): pasa por `tools.Effect` (ADR-0021, TASK-028). `Prepare` comprueba que el servidor y la herramienta existen y valida `arguments` contra su `inputSchema` antes de gastar nada en el servidor; el plan guarda la llamada exacta (servidor, herramienta, argumentos compactos, pistas del servidor, plazo). El usuario aprueba eso mismo.
- Las dos se registran **siempre**, haya o no servidores: así el texto de las instrucciones no cambia al añadir o quitar uno (un cambio de instrucciones solo llega a un chat abierto con `fresh_conversation`, ADR-0018). Una línea del prompt las presenta y pide consultar `mcp_list` solo cuando la tarea necesita algo que las demás herramientas no hacen.
- Alternativa descartada: registrar cada herramienta MCP como herramienta del motor (`github__create_issue`). Infla el primer mensaje con decenas de esquemas, cambia las instrucciones en cada cambio de configuración y choca con el límite de nombres del registro.

### Permisos y cortes

- Toda llamada es clase `mcp`: en Preguntar y en Aceptar cambios se aprueba en el panel; en Sin preguntar, no. Las pistas del servidor (`readOnlyHint`, `destructiveHint`) **no** saltan la aprobación: las declara el servidor y el motor decide toda autorización (`PROJECT.md`). Se muestran en la tarjeta.
- Tras un corte durante la llamada, `Status` repite solo las herramientas que el servidor declara de solo lectura; cualquier otra queda indeterminada y el panel pregunta "¿Se usó el conector?".
- Si el usuario quita o apaga el servidor entre la aprobación y la ejecución, la llamada falla con un error claro; no se lanza otro servidor.

### Servidores: del motor, no del proyecto

- Los servidores son **globales**: se configuran una vez y valen para todos los proyectos. ADR-0016 menciona "MCP habilitados" por proyecto; para el público objetivo (personas no técnicas) un conector que hay que volver a activar en cada proyecto es fricción sin beneficio claro hoy. Cada servidor tiene un interruptor (apagado, la IA no lo ve). Habilitar por proyecto queda como mejora si aparece la necesidad.
- Se guardan en la base (`mcp_servers`, migración 0007): nombre (único sin distinguir mayúsculas, es como lo llama la IA), comando, argumentos (arreglo, sin pasar por una shell que los vuelva a partir), variables no secretas, **nombres** de las variables secretas y el interruptor.

### Secretos en el llavero del sistema

- Los valores de las variables secretas van al llavero (`internal/keyring`): en macOS, elementos genéricos del llavero de inicio de sesión con servicio `agent-helper` y cuenta `mcp/<id del servidor>/<VARIABLE>`. Se escriben con `security -i` y el comando por la entrada estándar, para que el valor no aparezca en la lista de procesos; se guardan en base64 con prefijo `b64:` porque `security -w` devuelve en hexadecimal los valores no ASCII. Solo una línea, sin caracteres de control.
- Los secretos solo se escriben: `mcp.list` devuelve sus nombres (y cuáles faltan en el llavero), nunca sus valores. Quitar un servidor borra sus secretos.
- En otros sistemas aún no hay llavero (Windows llega en F3): guardar un secreto falla y el panel lo avisa.
- Un motor de prueba (`AGENTD_KEYRING=memory`, que `register-host.sh --engine-dir` fija siempre) guarda los secretos en memoria: las pruebas nunca tocan el llavero real.

### Procesos

- Cada servidor es un proceso hijo en su propio grupo. Se lanza a través de la shell del usuario con perfil (`$SHELL -l -c 'exec "$0" "$@"' <comando> <args…>`), como `run_command` (ADR-0021): Chrome lanza el motor con un entorno mínimo y sin el perfil no encontraría `npx`, `uvx` ni `node`. La shell se reemplaza por el comando; los argumentos llegan tal cual.
- Entorno: el del motor sin las variables con forma de secreto (lo que imprima el servidor puede llegar a la IA), más las variables del servidor y sus secretos. Carpeta de trabajo: la personal.
- Canal: JSON-RPC 2.0, un mensaje por línea (stdio de MCP), versión `2025-06-18` (acepta `2025-03-26` y `2024-11-05`). El cliente no declara capacidades (raíces, muestreo, elicitación): responde `ping` y rechaza lo demás. Atiende `notifications/tools/list_changed` (vuelve a pedir la lista). Tope de 16 MB por mensaje (más, se cierra el servidor); las líneas que no son JSON se ignoran.
- Plazos: arranque y saludo 90 s (la primera vez `npx` descarga el paquete); cada llamada 60 s por defecto, hasta 600. Al vencer o cancelar, el cliente manda `notifications/cancelled`.
- El `mcp.Manager` lanza un servidor al necesitarlo, lo reutiliza, lo relanza si cambió su configuración o si terminó, y cierra los que llevan 10 minutos sin uso. Al cerrar: se cierra la entrada, se espera 2 s, `SIGTERM` al grupo, 2 s más y `SIGKILL`. Al detenerse el motor se cierran todos.
- La cola de stderr del servidor (8 KB) se muestra en el panel para diagnosticar; **no** va a la IA (puede contener datos del usuario).

### Resultados

- El texto de los elementos `text` se une; las imágenes, el audio y los recursos binarios se describen (tipo y tamaño) sin incluirlos; un recurso con texto se incluye; sin contenido, se usa `structuredContent`. `isError` llega a la IA como error de la herramienta. El recorte por sitio y `read_output` (ADR-0018) aplican igual.

### API y panel

- Métodos `mcp.list`, `mcp.save` (crea o reemplaza; `secrets: {NOMBRE: valor | null}`), `mcp.remove` y `mcp.test` (lanza el servidor aparte, lista sus herramientas y lo cierra; tope de 50 s, por debajo del plazo de 60 s del host de Chrome).
- `Action.effect` con `kind: "mcp"`: servidor, herramienta, descripción, argumentos con sangría y las pistas del servidor.
- Panel: pestaña "Conectores" (lista con estado, probar, apagar, editar, quitar; alta con "pegar la configuración JSON" en el formato habitual `{"mcpServers": {...}}`, que pasa a secreto las variables con forma de secreto) y tarjeta "Usar un conector" en el chat. El panel habla directo con el motor para la configuración (no es lógica de una tarea, como el historial; ADR-0019). `mcp.save`, `mcp.remove` y `mcp.test` solo los acepta el service worker si vienen del panel (por la URL del remitente), nunca de un script de contenido, que corre dentro de la página del proveedor: configurar un servidor es decidir qué programa ejecuta el motor.

## Alternativas

- Validar los argumentos con una librería de JSON Schema: se prefiere el validador propio y permisivo (como el de `tools`, TASK-002): comprueba lo que suele romper una llamada (tipos, obligatorios, propiedades de más si el esquema las prohíbe, `enum`, límites, `anyOf`/`oneOf`/`allOf`) con mensajes que la IA puede corregir, y no rechaza lo que no entiende (`$ref`, formatos, patrones): el servidor valida igual.
- Guardar los secretos cifrados en la base con una clave propia: habría que guardar esa clave en algún sitio; el llavero del sistema ya resuelve eso y es lo que pide `PROJECT.md`.
- Usar una librería de llavero (go-keyring): en macOS también llama a `security`, pero pasa el secreto como argumento (visible en `ps`).

## Consecuencias

- El prompt del protocolo v2 cambia (dos herramientas y una línea): llega a un chat abierto solo con `fresh_conversation`.
- Migración 0007. Extensión 0.7.0 (métodos `mcp.*` permitidos en el service worker).
- HTTP con OAuth + PKCE llegó en TASK-035 (ADR-0036); los conectores de fábrica (catálogo) siguen en F3 (TASK-036).
- Límite conocido: un proceso que el servidor mande a otra sesión (`setsid`) escapa del grupo, como en `run_command`.

## Actualización 2026-12-06: recursos, binarios como archivos y progreso (TASK-056)

La beta encontró tres huecos: un recurso llegaba como enlace que la IA no podía abrir, una imagen como una descripción y el progreso de una operación larga se perdía.

### Decisión

- **Recursos.** El cliente guarda si el servidor declara la capacidad `resources`. `mcp_list` sin servidor añade "has resources"; con servidor lista hasta 50 (`resources/list`, con paginación) con URI, nombre, tipo, tamaño y descripción, y cómo leerlos. Herramienta nueva `mcp_read {server, uri, timeout_seconds?}` (`resources/read`): clase `mcp`, pasa por propuesta y modo de permisos como `mcp_call` (con la guarda de contenido externo, ADR-0029), porque la URI la elige la IA y viaja al servidor. Tras un corte se repite (leer no cambia nada). La tarjeta del panel ("Leer de un conector") muestra la URI y, si el servidor la lista, su nombre y su tipo (`Effect.resource`, `resource_name`, `resource_mime_type`; `tool` vacío). Un `resource_link` en un resultado dice cómo leerlo: `read it with mcp_read {"server":…,"uri":…}`.
- **Binarios como archivos.** Las imágenes, el audio y los recursos con `blob` (de `mcp_call` o `mcp_read`) y el cuerpo binario de `http_request` se guardan en `<carpeta de datos>/files/<tarea>/<acción>-<n>-<nombre>.<ext>` (paquete `internal/files`; 0600, sin sobrescribir, sin cuarentena, hasta 32 MB). La IA recibe tipo, tamaño y ruta, y la usa con `run_command` (p. ej. copiarla a la carpeta del proyecto, con aprobación). Sin tarea en el contexto (el CLI) se describen como antes. La limpieza periódica de las copias de deshacer también borra las carpetas de tareas terminadas de más de 7 días o, si pasan de 1 GB, las más viejas (`pruneFiles`). Enseñar la imagen a un modelo con visión queda fuera (roadmap, "Después").
- **Progreso.** `mcp_call` manda `_meta.progressToken` y el cliente entrega `notifications/progress` a quien llamó (también por HTTP: llegan en el flujo de eventos de la respuesta). El último progreso de cada acción en curso vive en memoria en el servicio y sale en `Action.progress` (`{progress, total?, message?}`) mientras la acción está `started`; el panel lo muestra en una tarjeta con barra si hay total. El resultado para la IA termina con `[last progress from the server: …]`.
- **Resultados estructurados.** `structuredContent` va aparte del texto, como `Structured result (JSON): …`, salvo que un texto del resultado ya sea ese mismo JSON (la especificación pide repetirlo como texto). Sin contenido, el JSON es el resultado, como antes.
- Todo lo que devuelven `mcp_read` y `mcp_call` sigue marcado como externo (ADR-0029).

### Consecuencias

- El prompt cambia (`mcp_read` y una frase de `http_request`): primer mensaje 11651 bytes (+327); la tarjeta del protocolo nombra `mcp_read` y mide 586 bytes. Llega a un chat abierto solo con una conversación nueva (ADR-0018).
- Sin migración ni cambio de `ipc.ProtocolVersion`; campos nuevos opcionales en la API. Extensión 0.29.0.
- El servidor de prueba (`internal/mcp/mcptest`) tiene recursos (`test://docs/readme`, `test://images/dot.png`), una imagen PNG real y las herramientas `progress`, `structured` y `linked`.
