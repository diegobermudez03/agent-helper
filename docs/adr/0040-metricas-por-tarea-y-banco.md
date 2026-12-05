# ADR-0040: Métricas por tarea y banco de pruebas del protocolo

- Fecha: 2026-12-05
- Estado: Aceptada (diseño de Claude dentro del alcance de TASK-048). Aplica ADR-0039 (primero medir).

## Contexto

La beta del protocolo v2 (2026-12-05) solo dejó lo que cada IA contó de sí misma. Para decidir el protocolo v3 (TASK-049 a 051) y los topes por sitio y plan hacen falta números comparables: cuántos mensajes del cupo gasta cada tarea, cuántos se pierden en errores de formato, recordatorios y notas, cuántos bytes viajan y cuántas veces cambia de conversación. El motor ya guardaba pasos, acciones y traspasos, pero no el texto enviado (`pending_prompt` se sobrescribe), ni el código de los errores de formato, ni si una acción esperó al usuario, ni el plan.

## Decisión

**Qué guarda el motor** (esquema 15):

- `exchanges`: un registro por mensaje del motor a un chat web, con el sitio y el plan al que fue, bytes enviados y recibidos y si el chat respondió (`reply`) o el sitio lo rechazó por largo (`too_long`). Se escribe en la misma transacción que la respuesta (`SetReply`) o que el rechazo (`MessageTooLong`). En un cambio de sitio (ADR-0034), el mensaje cuenta para el sitio nuevo.
- `steps.code`: el código del error de formato (`protocol.Code`).
- `actions.approval`: `asked`, `approved` o `rejected` cuando la acción esperó al usuario. Las de antes con propuesta y sin aprobación automática quedan como `asked`.
- `runs.paid_plan`: el plan que dijo el usuario (ya llegaba en `runs.start` y `runs.new_conversation` para el tope de conversación, ADR-0026). En un cambio de sitio, el del sitio nuevo.
- Viajan en el archivo de proyecto (ADR-0038) como campos opcionales: el formato sigue en la versión 1.

**Qué se muestra:** `metrics.get` (solo el panel) y `agentd stats [--project <id>] [--json]` dan lo mismo, armado por `engine/internal/metrics`: una fila por tarea y totales por sitio y plan, en JSON y en tablas Markdown. Una tarea cuenta para el sitio y el plan de su primer mensaje; si siguió en otro sitio, la fila los nombra todos. Mensajes = mensajes con respuesta (en modelos locales, sus pasos). Los motivos salen como código (`contract`, `limit_steps`), nunca su texto. Nada lleva pedidos, respuestas, nombres de proyectos o archivos ni rutas: las mismas reglas que el informe para soporte (ADR-0030). Panel → Ayuda → "Copiar métricas" copia las del proyecto abierto.

**Banco:** ocho tareas con resultado comprobable (`scripts/bench.mjs`, guía en `docs/validacion/banco-protocolo.md`): resumir un PDF, cambiar celdas de un Excel con un script, crear una presentación, corregir un fallo hasta pasar su prueba, renombrar un símbolo en ocho archivos, levantar un servidor y probarlo por HTTP, usar un conector y una tarea larga que obliga a cambiar de conversación y termina con un dato del principio. La carpeta se genera (archivos inventados, iguales cada vez) y está en `kit/practica/banco`. Un verificador da cada tarea por buena o dice qué falla, sin depender de lo que la IA cuente. Las mediciones de Juan Diego van a `docs/validacion/resultados/`.

**Tamaño del primer mensaje:** 8110 bytes con el protocolo v2 (instrucciones 2354, equipo 678, herramientas 5078). `TestFirstMessageSize` falla si cambia más de un 10 % sin actualizar el número: todo cambio del protocolo debe decir cuánto cuesta.

## Alternativas descartadas

- Derivar los bytes de los pasos guardados: el texto enviado no se guarda (sería mucho texto por tarea) y la respuesta guardada se recorta.
- Contar la tarea en todos los sitios por los que pasó: duplica tareas en los totales. Se cuenta en el primero y la fila nombra los demás.
- Telemetría que envíe las métricas: no hay receptor ni decisión (D6); las copia la persona.

## Consecuencias

- Las tareas anteriores al esquema 15 no tienen bytes ni códigos de error ("unknown"); sus mensajes se cuentan por sus pasos.
- Una columna o tabla nueva de métricas debe sumarse al archivo de proyecto, como las demás (ADR-0038).
- La línea base del v2 y cada medición del v3 se comparan con el mismo banco; si el banco cambia, las mediciones anteriores dejan de ser comparables y hay que decirlo en los resultados.
