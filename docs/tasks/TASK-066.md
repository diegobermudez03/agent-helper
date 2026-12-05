# TASK-066: Segunda beta del protocolo con el banco de pruebas

- Estado: Pendiente
- Fase: F3-P
- Depende de: TASK-049, TASK-050, TASK-051, TASK-053 (mínimo); mejor también TASK-052, 054 y 055
- Modelo sugerido: Opus, esfuerzo medio (análisis); la ejecución es de Juan Diego

## Objetivo

Comprobar con las mismas ocho tareas y las mismas métricas si el protocolo v3 arregla lo que falló en la primera beta, sobre todo en los planes gratuitos, antes de sentar a personas no técnicas (TASK-017).

## Alcance

- Juan Diego corre el banco de TASK-048 en ChatGPT gratis, ChatGPT de pago, Gemini gratis y Gemini de pago, con el protocolo v3, en una carpeta de prueba que no sea de trabajo.
- Además de las ocho tareas, la pregunta abierta de la primera beta en un chat por plan, para comparar el feedback cualitativo.
- Claude analiza métricas y transcripciones: por tarea y plan, si terminó, mensajes, errores de formato, traspasos, aprobaciones; qué cambió frente a la línea base v2; qué sigue fallando y por qué.
- Resultado en `docs/validacion/resultados/` y, si hace falta, fichas nuevas.

## Criterios de aceptación

- [ ] Tabla de resultados v2 contra v3 por tarea y plan.
- [ ] Criterio de salida hacia TASK-017: en al menos un plan gratuito, seis de las ocho tareas terminan sin intervención fuera de las aprobaciones, con menos de un error de formato por tarea de media.
- [ ] Si no se cumple, la auditoría se actualiza con la causa medida y con la recomendación sobre D8 (a quién se le vende primero).

## Evidencia

## Notas

- Las transcripciones no se suben al repositorio si citan archivos del equipo: solo métricas y un resumen (aprendizaje del 2026-12-05).
