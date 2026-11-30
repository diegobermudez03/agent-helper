# TASK-001: Inicializar la dirección del proyecto

- Estado: Hecha
- Fase: F0
- Depende de: —
- Modelo: Opus, esfuerzo medio

## Objetivo

Importar el documento rector, dejar reglas de trabajo, plan, estado inicial y tareas priorizadas, y configurar el repo para trabajar aislado de la configuración de la máquina.

## Criterios de aceptación

- [x] `CLAUDE.md` con reglas, aislamiento y escalamiento.
- [x] `docs/PROJECT.md`, `docs/ROADMAP.md`, `docs/STATUS.md`.
- [x] Fichas de tareas con dependencias y una próxima tarea ejecutable.
- [x] Lista corta de decisiones bloqueantes (ROADMAP, sección final).
- [x] Git local con la cuenta `diegobermudez03`, sin hooks de Sezzle, push por SSH personal.

## Evidencia

- `ssh -T git@github.com` con la llave personal responde `Hi diegobermudez03!`.
- `git config --local -l` muestra identidad noreply, `core.hooksPath=.git/hooks` y `core.sshCommand`.
- Commit de inicialización publicado en `origin/main` sin trailers de IA.
