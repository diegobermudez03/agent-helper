# TASK-025: Medir el protocolo v2 en ChatGPT gratis

- Estado: Sustituida por TASK-048 (2026-12-05, ADR-0039): la medición pasa a hacerse con métricas del motor y un banco fijo de tareas
- Fase: F2
- Depende de: TASK-019
- Modelo sugerido: Sonnet, esfuerzo bajo (para registrar los datos y ajustar topes)

## Objetivo

Medir con la cuenta gratuita real cuántos mensajes gasta una tarea de referencia con el protocolo v1 y con el v2, y confirmar en el sitio real lo que TASK-019 dejó provisional: el texto del error "mensaje demasiado largo" y un tope de tamaño seguro (ADR-0018).

## Alcance

- Tarea de referencia, en una copia de `kit/practica`: "Lee notas-reunion-junta.txt y carta-borrador.txt. Actualiza la carta con las decisiones de la reunión y crea acuerdos.txt con la lista de acuerdos."
- Antes (v1): kit construido desde el commit `79ee77a` (`git worktree add /tmp/ah-v1 79ee77a`, luego `scripts/build-tester-kit.sh` en esa carpeta). Después (v2): kit de `main`. Cada uno instalado con `kit/instalar.sh`, en una conversación nueva de ChatGPT.
- Contar: mensajes enviados a ChatGPT hasta la respuesta final, correcciones de contrato, si ChatGPT pasó al modelo mini, y si algún mensaje fue rechazado por largo (con captura del aviso).
- Con los datos: ajustar `assistedSites` (topes) y `TOO_LONG` (adaptadores) si hace falta.

## Criterios de aceptación

- [ ] Tabla v1 vs v2 con mensajes por tarea, correcciones y observaciones, en la evidencia.
- [ ] Texto real del aviso de "demasiado largo" de ChatGPT registrado (o constancia de que con 24000 bytes no aparece).

## Evidencia

## Notas

- Se puede hacer junto con la prueba manual de TASK-020; con el panel lateral el flujo es el definitivo.
- No pegar en la sesión ni en el repo nada de la conversación más allá de los conteos y el texto del aviso.
