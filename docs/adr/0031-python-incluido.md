# ADR-0031: Python incluido (uv, entorno propio y PATH de los comandos)

- Fecha: 2026-12-03
- Estado: Aceptada (TASK-031). Concreta el punto 1 de ADR-0027 para Python; Node (`npx`) queda en TASK-047.

## Contexto

ADR-0027 decidió que el producto trae el entorno que la IA necesita para trabajar como Claude Code: editar celdas de un Excel, crear un Word con formato, hacer un gráfico, y arrancar servidores MCP de Python (`uvx`) sin que la persona instale nada. Quedaban por decidir: qué se distribuye y qué se descarga, cuándo, qué bibliotecas, cómo se llama el comando, cómo convive con el Python del usuario, y qué ve la IA si no está listo.

Dos hechos de macOS condicionan el diseño:

- `/usr/bin/python3` existe siempre, pero sin las herramientas de desarrollo abre el diálogo "instalar herramientas de línea de comandos". Que la IA (o `uv` al buscar intérpretes) lo ejecute por error le salta un diálogo a la persona.
- `run_command` usa la shell del usuario con perfil (`-l`); en zsh, `/etc/zprofile` corre `path_helper`, que reordena el `PATH` y deja las carpetas del sistema delante. Una carpeta añadida al entorno antes de lanzar la shell queda detrás de `/usr/bin`.

## Decisión

1. **Se distribuye `uv` (y `uvx`)**, versión fijada en `kit/uv-release.txt` (0.13.10) con el sha256 de cada archivo de GitHub. `scripts/fetch-uv.sh` lo descarga a una caché, comprueba el hash y lo deja junto a `agentd`: universal (lipo + firma ad hoc) en el kit, el de la arquitectura del equipo en `register-host.sh`. El motor lo busca al lado de su ejecutable (`agentd serve --uv auto|<ruta>|off`, `$AGENTD_UV`). Un motor de prueba (`register-host.sh --engine-dir`) lo apaga.
2. **Python y bibliotecas se descargan**, no van en el kit: la primera vez que el motor arranca con `uv` al lado, prepara en segundo plano, en `<carpeta de datos>/pyenv/`:
   - `uv python install 3.13` (Python de python-build-standalone; con `uv` fijado, la versión exacta también lo está),
   - `uv venv --seed --python 3.13 envs/<clave>` (con `pip`, para que la IA pueda `pip install`),
   - `uv pip install --require-hashes --only-binary :all: -r requirements.txt` (sin compilar nada en el equipo),
   - y comprueba que cada biblioteca importa. Marca el entorno con `ready.json` al final.
   La preparación no lee la configuración de `uv` del usuario (`UV_NO_CONFIG`). Su clave es un hash de Python + `requirements.txt` + forma de la carpeta: si una versión del motor trae otra lista, el entorno se rehace, y mientras tanto se sigue usando el anterior; las carpetas viejas se borran en el siguiente arranque (nadie las usa ahí). Se eligió preparar al arrancar, no "al primer uso": el primer mensaje de la IA no espera una descarga y el panel muestra el progreso desde el principio. Sin red queda en error y se reintenta en el siguiente arranque o con el botón del panel; la caché de `uv` hace que un reintento ya descargado no necesite red.
3. **Bibliotecas** (`engine/internal/pyenv/requirements.in`, cierre completo fijado con `==`; `node scripts/pyenv-lock.mjs` genera `requirements.txt` con los hashes de PyPI y comprueba dependencias y wheels para Python 3.13 en macOS arm64/x86_64 y Windows x64/arm64):

   | Para | Bibliotecas | Licencias |
   |---|---|---|
   | Excel | openpyxl, et-xmlfile, XlsxWriter, xlrd (.xls viejos) | MIT, MIT, BSD-2, BSD-3 |
   | Word y PowerPoint | python-docx, python-pptx, lxml, typing-extensions | MIT, MIT, BSD-3, PSF-2.0 |
   | PDF | pypdf (leer, unir, partir), reportlab (crear), charset-normalizer | BSD-3, BSD, MIT |
   | Imágenes y gráficos | Pillow, matplotlib (+ contourpy, cycler, fonttools, kiwisolver, packaging, pyparsing) | MIT-CMU, licencia PSF de matplotlib, BSD-3, BSD-3, MIT, BSD-3, Apache-2.0/BSD-2, MIT |
   | Datos | pandas, NumPy, python-dateutil, tzdata | BSD-3, BSD-3 (+0BSD/MIT/Zlib/CC0 de sus partes), BSD-3/Apache-2.0, Apache-2.0 |

   Todas compatibles con distribuir el producto (permisivas). `fpdf2` se descartó por LGPL; reportlab cubre crear PDF. pandas y matplotlib suman ~25 MB, pero son lo que los modelos usan por reflejo con Excel y gráficos: sin ellas, cada intento fallido gasta un mensaje del chat gratuito.

   **Tamaño de la descarga** (2026-12-03): bibliotecas 48,6 MB en macOS arm64, 46,5 MB en Intel, 51,9 MB en Windows x64, 44,4 MB en Windows arm64 (según `pyenv-lock.mjs`), más ~20 MB de Python y ~2 MB de pip: **unos 70 MB**. En disco, unos 300 MB con la caché de `uv` (se mide en la prueba real, `TestRealUV`).
4. **El comando se llama `python3` (y `python`, `pip`, `pip3`)**: es lo que la IA escribe sin pensarlo. `<pyenv>/bin/` tiene guiones que reenvían al Python del entorno, y `uv` y `uvx` que reenvían a los de la instalación. Esa carpeta va primero en el `PATH`:
   - en `run_command`, dentro del guion, **después** de que la shell lea el perfil (así `path_helper` no la mueve), con `"${PATH:+:$PATH}"`;
   - en los servidores MCP, igual (lanzados con la shell con perfil) o, sin shell, en el `PATH` del proceso y buscando el comando primero ahí.
   Solo afecta a lo que lanza el motor: la terminal del usuario y su Python no cambian. Si un proyecto tiene su propio entorno, la IA lo activa (`source .venv/bin/activate`) o usa `uv run`, que lo ponen delante. Las variables `UV_CACHE_DIR`, `UV_PYTHON_INSTALL_DIR`, `UV_TOOL_DIR`, `UV_TOOL_BIN_DIR` apuntan a la carpeta del entorno (se borra al desinstalar) y `UV_PYTHON_PREFERENCE=only-managed` evita que `uv`/`uvx` ejecuten un Python del sistema (el diálogo de macOS).
5. **Mientras no está listo**, `python3`, `python`, `pip` y `pip3` son guiones que imprimen en inglés qué pasa y salen con 1: "still being installed… wait a minute" o "not available: no internet connection while downloading Python… ask the user to press Repair". Nunca caen en `/usr/bin/python3`.
6. **La IA lo sabe** (ADR-0018, TASK-042): las instrucciones del primer mensaje de cada conversación dicen, según el estado, que `python3` es el Python incluido con su versión y bibliotecas y que se instala más con `pip install`; o que se está instalando; o que falló y la persona debe pulsar Reparar. `python3` deja de listarse como utilidad del sistema. Cambia el prompt: llega a un chat abierto solo con `fresh_conversation`.
7. **Panel**: Ayuda → Python muestra el estado (`env.status`: sin preparar, preparando con el paso N de 4, listo con versión y bibliotecas, error con detalle) y el botón Preparar / Reintentar / Reparar (`env.repair`, solo desde el panel). Reparar rehace el entorno de esta versión; mientras tanto `python3` avisa. El informe para soporte lleva el estado y el error corto (sin la salida de `uv`, que puede tener rutas; esa va al registro citada con `%q`).
8. **Desinstalar** (`kit/desinstalar.sh`) borra siempre `<datos>/pyenv` (no son datos del usuario); el kit lleva las licencias de `uv` en `licencias/` y el LEEME lista las de Python y las bibliotecas.

## Alternativas

- **Python dentro del kit**: +50–70 MB por plataforma en cada kit y en cada actualización, aunque la persona nunca lo use. Se descarga una vez.
- **Preparar al primer `run_command`**: la primera tarea esperaría minutos dentro de un comando con tiempo límite, y la IA no sabría qué pasa.
- **Nombre propio (`agent-python`)**: no pisa el Python de un desarrollador, pero la IA escribiría `python3` igual y gastaría mensajes en errores de importación. Con `python3` delante solo en los comandos del motor, el caso del desarrollador se resuelve activando su entorno.
- **`--seed` sin pip, con `pip` como `uv pip`**: más rápido, pero `python3 -m pip` (lo que escriben muchos modelos) no funcionaría.
- **Enlaces simbólicos en vez de guiones**: un enlace al `python` de un venv fuera de su carpeta puede perder el venv (`pyvenv.cfg` se busca junto al ejecutable); los guiones con `exec` no, y tienen equivalente en Windows (`.cmd`).

## Consecuencias

- La primera vez hace falta internet (~70 MB); se avisa en el kit, el LEEME y el panel.
- Cambiar `requirements.in` o la versión de Python rehace el entorno en cada equipo al actualizar el motor: es otra descarga.
- Windows: los guiones son `.cmd` (`shim_windows.go`) y el `python` del venv está en `Scripts\`; sin probar hasta TASK-043. El `PATH` de PowerShell (`run_command` en Windows) se añade en TASK-043.
- Una prueba real con el `uv` de verdad corre solo a pedido: `AGENTD_TEST_REAL_UV=<uv> go test -run RealUV ./internal/pyenv/`.
