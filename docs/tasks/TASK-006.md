# TASK-006: Adaptador de un modelo real

- Estado: Bloqueada (decisión D4)
- Fase: F0
- Depende de: TASK-005, decisión D4
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Conectar el bucle con un modelo real usando function calling nativo y traducirlo al contrato común. Primer adaptador según D4: Ollama local o API oficial.

## Criterios de aceptación

- [ ] La tarea de demostración de desarrollo (leer archivo, proponer parche, aprobar) funciona de punta a punta desde el CLI.
- [ ] Respuestas mal formadas del modelo disparan una corrección acotada y luego pausa.
- [ ] La credencial, si aplica, se lee del entorno o del llavero; nunca del repo.
