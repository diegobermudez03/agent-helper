# TASK-049: Protocolo v3, formato de respuesta sin JSON para textos largos

- Estado: Pendiente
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

- [ ] Pruebas de `internal/protocol`: final con comillas, barras invertidas, cercas de código y tablas llega intacto; dos objetos `tool_calls` se unen; un objeto cortado se rechaza; v2 sigue pasando.
- [ ] `apply_patch` crea un archivo de 300 líneas con comillas y `\n` literales desde un bloque con nombre, idéntico byte a byte.
- [ ] E2E en el sitio de pruebas con guiones v3 en las variantes de ChatGPT, Gemini y DeepSeek (`E2E_ONLY=v3`).
- [ ] Banco de TASK-048: los errores de formato por tarea bajan frente a la línea base v2 en los sitios reales (Juan Diego).

## Evidencia

## Notas

- El texto que ve la IA cambia: llega a un chat abierto solo con `fresh_conversation`.
- Riesgo a comprobar pronto: algunos chats convierten `~~~~` en un bloque de código sin conservar la etiqueta. Si pasa, la etiqueta va como primera línea dentro del bloque.
