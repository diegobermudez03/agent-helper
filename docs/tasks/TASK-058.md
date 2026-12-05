# TASK-058: Memoria por secciones y traspaso con estado del motor

- Estado: Pendiente
- Fase: F3-P
- Depende de: TASK-050
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que cambiar de conversación no obligue a releer lo ya leído ni dependa solo del resumen que escribe la IA. La beta lo señaló en las cuatro pruebas. Amplía ADR-0026.

## Alcance

- **Memoria por secciones**: la respuesta final puede traer solo las secciones que cambian (`Goal`, `State`, `Decisions`, `Next steps`); el motor conserva las demás. `Decisions` solo crece o se corrige de forma explícita: una actualización que la deja más corta de lo que estaba pide confirmación en el panel antes de guardarse. Las instrucciones dejan de pedir "menos de 3000 caracteres" y dicen el tope real por sección.
- **Releer sin repetir**: la lista de lo hecho en el traspaso lleva el `action_id` de cada llamada, y las instrucciones dicen que `read_more` (TASK-051) devuelve ese resultado guardado sin volver a ejecutar nada.
- **Estado que mantiene el motor**, incluido en cada traspaso sin pedírselo a la IA: archivos cambiados en la tarea, último comando de verificación con su código de salida, acciones esperando aprobación, procesos en marcha (TASK-054), conectores usados.
- **Extractos**: las notas de la IA pueden citar resultados por `action_id` y rango; el traspaso pega esos extractos (con tope) en vez de obligar a copiarlos a mano.
- El panel muestra la memoria por secciones, con la fecha del último cambio de cada una.

## Criterios de aceptación

- [ ] Pruebas del runner: actualizar una sección conserva las otras; una versión más corta de `Decisions` queda como propuesta y no se guarda sola.
- [ ] Prueba: tras un traspaso, `read_more` con un `action_id` de la conversación anterior devuelve el resultado guardado y no crea una acción de lectura de archivo.
- [ ] E2E (`E2E_ONLY=notes` ampliado): el traspaso lleva archivos cambiados, última verificación y un extracto citado.
- [ ] Banco de TASK-048, tarea 8: llamadas repetidas tras el traspaso bajan frente a la medición anterior.

## Evidencia

## Notas

- Si `projfile` exporta la memoria como un solo texto, la forma por secciones exige subir `projfile.Version` y leer la anterior (aprendizaje del 2026-12-05).
