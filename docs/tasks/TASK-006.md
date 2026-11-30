# TASK-006: Adaptador de Ollama

- Estado: Pendiente
- Fase: F0
- Depende de: TASK-005, Ollama instalado por Juan Diego (ADR-0004)
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Conectar el bucle con un modelo real usando function calling nativo y traducirlo al contrato común. Primer adaptador: Ollama local (ADR-0004). Elegir el modelo con mejor function calling que corra bien en esta Mac, verificando el catálogo vigente de Ollama.

## Criterios de aceptación

- [ ] La tarea de demostración de desarrollo (leer archivo, proponer parche, aprobar) funciona de punta a punta desde el CLI.
- [ ] Respuestas mal formadas del modelo disparan una corrección acotada y luego pausa.
- [ ] El adaptador queda detrás de una interfaz común para sumar una API oficial después sin tocar el bucle.
