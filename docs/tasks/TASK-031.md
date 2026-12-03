# TASK-031: Entorno de trabajo incluido (Python con bibliotecas, y Node para MCP)

- Estado: Pendiente
- Fase: F3
- Depende de: TASK-042
- Modelo sugerido: Opus, esfuerzo medio (distribución, rutas y licencias en dos sistemas)

## Objetivo

ADR-0027: que la IA pueda hacer en un equipo sin nada instalado lo que haría Claude Code en el de un desarrollador: editar celdas de un Excel, crear un Word con formato, hacer un gráfico, convertir formatos, con scripts. Y que los servidores MCP de Python (`uvx`) y de Node (`npx`) funcionen sin que el usuario instale nada.

Alcance anterior (reemplazado el 2026-12-03 por decisión de Juan Diego): herramientas propias para crear Word y Excel. La IA lo hará con el entorno incluido.

## Alcance

- `uv` en el kit para macOS (arm64, x86_64) y Windows (x86_64, arm64), con su licencia.
- El motor prepara, la primera vez que haga falta (o al instalar, si se decide así en el ADR), un Python propio con un conjunto fijo de bibliotecas (mínimo `openpyxl`, `python-docx`, `pypdf`, `pillow`; evaluar `matplotlib`, `pandas`, `fpdf2`/`reportlab` por tamaño y licencia) en su carpeta de datos. Versiones fijadas (lockfile) para que sea reproducible.
- `run_command` antepone ese entorno al `PATH` (macOS: shell con perfil; Windows: PowerShell) sin romper el Python del usuario si lo tiene: decidir en el ADR si el comando se llama `python3`/`python` o un nombre propio, y cómo se le dice a la IA (TASK-042).
- Los servidores MCP se lanzan con el mismo `PATH` (ADR-0022): `uvx` disponible. Segundo paso: Node portátil para `npx`, mismo patrón.
- Panel: estado del entorno (no preparado, descargando con progreso, listo, error) y botón para repararlo. Sin red, error claro para la IA y el usuario.
- Actualizar el entorno con la versión del motor; desinstalar lo borra.

## Criterios de aceptación

- [ ] Pruebas del motor (con un `uv` y un índice de paquetes simulados o en caché local): prepara el entorno, `run_command` usa ese Python, un fallo de red da un error claro, el entorno de otra versión se rehace.
- [ ] Prueba real en macOS: en un usuario o `HOME` limpio sin Python ni Node, la IA edita una celda de un `.xlsx` y crea un `.docx` con un título y una tabla; los archivos se abren en Numbers/Pages o Excel/Word.
- [ ] Un servidor MCP de Python (`uvx`) arranca desde el panel en ese equipo limpio.
- [ ] Lo mismo en Windows (si TASK-043 ya está; si no, queda como criterio de TASK-046).
- [ ] ADR con el tamaño de la descarga, las licencias y la decisión del nombre del comando; kit/LEEME actualizado.

## Evidencia

## Notas

- Licencias: `uv` MIT/Apache-2.0; `openpyxl` MIT; `python-docx` MIT; `pypdf` BSD-3; `pillow` HPND (MIT-like). Confirmar cada una al elegir versiones.
