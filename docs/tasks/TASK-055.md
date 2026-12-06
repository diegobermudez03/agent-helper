# TASK-055: La IA propone un conector y sigue en el mismo ciclo

- Estado: Hecha (prueba real con un conector del catálogo: Juan Diego)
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

- [x] Pruebas del servicio: proponer, aprobar y usar un conector remoto del servidor de prueba con OAuth en un solo ciclo; rechazar devuelve `denied`; proponer tras leer un PDF pide aprobación en "Sin preguntar".
- [x] E2E (`E2E_ONLY=propose`): el guion pide el conector, el usuario pulsa Conectar y Autorizar, y la IA llama a una herramienta del conector en el paso siguiente.
- [x] El registro del motor no guarda la URL ni el comando sin comillas (`%q`), y el informe de soporte no los lleva.
- [ ] Prueba real de Juan Diego con un conector remoto del catálogo.

## Evidencia

Diseño en ADR-0041. Extensión 0.28.0; API nueva (`runs.approve_connector`, `mcp.catalog`, `Effect.connector`); sin cambio de esquema ni de `ipc.ProtocolVersion`.

- `cd engine && go test -race ./...` en verde (2026-12-06). Nuevas: `internal/connectors` (`TestBuiltinCatalog`, `TestPlanFromRegistry`, `TestNames`, `TestPrepare`) y `internal/service`:
  - `TestProposeConnectorSameCycle`: la IA busca, propone una entrada del catálogo que apunta al servidor de prueba con OAuth; `runs.decide` y `runs.decide_all` no pueden aprobarla; `runs.approve_connector` la aprueba, la vista pasa a `signin` con la URL de inicio, el inicio termina, la IA recibe la lista de herramientas y llama a una en el mismo ciclo. El registro del motor y el informe de soporte no llevan la URL ni el comando.
  - `TestProposeConnectorRejected`: rechazar devuelve `denied` con el motivo y no guarda nada; una cabecera obligatoria sin valor no se aprueba.
  - `TestProposeConnectorGuardAndSecret`: tras leer un PDF en "Sin preguntar", la propuesta pide aprobación; la clave escrita en la tarjeta llega al servidor local como variable de entorno, va al llavero y nunca aparece en la vista de la ejecución.
  - `TestSearchAndProposeFromRegistry`: registro simulado, plan de npm, consulta con una ruta rechazada y `mcp.catalog`.
- `cd desktop && go test -race . && cd frontend && pnpm exec tsc --noEmit` en verde (bindings regenerados).
- `E2E_ONLY=propose node scripts/extension-e2e.mjs` en verde (~40 s): el guion propone el servidor de prueba por URL, la tarjeta dice "No revisado", no entra en "Aprobar todo", el script de contenido recibe `not_allowed` si intenta `runs.approve_connector`, el usuario pulsa Conectar y Autorizar, la IA llama a `echo` en el paso siguiente; luego propone un servidor local que pide `NOTAS_TOKEN`: el campo es de contraseña, sin valor dice "Falta NOTAS_TOKEN.", con valor el servidor la recibe y la IA no la ve. Capturas 44, 45 y 46 revisadas.
- Regresiones en Chrome real: `E2E_ONLY=catalog`, `mcp`, `mcpremote` y `batch` en verde, y la batería completa `node scripts/extension-e2e.mjs` en verde (1224 comprobaciones).
- Coste en el chat: primer mensaje 11324 bytes (+613, +5,7 %); tarjeta del protocolo 577 bytes.

Pendiente de Juan Diego: pedir en un chat real una tarea que necesite un conector remoto del catálogo (p. ej. Notion o Linear) y comprobar que la IA lo busca, lo propone, se inicia sesión y la tarea sigue.

## Notas

- Consultar el registro oficial es una petición a internet desde el motor: se hace solo cuando la IA llama a `mcp_search` y cuenta como lectura de contenido externo.
