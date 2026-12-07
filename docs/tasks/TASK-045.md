# TASK-045: Windows, pruebas de punta a punta y scripts de desarrollo

- Estado: Pendiente
- Fase: F4-W (equipo Windows; ADR-0049)
- Depende de: TASK-044
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Que la batería de la extensión (`scripts/extension-e2e.mjs` y las demás) corra en Windows, para que cada función nueva se pruebe en los dos sistemas.

## Alcance

- Scripts de Node portables: ruta de Chrome por sistema, carpetas temporales (`os.tmpdir()`, no `/tmp`), selector simulado (`.cmd`/`.ps1` en vez de `sh`), cierre del motor (no `pkill`), registro del host con `register-host.ps1`.
- Sitio de pruebas y guiones sin cambios (salvo rutas en los textos esperados: separadores y `C:\`).
- Revisar en la extensión cómo se muestran rutas de Windows en el panel.
- CLAUDE.md: comandos de verificación en Windows.

## Criterios de aceptación

- [ ] `node scripts/extension-e2e.mjs` completo en verde en Windows.
- [ ] `host-e2e.mjs` y `testsite-e2e.mjs` en verde en Windows.
- [ ] Siguen en verde en macOS.
- [ ] Asistente de instalación (TASK-081): los mensajes de error de Chrome en Windows (host no registrado, host que no arranca) llevan al caso correcto.
- [ ] Licencia (TASK-076 a TASK-078): `E2E_ONLY=license` en verde en Windows.

## Evidencia

## Notas
