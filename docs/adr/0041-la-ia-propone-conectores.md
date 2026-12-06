# ADR-0041: La IA busca y propone conectores, y la tarea sigue en el mismo ciclo

- Fecha: 2026-12-06
- Estado: Aceptada (diseño de Claude dentro del alcance de TASK-055). Amplía ADR-0022, ADR-0029, ADR-0036 y ADR-0037. Aplica ADR-0039.

## Contexto

En la beta del protocolo v2, un pedido como "conéctate con Canva y haz la presentación" no funcionó: una IA inventó un archivo de configuración que había que editar y otra dijo que no podía. Añadir un conector solo se podía desde la vista Conectores del panel, y la IA no sabía que existía ni qué conectores había. Hacía falta que la IA pudiera encontrar un conector, ofrecerlo y seguir con la tarea en el mismo ciclo, sin que eso abra una puerta a instalar código o conectar servicios sin que la persona lo decida.

## Decisión

**Dos herramientas nuevas** (paquete `engine/internal/connectors`):

- `mcp_search {query}` (lectura): busca en el catálogo revisado y en el registro oficial de MCP (`https://registry.modelcontextprotocol.io/v0.1/servers?search=…`, 10 s, 2 MB como mucho, solo servidores `active`). Cada resultado trae un `id`, quién lo publica, si está revisado, si es remoto o corre en el equipo (y qué paquete), qué pide y si el usuario ya lo tiene. La consulta solo admite texto de nombre (`^[\p{L}\p{N} ._-]{1,60}$`): la IA no puede usar la búsqueda para sacar datos del equipo hacia el registro. Si hay resultados del registro, el resultado es contenido externo (ADR-0029, fuente "the MCP registry").
- `mcp_propose {id | url | command+args, secrets?, purpose?}`: no instala nada. Prepara un plan (nombre, origen, revisado o no, URL o comando exacto, paquete, variables y cabeceras que pide) y deja la acción esperando con una tarjeta en el panel. Un `id` sale del catálogo o de un `mcp_search` anterior del mismo motor (caché de 200); una URL que coincide con una entrada del catálogo usa esa entrada. Si el usuario ya tiene ese conector (misma URL o mismo comando), el error se lo dice a la IA y le pide usar `mcp_list`; si solo el nombre está ocupado, recibe sufijo (`-2`).

**Clase de permiso propia**: `tools.ClassConnector`, que pide aprobación en todos los modos (ni "Sin preguntar" ni "Aprobar todo" ni una regla de confianza la aprueban) y lleva `Guard: true` (ADR-0029).

**Solo el panel aprueba**: `runs.decide` y `runs.decide_all` solo pueden rechazarla. La aprobación va por `runs.approve_connector {run_id, action_id, values}`, que el service worker solo acepta del panel (`PANEL_ONLY`), igual que otras órdenes sensibles. `values` lleva lo que la persona escribió en la tarjeta (claves, cabeceras): pasa del panel al motor, se guarda en memoria hasta que la acción corre y va al llavero con el conector (ADR-0036). Nunca entra en la propuesta guardada, la base, la vista de la ejecución, el registro ni lo que ve la IA.

**Al aprobar, en la misma acción**: el motor guarda el conector (la misma ruta que el formulario, `mcpSave`) y lo prueba. Si es remoto y pide iniciar sesión, empieza el inicio de sesión de TASK-035; la vista de la acción pasa a la fase `signin` con la URL de inicio, el panel abre esa pestaña una vez y muestra "Inicia sesión…" con un botón para abrirla otra vez. El motor espera a que termine (como mucho los 10 minutos de vida del inicio), vuelve a probar y devuelve a la IA "Connector … is added and works" con la lista de herramientas, como resultado externo (fuente "connector <nombre>"). Si la persona no termina, la IA recibe un error que dice que el conector quedó añadido sin conectar y que no lo vuelva a proponer salvo que se lo pidan.

**Instalar es idempotente**: si el motor se reinicia en medio, la reconciliación (`Status`) devuelve "no aplicado" y la acción se repite sin duplicar el conector (`sameConnector`).

**La tarjeta** dice para qué lo quiere la IA, el servicio, quién lo publica, si está revisado (catálogo) o no (registro, URL o comando de la IA), qué datos ve, la URL o el comando exacto y el paquete de donde sale, la documentación, los campos que pide (los secretos como contraseña) y, si no está revisado o corre en el equipo, un aviso. No entra en "Aprobar todo": un paso con una propuesta y otras acciones muestra la tarjeta aparte.

**El catálogo pasa al motor** (`engine/internal/connectors/catalog.json`, embebido): una sola lista para el panel y para `mcp_search`. El panel la pide con `mcp.catalog` (solo desde el panel); las entradas de desarrollo (`devCatalog`, ADR-0037) se siguen sumando en la extensión. Cambiar la lista sigue exigiendo una versión publicada (ahora del motor) y la revisión de términos de ADR-0037.

**Instrucciones**: la línea de MCP dice que, si ningún conector sirve, la IA busca con `mcp_search` y ofrece con `mcp_propose`, que la persona aprueba e inicia sesión y luego sigue, y que no hay archivo de configuración que editar.

**Registro del motor**: los nombres de conectores van con `%q` en todos los mensajes de `internal/mcp` y del servicio; la URL, el comando y los valores no se escriben. `--mcp-registry <url|off>` (o `AGENTD_MCP_REGISTRY`) cambia o apaga el registro; las pruebas del servicio lo apagan.

**Alternativas descartadas**:

- Que `mcp_propose` guarde el conector y la persona lo active después en Conectores: la tarea se cortaba y había que volver a pedirla, que es lo que falló en la beta.
- Aprobar con `runs.decide` como cualquier acción: un script de contenido comprometido (la página del chat) podría aprobar un conector; con `runs.approve_connector` solo desde el panel no puede.
- Dejar que la IA pase la clave en `mcp_propose`: la clave quedaría en la conversación del proveedor.
- Consultar el registro al arrancar o mostrarlo en el panel: más tráfico y más superficie; solo se consulta cuando la IA busca.
- Un argumento `transport` en `mcp_propose`: el cliente ya cae al HTTP+SSE antiguo si el servidor no habla streamable HTTP (ADR-0036); quitarlo ahorra bytes del primer mensaje.

## Consecuencias

- Extensión 0.28.0; API nueva (`runs.approve_connector`, `mcp.catalog`, `Effect.connector`); sin cambio de esquema ni de `ipc.ProtocolVersion`.
- Primer mensaje: 11324 bytes (+613 sobre TASK-054: `mcp_search` ~150, `mcp_propose` ~320 y la frase de las instrucciones ~140). Tarjeta del protocolo: 577 bytes (la lista de herramientas va separada por espacios para seguir bajo 600). Como todo cambio de instrucciones, llega a un chat abierto solo con `fresh_conversation` (ADR-0018).
- El registro oficial trae muchos servidores sin revisar; por eso se marcan "NOT reviewed" para la IA y "No revisado" en la tarjeta, y un conector local siempre muestra el comando exacto.
- Límite conocido: un servidor del registro que solo publica imágenes OCI o binarios, o cuya URL lleva plantillas (`{tenant}`), no se puede proponer por `id`; la IA puede ofrecer la URL o el comando a mano.
