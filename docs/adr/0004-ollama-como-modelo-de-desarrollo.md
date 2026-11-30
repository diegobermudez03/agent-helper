# ADR-0004: Ollama local como primer modelo real

- Fecha: 2026-11-29
- Estado: Aceptada (decisión D4 de Juan Diego)

## Contexto

La prueba de viabilidad necesita un modelo real para validar el bucle del agente sin credenciales ni gasto.

## Decisión

El primer adaptador real es Ollama local con function calling nativo. Los adaptadores viven detrás de una interfaz común para sumar APIs oficiales más adelante.

## Alternativas

- API personal de Anthropic: mejor calidad, pero con costo y una credencial que manejar desde el inicio.

## Consecuencias

Costo cero y valida el modo "modelo local" del producto. Un modelo local falla más en el contrato, así que la corrección acotada y la pausa se prueban con casos reales desde temprano. Requiere que Juan Diego instale Ollama y descargue un modelo de 5–10 GB antes de TASK-006.
