# TASK-091: Protocolo v4, enfocado a código

- Estado: Pendiente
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

- [ ] `cd engine && go test -count=1 ./internal/protocol/ ./internal/run/ ./internal/service/` en verde.
- [ ] `TestFirstMessageSize` mide ≤ 7168 bytes y falla si se pasa.
- [ ] Una respuesta en prosa a un mensaje con marca cierra el ciclo (prueba en `internal/run`).
- [ ] Una respuesta con un bloque ```json con una herramienta inexistente recibe la corrección, no el cierre.
- [ ] Un `apply_patch` con `content_block` escribe el archivo byte a byte (prueba existente adaptada).
- [ ] La tarjeta del protocolo mide menos de 600 bytes y nombra todas las herramientas.

## Evidencia

## Notas

- Riesgo conocido: con "prosa = final", una IA que escriba "voy a mirar ese archivo" a mitad cierra el ciclo. Es el precio de quitar `@final`, y a cambio ese caso ya no gasta un mensaje en corregir. La tarjeta debe decirlo con una frase clara: *cualquier respuesta sin bloque de llamadas termina el trabajo*.
- Medir el primer mensaje antes y después de cada recorte y anotarlo: es el criterio del reenfoque.
