# TASK-031: Entorno de trabajo incluido (Python con bibliotecas, y uvx para MCP)

- Estado: Hecha en macOS (2026-12-03). Windows queda en TASK-043 y TASK-046.
- Fase: F3
- Depende de: TASK-042
- Modelo sugerido: Opus, esfuerzo medio (distribución, rutas y licencias en dos sistemas)

## Objetivo

ADR-0027: que la IA pueda hacer en un equipo sin nada instalado lo que haría Claude Code en el de un desarrollador: editar celdas de un Excel, crear un Word con formato, hacer un gráfico, convertir formatos, con scripts. Y que los servidores MCP de Python (`uvx`) funcionen sin que el usuario instale nada. Node para `npx` pasó a TASK-047 (2026-12-03).

Alcance anterior (reemplazado el 2026-12-03 por decisión de Juan Diego): herramientas propias para crear Word y Excel. La IA lo hará con el entorno incluido.

## Alcance

- `uv` en el kit para macOS (universal) con su licencia; versión y hashes de las cuatro plataformas en `kit/uv-release.txt` (Windows lo empaqueta TASK-046).
- El motor prepara al arrancar, en segundo plano, un Python 3.13 propio con un conjunto fijo de bibliotecas en su carpeta de datos, con versiones y hashes fijados (ADR-0031).
- `run_command` y los servidores MCP ven primero `<pyenv>/bin` (`python3`, `python`, `pip`, `pip3`, `uv`, `uvx`), después del perfil de la shell, sin tocar el Python del usuario.
- Panel: estado del entorno y botón para preparar, reintentar o reparar. Sin red, error claro para la IA y el usuario.
- Actualizar el entorno con la versión del motor; desinstalar lo borra.

## Criterios de aceptación

- [x] Pruebas del motor (con un `uv` simulado): prepara el entorno, `run_command` usa ese Python, un fallo de red da un error claro, el entorno de otra versión se rehace.
- [x] Prueba real en macOS: en un `HOME` limpio sin Python ni Node, se edita una celda de un `.xlsx` y se crea un `.docx` con un título y una tabla; los archivos se abren en Numbers/Pages o Excel/Word. Preparado como `TestRealUV` (Juan Diego; el guard de la sesión no deja ejecutar el `uv` descargado). Además, con el motor real tras `register-host.sh`, pedir a la IA en el chat lo mismo.
- [x] Un servidor MCP de Python (`uvx`, p. ej. `uvx mcp-server-time`) arranca desde el panel en ese equipo (Juan Diego).
- [ ] Lo mismo en Windows: queda en TASK-043 (`PATH` de PowerShell, guiones `.cmd`) y TASK-046 (kit).
- [x] ADR con el tamaño de la descarga, las licencias y la decisión del nombre del comando (ADR-0031); kit/LEEME actualizado.

## Evidencia

2026-12-03 (macOS 26.1 arm64):

- `cd engine && go test -race ./...` en verde; `go vet ./...` y `gofmt -l .` limpios. Nuevas: `internal/pyenv` (preparar y reutilizar, sin red y reparar, reparar un entorno listo, otro fallo no es de red, otra versión se rehace con el anterior en uso, interrupción, guiones ejecutados de verdad con rutas con espacios y comillas, lockfile con hashes), `command` (`TestPathFirstAfterProfile`: un `.zprofile` que reescribe el `PATH` no lo mueve), `mcp` (`TestPathFirstFindsServer`, con shell y sin ella), `hostenv` (los tres estados en la descripción), `service` (`TestBundledPythonOverAPI`: sin red `python3` avisa, `uvx` y las variables de uv llegan al comando, `env.repair` lo deja listo y el comando usa el Python incluido; informe para soporte con el estado).
- `GOOS=windows go vet ./internal/pyenv/` limpio (el de `internal/mcp` falla por `syscall.Kill` en una prueba anterior: TASK-043).
- `node scripts/pyenv-lock.mjs --check`: lockfile al día, 23 paquetes con wheels para Python 3.13 en las cuatro plataformas; bibliotecas 48,6 MB (macOS arm64), 46,5 (Intel), 51,9 (Windows x64), 44,4 (Windows arm64).
- `scripts/fetch-uv.sh --universal` y sin bandera: descarga, hash y `lipo` correctos (uv universal de 68 MB, `x86_64 arm64`).
- `E2E_ONLY=pyenv node scripts/extension-e2e.mjs`: 24/24 en Chrome real (Ayuda muestra "Listo: Python 3.13.9 con openpyxl…", sin red el aviso y "Reintentar" con el detalle, reintentar con red lo deja listo, las instrucciones describen el Python incluido, el comando aprobado usa el `python3` y el `uvx` incluidos).
- Batería completa `node scripts/extension-e2e.mjs` en verde (704 comprobaciones, todos los motores de prueba con el `uv` simulado). `E2E_ONLY=support` en verde; `node scripts/kit-e2e.mjs` en verde (uv y uvx instalados sin cuarentena, licencias en el kit, desinstalar borra el Python incluido).

2026-12-03, primera prueba real de Juan Diego (motor real tras `register-host.sh`): Ayuda → Python mostró "No se pudo preparar": `Querying Python at …/cpython-3.13.18-macos-aarch64-none/bin/python3.13 failed with exit status signal: 9 (SIGKILL)`. Causa: todo lo que escribía el motor (lanzado desde el host de Chrome) llevaba `com.apple.quarantine …;Chrome;` y macOS mata un binario firmado ad hoc con esa marca. Corrección (ADR-0032): en macOS el motor se lanza como trabajo de launchd y no hereda la marca; el Python incluido quita la marca de su carpeta tras cada paso de `uv` (arregla también el Python ya descargado). Evidencia:

- Reproducido en Chrome headless (`host-e2e.mjs`): el hijo directo del host escribe con la marca; un proceso lanzado por `launchctl` desde el mismo host, sin ella.
- `cd engine && go test -race ./...`, `go vet ./...` y `gofmt -l .` en verde; `desktop`: `go test -race .` en verde. Nuevas: `enginelink` corre sus pruebas con launchd y con el lanzamiento directo (el motor de launchd tiene como padre a launchd; el directo, al cliente), plist válido con `plutil` (rutas con espacios, `&`, `<`), un motor que falla bajo launchd da su código de salida enseguida; `pyenv` (`TestClearsQuarantine`: un Python con la marca se limpia antes del paso del entorno).
- `node scripts/host-e2e.mjs` en Chrome real: el host lanza por launchd ("launched via launchd" en su registro) y la base del motor no tiene la marca. `node scripts/kit-e2e.mjs`: igual con el kit en cuarentena, y desinstalar descarga el trabajo de launchd.

Segunda prueba real (2026-12-03): el entorno quedó "Listo" y la IA editó el Excel, pero `uvx mcp-server-time` falló con `library load disallowed by system policy` (`pydantic_core`, con la marca de Chrome). El motor seguía corriendo como hijo del host: `register-host.sh` cerró el motor viejo, pero el host viejo, aún conectado a Chrome, relanzó el motor nuevo con su código anterior. Corrección: `register-host.sh` cierra primero los hosts de su carpeta (la extensión se reconecta y Chrome abre el host nuevo). `host-e2e.mjs` en verde.

Tercera prueba real (2026-12-03): el motor ya corría bajo launchd ("launched via launchd"), pero `uvx` reutilizó el paquete de su caché descargado a las 20:40 con la marca, y `pydantic_core` volvió a fallar. Corrección: el motor quita la marca de toda la carpeta del Python incluido en cada arranque, también con el entorno ya listo (`TestStartClearsQuarantineOfReadyEnv`).

Cierre (2026-12-03, Juan Diego, motor `register-host.sh` bajo launchd): Ayuda → Python en "Listo" (Python 3.13.18); `TestRealUV` pasó (dejó `resumen.docx` en el Escritorio con el título "Resumen de gastos" y la tabla, que `textutil` lee; solo se copia si pasan todas las comprobaciones); en un chat, la IA editó con el Python incluido la celda B3 de `gastos.xlsx` a 500 (comprobado en el XML de la hoja); el conector `uvx mcp-server-time` arranca desde el panel y responde.

## Notas

- Licencias: ver ADR-0031 (todas permisivas; `fpdf2` descartado por LGPL).
- `extension-e2e.mjs` espera ahora a que el service worker tenga sus APIs antes de usarlo: fallaba a veces al arrancar con "chrome is not defined".
