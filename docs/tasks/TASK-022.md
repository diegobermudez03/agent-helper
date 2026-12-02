# TASK-022: Varias sesiones por chat lógico

- Estado: Pendiente
- Fase: F2
- Depende de: TASK-021
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Cuando la conversación del proveedor crece (contexto o largo), la extensión abre una conversación nueva y le pasa un traspaso; para el usuario sigue siendo el mismo chat en el panel (ADR-0016).

## Alcance

- Criterio para cambiar de sesión (tamaño acumulado por sitio, aviso del proveedor, cambio a modelo "mini").
- Traspaso generado por el motor: objetivo, estado del ciclo, memoria del proyecto, archivos tocados.
- Un chat lógico con varias conversaciones del proveedor en el motor; el panel las muestra como una.

## Criterios de aceptación

- [ ] En el sitio de pruebas, un ciclo largo continúa en una conversación nueva sin intervención del usuario (en modos b/c) y termina bien.

## Evidencia

## Notas
