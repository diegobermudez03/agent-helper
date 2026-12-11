# TASK-088: Reenfoque — decisión y documentos rectores

- Estado: Hecha
- Fase: F7
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Dejar escrito el reenfoque del 2026-12-11 (ADR-0053) y poner los documentos rectores y las fichas de F7 al día, para que las tareas siguientes trabajen sobre una dirección única.

## Alcance

- `docs/adr/0053-extension-del-chat-no-chat-paralelo.md`: contexto, decisión, alternativas y consecuencias; qué ADR reemplaza y cuáles siguen en pie.
- `docs/PROJECT.md`: brief nuevo (qué es, para qué se optimiza, arquitectura, qué se guarda, protocolo v4, permisos, criterios de aceptación).
- `docs/ROADMAP.md`: historia resumida de F0–F5 y la fase F7 con sus siete fichas, orden, hitos.
- `docs/STATUS.md`: hito, tarea activa, bloqueos, próxima acción.
- `CLAUDE.md`: reglas de trabajo al día con el alcance nuevo (solo Windows, sin producto, verificación recortada, aprendizajes que dejan de aplicar marcados).
- Fichas TASK-089 a TASK-094.

No toca código.

## Criterios de aceptación

- [x] ADR-0053 escrito, con la lista explícita de ADR reemplazados y conservados.
- [x] `PROJECT.md` describe el flujo del botón y el cierre en prosa, sin rastro del modelo comercial.
- [x] `ROADMAP.md` tiene F7 con sus siete fichas y sus hitos.
- [x] Existen las fichas TASK-089 a TASK-094 con alcance y aceptación.
- [x] `CLAUDE.md` ya no manda verificar nada que vaya a borrarse, y dice qué aprendizajes dejan de aplicar.
- [x] `STATUS.md` apunta a TASK-089 como siguiente.

## Evidencia

Documentos escritos y commiteados. No hay comando de prueba: es documentación.

## Notas

El reenfoque lo decidió Juan Diego. El detalle (qué se borra, qué se conserva, cómo queda el protocolo) lo diseñó Claude y está en ADR-0053.
