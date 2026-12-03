# TASK-036: Catálogo de conectores en el panel

- Estado: Pendiente
- Fase: F3
- Depende de: TASK-035
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Que el usuario elija conectores de una lista en vez de pegar configuraciones. Hoy no hay ninguno por defecto ni catálogo (ADR-0022).

## Alcance

- Lista curada en la extensión (sin descargarla de un servidor propio: ADR-0003, sin receptor), con nombre, qué hace, quién lo publica, si es remoto (inicia sesión) o local (requiere Node o Python) y qué datos ve. Primero los remotos oficiales; los locales, marcados.
- "Añadir" llena la configuración (URL o comando) y pide solo lo que falte (iniciar sesión o un token).
- Revisar términos y licencias de cada conector antes de incluirlo; ninguno viene activado por defecto.

## Criterios de aceptación

- [ ] E2E: añadir un conector del catálogo (de prueba) desde el panel y usarlo.
- [ ] Lista revisada por Juan Diego antes de publicarla.

## Evidencia

## Notas
