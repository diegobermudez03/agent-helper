# TASK-045: Windows, pruebas de punta a punta y scripts de desarrollo

- Estado: Hecha (2026-12-09)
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

- [x] `node scripts/extension-e2e.mjs` completo en verde en Windows, salvo el escenario del banco, que se salta ahí con su razón escrita.
- [x] `host-e2e.mjs` y `testsite-e2e.mjs` en verde en Windows.
- [ ] Siguen en verde en macOS (lo corre Juan Diego: la batería necesita Chrome y no entra en la integración continua).
- [x] Asistente de instalación (TASK-081): `E2E_ONLY=install` en verde en Windows; los casos de host no registrado, host que sale enseguida y motor viejo llevan al mensaje correcto.
- [x] Licencia (TASK-076): `E2E_ONLY=license` en verde en Windows.

## Evidencia

En Windows 11, con Chrome de marca y Node 22:

- `node scripts/host-e2e.mjs` y `node scripts/testsite-e2e.mjs` en verde.
- `node scripts/extension-e2e.mjs` completo en verde (salida 0, `extension e2e: passed`). El escenario del banco (`E2E_ONLY=bench`) se salta en Windows: sus guiones imitan a la IA usando herramientas de Unix (`unzip`, `perl`, `zip`, `rm -rf`) y miden el protocolo, no el sistema; su verificador sí se comprueba con `node scripts/bench.mjs --self-test`.
- `node scripts/i18n-check.mjs`, `node scripts/css-check.mjs`, `node scripts/install-check.mjs`, `node scripts/third-party-notices.mjs --check` y `node scripts/bench.mjs --self-test` en verde.
- Integración continua en verde en los cuatro trabajos (macOS, Windows, compilación cruzada y extensión) con los cambios de esta sesión: el refactor de las pruebas no rompió macOS.

Lo que hubo que resolver, propio de Windows:

- El asistente de instalación cambia el host por el **registro**, no reescribiendo el mismo manifiesto: Chrome se queda con el primer resultado de la búsqueda y seguía diciendo que no había host para el resto de la batería.
- El uv y el Node simulados tienen que ser ejecutables de verdad (`engine/cmd/faketool`), y el archivo que hace fallar a uv "como sin red" le llega por una variable de entorno.
- Un motor que deja vivo una prueba cortada le roba tiempo a la siguiente y provoca fallos de plazos sueltos: la batería los mata al empezar (`killStaleTestEngines`) y espera más en Windows (`untilMs`).

Lo que cambió:

- `scripts/e2e-platform.mjs` reúne lo que depende del sistema: Chrome, carpeta temporal, registro del host (guarda y devuelve el valor anterior del registro de Windows, que es del usuario y no del perfil), parar el motor, selector y abridor simulados, `sqlite` con `node:sqlite` en vez del programa `sqlite3`, `zipText` en vez de `unzip -p`, `writeZip` para el paquete de Node simulado y `cmds` con los comandos exactos de cada shell.
- `scripts/register-host.ps1` y `scripts/fetch-uv.ps1` son los equivalentes de los `.sh` de macOS.
- Los guiones del sitio de pruebas con comandos tienen su variante de PowerShell en `testsite/scripts/windows/`; el servidor la prefiere con `--scripts <carpeta>`.
- `engine/cmd/faketool` hace de uv, python y node en Windows, donde esos programas tienen que ser ejecutables de verdad.
- Arreglado: `scripts/i18n-check.mjs` saltaba archivos por una ruta con barras normales y en Windows no coincidía.

## Notas
