# TASK-017: Validación con personas no técnicas

- Estado: Pendiente (pospuesta al final de F2 por ADR-0016; guion y kit listos, se actualizan a la experiencia nueva)
- Fase: F2
- Depende de: TASK-061, TASK-062, TASK-063, TASK-064 y TASK-066 (ADR-0039); antes: TASK-020, 021, 024, 027
- Modelo sugerido: — (la hace Juan Diego; Claude prepara el guion y resume)

> **Cambio 2026-12-07 (ADR-0047, ADR-0046):** las sesiones pueden usar el kit de prueba o, si ya existen, los instaladores (TASK-046, TASK-079). La licencia no interfiere: los motores de prueba la tienen apagada. Es recomendable antes del lanzamiento (TASK-087), no un bloqueante.

## Objetivo

Comprobar con 3–5 personas no técnicas que el modo asistido (un clic de enviar por paso) es aceptable en una tarea real, antes de invertir en más proveedores.

## Alcance

- Claude prepara el guion: tarea (p. ej. ordenar notas en una carpeta, editar un documento), qué observar y preguntas.
- Juan Diego hace las sesiones y anota lo observado; Claude resume y propone cambios.

## Criterios de aceptación

- [ ] Al menos 3 sesiones con notas.
- [ ] Decisión registrada: seguir, ajustar el flujo o reconsiderar el envío automático.

## Evidencia

2026-12-01, preparación (Claude):

- Guion de las sesiones: [docs/validacion/guion-sesiones.md](../validacion/guion-sesiones.md) (participantes, privacidad, sesión piloto, cuatro tareas con resultado esperado, qué observar, preguntas, regla de decisión). Plantilla de notas: [docs/validacion/notas-plantilla.md](../validacion/notas-plantilla.md).
- Kit para instalar sin Go ni el repositorio: `scripts/build-tester-kit.sh` → `dist/agent-helper-kit-<versión>.zip` (12 MB) con `agentd` y `agentd-host` universales (arm64 + x86_64, firma ad hoc), la extensión sin los `matches` del sitio de pruebas, los archivos de práctica (`kit/practica`, ficticios, solo texto) y `instalar.sh` / `desinstalar.sh` / `LEEME.txt`.
  - `instalar.sh`: binarios en `~/Library/Application Support/AgentHelper/bin`, manifiesto del host solo para el id de la extensión, extensión y práctica en `~/AgentHelper`, quita `com.apple.quarantine`, detiene un motor anterior de esa instalación y comprueba que el host arranque. Sin contraseña de administrador.
  - `desinstalar.sh [--borrar-datos]`: quita el registro solo si apunta a esta instalación (no borra el de desarrollo).
- `node scripts/kit-e2e.mjs` → `kit e2e: passed`, 21 comprobaciones: el kit descomprimido con la marca de cuarentena se instala con `HOME` en /tmp; Chrome real headless carga la extensión instalada con su id fijo y, desde su service worker, `hello` y `ping` pasan por el host instalado, que lanza el motor instalado; reinstalar detiene el motor viejo y `--reiniciar-practica` guarda la carpeta anterior; desinstalar con y sin datos.
- Mutación: sin la línea de `xattr` en `instalar.sh`, macOS mata el host (`Killed: 9`) y el instalador falla con un mensaje claro; la prueba falla. Restaurado.

## Notas

- El kit no está firmado por Apple (D6): por eso el instalador se corre desde Terminal (`bash instalar.sh`; un `.command` con doble clic lo bloquea Gatekeeper) y él quita la cuarentena. Para el público, el instalador firmado es de F3.
- La extensión se carga desempaquetada (modo de desarrollador). Publicarla en la tienda de Chrome, aunque sea oculta, es una decisión de publicación de Juan Diego y no hace falta para validar.
- Hoy el motor solo edita texto (.txt, .md, .csv): las tareas usan archivos de práctica, no Word ni Excel.
