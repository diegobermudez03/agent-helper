# TASK-013: Sesión asistida en el motor

- Estado: Pendiente
- Fase: F2
- Depende de: TASK-010
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que una ejecución avance con la conversación en el chat del proveedor y el usuario enviando cada mensaje (ADR-0011). La extensión implementa `model.Exchange`: recibe el texto a insertar y devuelve la respuesta del chat.

## Alcance

- Proveedor `assisted:<sitio>` (p. ej. `assisted:chatgpt`) en la API de ADR-0008, construido sobre `model.Manual`.
- Estado de ejecución "esperando respuesta del chat" con el texto a insertar; métodos para que la extensión lo lea (`runs.pending` o en `runs.get`) y entregue la respuesta (`runs.reply`). Sobrevive a reinicios (sin estado en memoria que se pierda).
- Prompt inicial pensado para chats web: corto, contrato claro, herramientas base; los siguientes solo traen resultados o corrección (ya lo hace el adaptador manual).
- Resumen del proyecto para empezar en otro chat (texto que se pega como primer mensaje).
- Revisar si conviene una notificación empujada (ADR-0008 lo dejó abierto) o si la extensión consulta.

## Criterios de aceptación

- [ ] Prueba por el socket: iniciar una ejecución asistida, leer el texto a insertar, entregar respuestas (incluida una inválida que produce corrección), aprobar un parche y terminar.
- [ ] Reiniciar el motor mientras espera respuesta no pierde el texto pendiente.
- [ ] Cancelar mientras espera respuesta.

## Evidencia

## Notas
