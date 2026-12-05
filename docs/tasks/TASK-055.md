# TASK-055: La IA propone un conector y sigue en el mismo ciclo

- Estado: Pendiente
- Fase: F3-P
- Depende de: TASK-050
- Modelo sugerido: Opus, esfuerzo alto

## Objetivo

Que "conéctate con Canva y haz la presentación" funcione como un solo pedido: la IA busca el conector, lo propone, el usuario aprueba e inicia sesión, y la tarea sigue. En la beta, una IA inventó un archivo de configuración y otra dijo que no podía. ADR-0039 (amplía ADR-0022 y ADR-0036).

## Alcance

- `mcp_search {query}`: busca en el catálogo de la extensión (ADR-0037) y en el registro oficial de MCP por HTTP; devuelve nombre, quién lo publica, tipo (remoto o local) y qué pide (inicio de sesión, clave).
- `mcp_propose {catalog_id | url | command}`: no instala nada. Deja una acción esperando con una tarjeta en el panel: qué servicio es, quién lo publica, qué datos verá y qué se va a ejecutar. Botones "Conectar" y "Rechazar".
- Al aprobar: el motor guarda el conector, abre el inicio de sesión si hace falta (flujo de TASK-035), lo prueba y devuelve a la IA el resultado con la lista de herramientas, en el mismo ciclo. Si pide una clave, el panel la pide en un campo y va al llavero; la IA nunca la ve.
- Seguridad:
  - Es una acción con `Guard: true`: tras leer contenido externo pide aprobación manual en cualquier modo, y ningún modo de permisos la aprueba sola.
  - Un conector local (`command`) es ejecutar código en el equipo: la tarjeta muestra el comando exacto y de dónde sale el paquete; los del catálogo se marcan como revisados y el resto como no revisados.
  - URL y redirecciones pasan por `mcp.CheckURL`.
- Instrucciones: una línea que dice cómo se añaden conectores (propón, el usuario aprueba) y que no hay archivo de configuración que editar.

## Criterios de aceptación

- [ ] Pruebas del servicio: proponer, aprobar y usar un conector remoto del servidor de prueba con OAuth en un solo ciclo; rechazar devuelve `denied`; proponer tras leer un PDF pide aprobación en "Sin preguntar".
- [ ] E2E (`E2E_ONLY=propose`): el guion pide el conector, el usuario pulsa Conectar y Autorizar, y la IA llama a una herramienta del conector en el paso siguiente.
- [ ] El registro del motor no guarda la URL ni el comando sin comillas (`%q`), y el informe de soporte no los lleva.
- [ ] Prueba real de Juan Diego con un conector remoto del catálogo.

## Evidencia

## Notas

- Consultar el registro oficial es una petición a internet desde el motor: se hace solo cuando la IA llama a `mcp_search` y cuenta como lectura de contenido externo.
