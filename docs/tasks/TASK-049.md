# TASK-049: Protocolo v3, formato de respuesta sin JSON para textos largos

- Estado: Hecha (prueba en los sitios reales y banco frente a la línea base v2: Juan Diego)
- Fase: F3-P
- Depende de: TASK-048
- Modelo sugerido: Opus, esfuerzo alto

## Objetivo

Que un error de formato deje de costar un mensaje del chat. En la beta, cerrar una tarea con una respuesta larga dentro de `{"type":"final","text":"…"}` falló tres pasos seguidos en Gemini, y ChatGPT gratis mandó dos objetos JSON en una respuesta. ADR-0039.

## Alcance

- Contrato v3 (marca `[agent-helper:3 …]`):
  - Llamadas: un bloque ` ```json ` con `{"type":"tool_calls","calls":[…]}`, como hoy.
  - Respuesta final: texto Markdown libre dentro de un bloque delimitado que admite cercas de código anidadas (por ejemplo `~~~~final … ~~~~`), sin escapar nada.
  - Memoria: bloque aparte (`~~~~memory`), opcional.
  - Contenido largo de `apply_patch` (`content`, `old_text`, `new_text`): bloques con nombre que el JSON referencia (`"content_block":"b1"`), para no escapar un archivo entero dentro de una cadena.
  - El formato v2 se sigue aceptando: tareas en curso y guiones existentes no cambian.
- Lector tolerante, sin gastar mensaje:
  - Varios objetos `tool_calls` en una respuesta se unen en orden (hasta el máximo de llamadas).
  - Reparaciones seguras de JSON: saltos de línea sin escapar dentro de cadenas, coma final, cerca sin cerrar con el objeto completo.
  - Texto alrededor del bloque se ignora, como hoy. Un objeto cortado sigue siendo error: los fragmentos nunca se ejecutan.
  - Una respuesta con llamadas y además un final se trata como llamadas (el final llegará después).
- Adaptadores (`content/adapters.js`): `messageText` devuelve los bloques con su etiqueta en ChatGPT, Gemini y DeepSeek; el sitio de pruebas reconoce cercas `~~~~`.
- Instrucciones (`run/prompt.go`): contrato nuevo con un ejemplo de cada forma. Decidir el delimitador con una prueba en los sitios reales antes de fijarlo (Juan Diego: pegar tres respuestas de ejemplo en cada chat y ver que el panel las lee).
- ADR-0018 se actualiza con el formato v3.

## Criterios de aceptación

- [x] Pruebas de `internal/protocol`: final con comillas, barras invertidas, cercas de código y tablas llega intacto; dos objetos `tool_calls` se unen; un objeto cortado se rechaza; v2 sigue pasando.
- [x] `apply_patch` crea un archivo de 300 líneas con comillas y `\n` literales desde un bloque con nombre, idéntico byte a byte.
- [x] E2E en el sitio de pruebas con guiones v3 en las variantes de ChatGPT, Gemini y DeepSeek (`E2E_ONLY=v3`).
- [ ] Banco de TASK-048: los errores de formato por tarea bajan frente a la línea base v2 en los sitios reales (Juan Diego).

## Evidencia

2026-12-05, macOS 26.1 arm64. Formato en ADR-0018, sección "Protocolo v3: bloques".

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo en verde.
  - `internal/protocol` (`v3_test.go`): `TestV3Final` (bloque `@final` con comillas, barras, `\n` literales, tablas y cercas ``` y ~~~ dentro, llega idéntico; etiqueta en la cerca; ``` por fuera y por dentro; memoria; final sin cerrar), `TestV3ToolCalls` (dos objetos se unen en orden, el máximo cuenta sobre la unión, un objeto cortado se rechaza aunque haya un final, llamadas más final cuentan como llamadas, un JSON de ejemplo dentro del final no es una llamada, reparaciones de salto de línea, coma final y barra invertida, comillas sin escapar no se reparan), `TestV3NamedBlocks` (archivo de 300 líneas idéntico byte a byte, edits con bloques, bloque inexistente, sin cerrar, repetido, campo y bloque a la vez), `TestMemoryOnly`, `TestV3Notes`. Las pruebas v2 siguen pasando (salvo "llamadas y final", que ahora es llamadas por diseño).
  - `internal/run` (`v3_test.go`): `TestV3Cycle` crea con `apply_patch` real un archivo de 300 líneas desde `@b1` idéntico byte a byte, ejecuta dos objetos `tool_calls` de una respuesta, cierra con `@final` y, tras el recordatorio de memoria, acepta solo el bloque `@memory` conservando la respuesta final; luego edita con `old_text_block`/`new_text_block`. `TestV3UnclosedBlockWritesNothing`: un bloque con nombre sin cerrar no escribe nada y gasta una corrección con código `unclosed_block`. `TestTestsiteScriptsFollowContract` incluye `testsite/scripts/v3.json`.
  - `TestFirstMessageSize`: 8884 bytes (v2: 8110). Costo: +774 bytes (~190 tokens) por conversación.
- `cd desktop && go test -race .` y `pnpm exec tsc --noEmit`: en verde.
- `E2E_ONLY=v3 node scripts/extension-e2e.mjs` (~1 min): en las variantes C (ChatGPT), G (Gemini) y D (DeepSeek), tres mensajes y cero correcciones; `notes.md` (comillas, `C:\Users`, `\n` literal, dos líneas vacías seguidas, cercas ``` y ~~~) idéntico byte a byte; respuesta final intacta y con formato en el panel; memoria guardada. Captura `33-v3`.
- Batería E2E completa (`caffeinate -i node scripts/extension-e2e.mjs`, con `v3` incluido): `extension e2e: passed`, 1048 comprobaciones, sin fallos.

Pendiente de Juan Diego: `docs/validacion/protocolo-v3-sitios.md` (que cada chat real muestre los bloques y la extensión los lea intactos; fija el delimitador) y el banco frente a la línea base v2 (que se mide con el commit `6dc3c0f`, ver `docs/validacion/banco-protocolo.md`).

## Notas

- El texto que ve la IA cambia: llega a un chat abierto solo con `fresh_conversation`.
- Riesgo a comprobar pronto: algunos chats convierten `~~~~` en un bloque de código sin conservar la etiqueta. Si pasa, la etiqueta va como primera línea dentro del bloque.
- Decisión tomada: la etiqueta va siempre en la primera línea de dentro (sobrevive aunque el sitio pierda el lenguaje del bloque); la cerca con etiqueta también se acepta. El lector acepta tildes y acentos graves de cualquier largo; las instrucciones piden cuatro tildes.
- `ipc.ProtocolVersion` pasa a 3 y la extensión a 0.23.0: una extensión 0.22.0 no reconoce las marcas `:3` ni conserva los bloques al leer la página.
- Tras el recordatorio de memoria basta el bloque `@memory`: la respuesta final se conserva (antes había que repetirla entera, el doble de texto de salida).
