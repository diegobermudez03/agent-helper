# TASK-091: Protocolo v4, enfocado a código

- Estado: Hecha
- Fase: F7
- Depende de: TASK-090
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Reescribir el contrato con la IA: la respuesta final es prosa, el prompt se escribe para trabajo en bases de código y el primer mensaje baja de 12 539 a **7 KB o menos**.

## Alcance

**Contrato**
- Dos formas de respuesta, no tres: un bloque ```json con llamadas, o **cualquier otra cosa**, que se lee como respuesta final y cierra el ciclo.
- Fuera `@final`, `@memory`, `@title` y `@notes` del prompt y de `internal/protocol` (`bareSections`, el escáner de secciones sueltas y las pruebas que los cubren).
- Se conservan los bloques de cuatro tildes para **argumentos largos** (`content_block`, `old_text_block`, `new_text_block`): son lo que deja escribir archivos byte a byte.
- `ipc.ProtocolVersion = 4`; la marca pasa a `[agent-helper:4 run=… step=…]`.

**Mensajes del motor**
- Cada mensaje empieza con una línea de aviso en español para la persona ("mensaje automático de Agent Helper; no hace falta leerlo"), antes de la marca.
- Primer mensaje: aviso, marca, instrucciones, descripción del equipo, carpeta y su mapa, herramientas y el pedido del usuario.
- Mensajes siguientes: aviso, marca, resultados y tarjeta corta del protocolo.
- Las reglas de mensajes sin marca (la persona conversando) se conservan y se acortan: fuera de los mensajes con marca, la IA conversa normal.

**Recorte del prompt**
- Instrucciones reescritas para código: orientarse en el repositorio, leer lo justo, `search_files` y `find_files` antes de leer entero, parchear con `old_text` exacto, correr y probar con `run_command`.
- Descripciones de herramientas cortas. Las de documentos, HTTP y MCP se reducen a una línea.
- Fuera los topes de memoria, las frases de traspaso y las de conversación nueva.
- `ProtocolCard` se reescribe para el contrato nuevo y sigue por debajo de 600 bytes.
- `RecoveryFeedback` se queda solo para el caso "pidió una herramienta que no existe": una respuesta sin bloque ya no es un error, es el final.

**Medición**
- `TestFirstMessageSize` se actualiza con el número nuevo y con el techo de 7 KB.
- El comentario de esa prueba recoge de dónde sale cada recorte.

## Criterios de aceptación

- [x] `cd engine && go test -count=1 ./internal/protocol/ ./internal/run/ ./internal/service/` en verde.
- [x] `TestFirstMessageSize` mide ≤ 7168 bytes y falla si se pasa (7003 bytes; la comprobación del techo es aparte de la del ±10 %).
- [x] Una respuesta en prosa a un mensaje con marca cierra el ciclo (`TestV4Final` en `internal/protocol`, `TestV4Cycle` y `TestProtocolCardAndRecoveryOnce` en `internal/run`).
- [x] Una respuesta con un bloque ```json con una herramienta inexistente recibe la corrección, no el cierre (`TestProtocolCardAndRecoveryOnce`, `TestRecoveryOncePerRun`).
- [x] Un `apply_patch` con `content_block` escribe el archivo byte a byte (`TestV4Cycle`, 300 líneas idénticas).
- [x] La tarjeta del protocolo mide menos de 600 bytes y nombra todas las herramientas (489 bytes medidos, con dos herramientas de prueba de más).

## Evidencia

Windows 11, 2026-12-12.

- `cd engine && go test ./... && go vet ./... && gofmt -l .`: los 22 paquetes en verde, `vet` y `gofmt` sin salida.
- `go test ./internal/service/ -run TestFirstMessageSize -v`: **first message: 7003 bytes (computer 143, tools 3352, rest 3508)**. Antes: 10 395 (6511 + 3741). **−3392 bytes, −33 %**, por debajo del techo de 7168.
  - Catálogo de herramientas: 6511 → 3352 (−3159). Cada herramienta se presenta con `tools.Definition.Brief` (una línea); `help {"tool":"<name>"}` sigue dando la descripción completa.
  - Instrucciones: −233 netos. Fuera el bloque `@final` con su ejemplo, los topes de memoria y las frases de traspaso; la regla de rechazos se acortó; entraron la regla de "cualquier otra respuesta termina", la de orientarse en el repositorio antes de leer y la de construir y probar tras cambiar código. El mensaje gana además la línea de la carpeta de trabajo (antes no estaba).
- Ciclo completo con el modelo simulado: `go run ./cmd/agentd run --db <tmp>\x.db --folder <tmp>\proj --home - --script <guion> --approve yes "arregla add"` → `list_dir` + `read_files` en un paso, `apply_patch` aprobado, y la tercera respuesta, en prosa y sin ninguna etiqueta, cierra el ciclo (`state: completed`, `final answer: Listo: \`add\` ahora suma…`). `main.go` queda con `a + b`.
- Tarjeta del protocolo medida en una ejecución de prueba: 489 bytes.

## Cómo quedó

- `protocol.ChatVersion = 4` (constante nueva) arma `markerPrefix` y la expresión regular de la marca. **No se tocó `ipc.ProtocolVersion`**, que ya estaba en 5 por TASK-090 y es la del canal motor ↔ clientes: la ficha pedía `ipc.ProtocolVersion = 4`, pero habría bajado una versión del canal que no cambia en esta tarea. Las marcas 2 y 3 ya no se aceptan.
- `ParseText` busca objetos `{"type":"tool_calls"}`; si no hay ninguno, la respuesta entera es la final. Fuera `bareSections`, `titleOf`, `CleanTitle`, `MemoryOnly`, `ParseNotes`, `ModelTurn.Memory`, `ModelTurn.Title`, `MaxMemoryBytes`, `CodeMemoryTooLong`, `CodeNoFinal` y el paquete `internal/memsec`. En `blocks.go` ya no hay etiquetas reservadas: `@<nombre>` es siempre el texto de un argumento.
- Dos tolerancias que no están en las instrucciones y evitan el peor caso:
  - Un objeto con `calls` o `tool` y sin `"type":"tool_calls"` recibe una corrección en vez de darse por respuesta final: cerrar el ciclo en silencio costaría la tarea, y la corrección cuesta un mensaje.
  - Una respuesta que es exactamente un `{"type":"final","text":…}` y nada más se acepta con su texto (guiones y modelos locales lo escriben); el mismo objeto dentro de prosa es parte de la respuesta.
- `scanBlocks` quita del texto que se escanea las cercas con lenguaje que no sea `json`: un ejemplo del protocolo dentro de la respuesta final no debe ejecutarse.
- `RecoveryFeedback` se manda solo por herramienta inexistente (`lostProtocol` ya no mira `CodeNoJSON`).
- Cada mensaje del motor empieza con `protocol.Notice` (español, para la persona) y luego la marca. El primer mensaje ordena: aviso, marca, instrucciones, equipo, carpeta y su mapa, herramientas, pedido del usuario (`run.WebEnv`).
- `TestBackgroundProcessThroughTheLoop` esperaba 600 ms a que saliera un proceso y fallaba con la máquina cargada; ahora vuelve a preguntar hasta ver el aviso.

## Notas

- Riesgo conocido: con "prosa = final", una IA que escriba "voy a mirar ese archivo" a mitad cierra el ciclo. Es el precio de quitar `@final`, y a cambio ese caso ya no gasta un mensaje en corregir. La tarjeta lo dice: *Any other reply is your final answer and ends the task*, y las instrucciones añaden la frase "never narrate between calls". Queda por ver con chats reales (TASK-094) si basta.
- Pendiente para TASK-093: el guion `testsite/scripts/v3.json` sigue escribiendo la respuesta final con un bloque `@final`; en v4 eso ya no es una etiqueta, solo prosa que cierra el ciclo, así que el guion pasa igual. `testsite/scripts/default.json` sí se corrigió (llevaba `memory`, que ya no existe y rompía `TestTestsiteScriptsFollowContract`).
- Medir el primer mensaje antes y después de cada recorte y anotarlo: es el criterio del reenfoque.
