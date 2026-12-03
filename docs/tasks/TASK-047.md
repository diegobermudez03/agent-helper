# TASK-047: Node incluido para servidores MCP de `npx`

- Estado: Pendiente
- Fase: F3
- Depende de: TASK-031
- Modelo sugerido: Opus, esfuerzo medio (distribución y rutas en dos sistemas)

## Objetivo

Segundo paso de ADR-0027 (separado de TASK-031 el 2026-12-03): que los servidores MCP que se lanzan con `npx` (la mayoría de los del catálogo, TASK-036) arranquen en un equipo sin Node, y que la IA pueda usar `node` en sus comandos si hace falta.

## Alcance

- Mismo patrón que el Python incluido (ADR-0031, `engine/internal/pyenv`): versión fijada de Node LTS con hash por plataforma (macOS arm64/x86_64, Windows x64/arm64), descargada por el motor la primera vez (no en el kit: ~30–50 MB por plataforma) a `<datos>/nodeenv/`, con su estado en Ayuda (`env.status` ya trae un objeto por componente) y Reparar.
- `node`, `npm` y `npx` en la misma carpeta `bin/` que va primero en el `PATH` de comandos y servidores MCP; caché de npm dentro de la carpeta del motor (`npm_config_cache`), que se borra al desinstalar.
- Decidir en el ADR: descarga perezosa (solo al configurar el primer servidor `npx`) o al arrancar como Python; tamaño; licencias (Node MIT y las de sus dependencias incluidas).
- La IA lo sabe por `hostenv` (como el Python incluido) y `node` deja de listarse como utilidad del sistema cuando está.

## Criterios de aceptación

- [ ] Pruebas del motor con una descarga simulada: prepara, error de red claro, versión nueva se rehace.
- [ ] En un `HOME` limpio sin Node, un servidor MCP de `npx` (p. ej. `@modelcontextprotocol/server-everything`) arranca desde el panel (Juan Diego: el guard de la sesión no deja ejecutar paquetes de npm).
- [ ] ADR con tamaño, licencias y decisión de cuándo descargar; kit/LEEME actualizado.

## Evidencia

## Notas
