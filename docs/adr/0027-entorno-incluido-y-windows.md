# ADR-0027: Entorno de trabajo incluido, qué va dentro del motor y Windows como plataforma de primera

- Fecha: 2026-12-03
- Estado: Aceptada (decisión de Juan Diego; diseño de Claude). Complementa ADR-0021 (la IA trabaja como Claude Code, con terminal) y reemplaza el alcance original de TASK-031 (herramientas propias para crear Word y Excel). Adelanta Windows desde F4. ADR-0049 (2026-12-07) cambia el momento: el desarrollo sigue en macOS, la adaptación a Windows va al final y la integración continua compila y prueba Windows desde ya. ADR-0047 decide D7: sin firma comercial de Windows al inicio.

## Contexto

ADR-0021 fijó la forma del producto: la IA del chat web trabaja en el equipo como un agente de código (Claude Code), con cualquier comando de terminal, red, archivos y MCP; las operaciones propias del motor son facilidades. Tras TASK-029 se planeó una herramienta propia para crear Word y Excel, y Juan Diego señaló el riesgo: llenar el motor de operaciones específicas en vez de dar capacidad general.

El hueco real no son las herramientas sino el **entorno**. Claude Code funciona porque el equipo de un desarrollador trae Python, Node y utilidades. El de una persona no técnica no:

- En macOS, `/usr/bin/python3` es un atajo que abre el diálogo "instalar herramientas de desarrollo"; no hay Node, así que los servidores MCP que se lanzan con `npx` o `uvx` no arrancan. Lo que trae el sistema sirve poco: `textutil` convierte HTML en `.docx` (comprobado), `sips` trata imágenes; nada para Excel.
- En Windows hay PowerShell y nada más.

En la prueba de TASK-029 la IA pudo usar `pdftotext` y Python solo porque el equipo de Juan Diego los tiene. Además, en los chats gratuitos cada mensaje es escaso (ChatGPT gratis: ~10 mensajes cada 5 h con el modelo principal, `docs/research/limites-planes-gratuitos.md`): cada intento a ciegas de la IA ("¿hay pypdf?", "¿hay pdftotext?") gasta uno.

Juan Diego decidió además (2026-12-03) que el producto es para macOS **y Windows**, y que continuará el desarrollo desde un equipo Windows.

## Decisión

1. **El producto distribuye el entorno que la IA necesita**, en la medida de lo posible, en macOS y Windows:
   - El kit trae `uv` (un solo binario, MIT/Apache-2.0, para macOS arm64/x86_64 y Windows x86_64/arm64).
   - La primera vez que haga falta, el motor prepara con `uv` su propio Python (no toca el del usuario) con un conjunto fijo de bibliotecas de documentos y datos (como mínimo `openpyxl`, `python-docx`, `pypdf`, `pillow`; la lista final en TASK-031), en la carpeta de datos del motor. La descarga se avisa en el panel.
   - Los comandos de la IA (`run_command`) ven ese Python primero en su `PATH`, y `uvx` funciona: los servidores MCP de Python arrancan sin que el usuario instale nada.
   - Node (para los servidores MCP de `npx`) sigue la misma regla, como segundo paso de TASK-031.
   - Todo script pasa por la aprobación de comandos según el modo de permisos, como hoy.
2. **La IA sabe qué tiene el equipo**: el primer mensaje de cada conversación describe el sistema (macOS o Windows y versión), la shell de `run_command`, el Python incluido y sus bibliotecas, y qué utilidades conocidas hay (TASK-042). Cambia el prompt del protocolo v2 (ADR-0018).
3. **Qué va dentro del motor (regla)**: una herramienta propia solo si es muy frecuente **y** ahorra mensajes frente a hacerlo por terminal (leer un PDF con un script cuesta 2–3 mensajes; con `read_file`, uno), o si necesita una garantía que solo el motor da (límites de raíz, aprobación con vista previa, deshacer). Todo lo demás (editar celdas, crear documentos con formato, gráficos, conversiones) va por terminal con el entorno incluido o por MCP. Leer documentos (TASK-029) y buscar en ellos (TASK-033) cumplen la regla; crear Word y Excel con herramientas propias, no.
4. **Windows es plataforma de primera desde ahora**, no de F4: toda función nueva se diseña para los dos sistemas, y el trabajo de adaptación va en fichas propias (TASK-043 a TASK-046) que se ejecutan desde un equipo Windows. La app de escritorio Wails (consola de desarrollo, ADR-0011) queda fuera de Windows.

## Alternativas

- **Solo lo que trae el sistema** (`textutil` para Word, PowerShell): sin descargas, pero editar Excel, hacer gráficos o usar MCP de Python queda imposible.
- **Herramientas propias por formato** (crear Word, editar celdas…): cada una es código, pruebas y descripciones en el prompt; nunca cubre lo que el usuario pida después. Contradice ADR-0021.
- **Pedir al usuario que instale Python o Node**: inviable para el público objetivo.
- **Meter Python en el kit** en vez de descargarlo: el kit pasaría de unos MB a más de 50 MB por plataforma, para algo que no todas las tareas usan.

## Consecuencias

- TASK-031 cambia de alcance: "Entorno de trabajo incluido". La creación de documentos la hace la IA con scripts.
- El primer uso que necesite Python descarga ~30–60 MB (la medida final en TASK-031): requiere red y se avisa.
- Licencias: `uv` y las bibliotecas elegidas deben ser compatibles (MIT, BSD, Apache); se listan en el ADR de TASK-031 y en el LEEME del kit.
- Windows añade decisiones propias: canal del motor (named pipe con ACL o socket Unix de Windows), shell de los comandos (PowerShell), árbol de procesos (Job Objects), llavero (Administrador de credenciales), registro del host en Chrome (registro de Windows), aviso de SmartScreen sin firma Authenticode (decisión D7 de Juan Diego).
