# ADR-0049: Desarrollo multiplataforma: macOS primero, Windows al final y CI desde ahora

- Fecha: 2026-12-07
- Estado: Aceptada (decisión de Juan Diego del 2026-12-07; diseño de Claude). Cambia el momento de Windows de ADR-0027 (que lo hacía de primera "desde ahora", desde un equipo Windows) y el orden de ADR-0039; conserva la regla de diseñar para los dos sistemas.

## Contexto

- ADR-0027 hizo de Windows una plataforma de primera y planeó TASK-043 a TASK-046 desde un equipo Windows. ADR-0039 las pasó a después del protocolo v3.
- ADR-0047 hace de Windows la plataforma prioritaria **para la distribución pública**, pero el desarrollo sigue en macOS y Juan Diego no quiere interrumpirlo con una migración.
- Hecho (2026-12-07): `GOOS=windows go build ./...` falla hoy en `enginelink` (`Setsid` no existe en Windows); los paquetes que dependen de él no se compilan. Varias pruebas usan `syscall.Kill`, `/bin/sh` o `/tmp` (TASK-043). No hay integración continua: el repositorio no tiene `.github/`.

## Decisión

1. **Orden**: seguir desarrollando y validando en macOS → completar el núcleo del producto → los componentes comerciales simplificados (ADR-0046) → la adaptación funcional definitiva a Windows (TASK-043 a TASK-045) → los instaladores → validar las dos plataformas → lanzamiento.
2. **Sin acoplamientos nuevos con macOS en el núcleo compartido.** Sigue la regla de ADR-0027 y de `CLAUDE.md` ("Plataformas"): rutas con `filepath`, nada de `/tmp` ni `/bin/sh` fijos, lo que dependa del sistema en archivos con sufijo. Atención especial a: rutas, carpetas de configuración y datos, permisos, procesos, terminal y shell por defecto (PowerShell y CMD), variables de entorno, búsqueda de ejecutables, dependencias, Native Messaging, procesos persistentes, almacenamiento seguro, licencia, MCP, instalación, generación y apertura de documentos, y arquitecturas de procesador.
3. **Sin sobrearquitectura preventiva**: una abstracción solo cuando hay una diferencia real entre sistemas, con la forma idiomática de Go (archivos por sistema, interfaces pequeñas).
4. **Integración continua desde ya** (TASK-073), en GitHub Actions del repositorio público y sin secretos:
   - macOS: pruebas, `go vet` y `gofmt` del motor y de la app.
   - Compilación cruzada del motor y del host para darwin/arm64, darwin/amd64, windows/amd64 y windows/arm64.
   - Windows: compilar y correr las pruebas unitarias portables, con una lista de fallos conocidos que TASK-043 a TASK-045 dejan en cero. Un fallo nuevo fuera de la lista rompe la integración.
   - Extensión: comprobación de los catálogos de idiomas (ADR-0048) y de sintaxis.
   - Las pruebas E2E con Chrome siguen siendo locales; llevarlas a la integración se decide después.
   Para que compile en Windows, TASK-073 aísla lo que hoy no compila (empezando por `enginelink`) en archivos por sistema; la versión de Windows puede decir "aún no soportado" hasta TASK-043.
5. **Windows**: x86-64 primero. ARM64 se compila en la integración pero no se publica hasta probarlo (ADR-0047). La validación final se hace en un Windows real (Juan Diego); parte del trabajo de TASK-043 se puede hacer desde macOS con la integración.

## Alternativas descartadas

- **Portar a Windows ya**: interrumpe el núcleo y porta dos veces lo que aún cambia.
- **No mirar Windows hasta el final**: las incompatibilidades se acumularían sin que nadie las vea.
- **Una capa de abstracción del sistema para todo**: complejidad sin una necesidad concreta.

## Consecuencias

- Ficha nueva TASK-073 (integración continua). TASK-043 depende de ella y empieza con su lista de fallos conocidos.
- TASK-043 a TASK-045 pasan a la fase F4-W, después de la licencia; TASK-046 pasa a distribución (instalador con Inno Setup, ADR-0047).
- Lo nuevo del licenciamiento (ADR-0046) nace portable.
