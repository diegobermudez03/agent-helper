# ADR-0002: Aislar este repo de la configuración de Claude y git de la máquina

- Fecha: 2026-11-29
- Estado: Aceptada

## Contexto

El repo vive en un portátil de trabajo cuya configuración global de Claude Code (CLAUDE.md, hooks del hub `~/hq`) y de git (identidad de Sezzle, hooks que añaden tokens de IA a los commits) está pensada para los proyectos de la empresa. Este proyecto es personal y no debe heredar ni afectar esa configuración.

## Decisión

- `.claude/settings.json` del repo activa `disableAllHooks`, lo que apaga los hooks de usuario solo aquí.
- `CLAUDE.md` del repo declara que las instrucciones globales no aplican y que los aprendizajes se guardan en ese archivo, no en memoria global.
- Git con configuración `--local`: identidad de `diegobermudez03` con correo noreply de GitHub, llave SSH personal por `core.sshCommand`, `core.hooksPath=.git/hooks` para saltarse los hooks globales.
- Commits sin atribución de IA.

## Consecuencias

La configuración local de git no viaja con el repo: si se clona en otra máquina, hay que repetir los `git config --local` (los valores están en CLAUDE.md).
