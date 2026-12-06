# ADR-0037: Catálogo de conectores dentro de la extensión

- Fecha: 2026-12-05
- Estado: Aceptada (diseño de Claude dentro del alcance de TASK-036). Amplía ADR-0022 y ADR-0036. Actualizada por ADR-0041: desde TASK-055 la lista vive en el motor (`engine/internal/connectors/catalog.json`) y el panel la pide con `mcp.catalog`; las entradas de desarrollo siguen en la extensión.

## Contexto

Con TASK-035 una persona puede conectar un servicio remoto, pero tiene que conocer su URL y pegarla. Una persona no técnica no sabe cuál es. Hacía falta una lista para elegir, sin servidor propio (ADR-0003) y sin activar nada por defecto.

## Decisión

- **La lista vive en la extensión** (`sidepanel/catalog.js`, `self.AHCatalog`): no se descarga de ningún sitio, así que cambiarla es publicar una versión de la extensión y nadie puede alterarla desde fuera.
- Cada entrada: `name` (el nombre del conector en el motor, que ve la IA), `title`, `publisher`, `summary`, `sees` (qué datos ve la IA), `docs`, `kind` (`remote` o `local`) y qué pide (`needs`: `login`, `none`, `token`, `uv` o `node`). Los remotos van primero; los locales, marcados "en tu equipo" con lo que necesitan.
- **Añadir** usa la misma ruta que el formulario manual (`mcp.save` y luego `mcp.test`). Si la entrada no pide nada a mano (inicio de sesión, sin cuenta o local sin datos) se guarda directo y la tarjeta ofrece Conectar. Si pide un token, abre el formulario ya lleno con la cabecera secreta vacía (va al llavero, ADR-0036). Una entrada ya añadida (mismo nombre) no se ofrece otra vez.
- **Ninguno viene activado**; el catálogo solo aparece al pulsar "Catálogo de conectores". El uso de cada conector sigue sujeto al modo de permisos del proyecto (ADR-0021).
- Una entrada solo se incluye tras revisar los términos y la licencia del publicador. **La lista inicial la aprueba Juan Diego antes de publicar**: las URL y descripciones salen de la documentación pública de cada servicio y no se probaron contra el servicio real.
- **Entradas de desarrollo**: `chrome.storage.local.devCatalog` suma entradas a la lista. Solo la extensión puede escribir ahí; sirve para que la prueba E2E apunte al servidor de prueba. Un usuario normal nunca la tiene.
- Alternativa descartada: descargar el catálogo de un servidor propio (sin receptor, ADR-0003) o de GitHub (permitiría cambiar lo que el usuario ve sin pasar por una versión).

## Consecuencias

- Extensión 0.20.0; sin cambios en el motor, la API ni el esquema.
- Cada conector nuevo del catálogo es un commit pequeño a `catalog.js` más su revisión de términos.
- Límite conocido: los servicios sin registro dinámico de OAuth (p. ej. GitHub) no están porque aún no se pueden conectar (ADR-0036).

## Actualización 2026-12-06 (TASK-057)

- **Entradas de oficina**: Canva, Trello, Todoist y Miro, tras la investigación de `docs/research/conectores-oficina.md`. El criterio de entrada es: servidor oficial del publicador, registro dinámico de OAuth (el motor no puede usar servicios que exigen crear una app) y uso posible con una cuenta personal o gratuita. Anunciar registro dinámico no basta (Dropbox solo lo acepta para una lista de clientes): cada entrada nueva queda pendiente de una conexión real.
- **"Aún no disponible"** (`engine/internal/connectors/unavailable.json`): un servicio muy pedido que no cumple el criterio se lista con su motivo en vez de callarlo. Campos: `name`, `title`, `publisher`, `reason` (para el panel), `note` (para la IA, en inglés), `docs`, `keywords`.
  - `mcp_search` lo devuelve como `NOT AVAILABLE` y pide no prometerlo.
  - `mcp_propose` lo rechaza con el motivo.
  - `mcp.catalog` lo trae en `unavailable`; el panel lo muestra al final del catálogo, sin botón de añadir. Un motor anterior no lo manda y el panel no muestra la sección.
- Las palabras de menos de tres letras no cuentan en la búsqueda del catálogo ("de", "an" coincidían con casi todo).
- Extensión 0.30.0. Sin cambio de esquema, de `ipc.ProtocolVersion` ni del texto de las instrucciones.
