# TASK-047: Node incluido para servidores MCP de `npx`

- Estado: Hecha en macOS (2026-12-05, con la prueba real de Juan Diego). Windows queda en TASK-043 a TASK-046.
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

- [x] Pruebas del motor con una descarga simulada: prepara, error de red claro, versión nueva se rehace.
- [x] En un `HOME` limpio sin Node, un servidor MCP de `npx` (p. ej. `@modelcontextprotocol/server-everything`) arranca desde el panel (Juan Diego: el guard de la sesión no deja ejecutar paquetes de npm).
- [x] ADR con tamaño, licencias y decisión de cuándo descargar; kit/LEEME actualizado (ADR-0035).

## Evidencia

2026-12-03 (macOS 26.1 arm64):

- Diseño en ADR-0035: el motor descarga Node 26.14.0 LTS de nodejs.org (31 MB en macOS arm64, `.tar.xz` abierto con el `tar` del sistema; `.zip` en Go en Windows), comprueba el sha256 fijado en `engine/internal/nodeenv/node-release.txt`, lo deja en `<datos>/nodeenv/` (~160 MB sin las cabeceras de C) y lo prepara al arrancar, después de Python. `node`, `npm` y `npx` van primero en el `PATH` de `run_command` y de los servidores MCP, con la caché de npm y `npm install -g` en la carpeta del motor y `npm_config_yes=true`. Ayuda → Node.js con estado, MB descargados y Preparar/Reintentar/Reparar (`env.repair {component: "node"}`); `hostenv` se lo dice a la IA. Se activa con la instalación (`--node auto`: solo con `uv` al lado); los motores de prueba no descargan nada. Guiones y cuarentena pasaron a `internal/shim` e `internal/quarantine`, compartidos con Python. Extensión 0.18.0.
- `cd engine && go test -race ./...` en verde; `go vet ./...` y `gofmt -l .` limpios. Nuevas: `internal/nodeenv` (versión fijada con hash para las cuatro plataformas; sin carpeta, Linux o sin archivo → no disponible; prepara y no vuelve a descargar; sin red "no internet connection" y el guion `node` lo dice; HTTP 404; hash incorrecto no se abre y Reparar lo arregla; versión nueva con la anterior en uso, progreso de la descarga, interrupción del motor a mitad, y la vieja se borra en el arranque siguiente; `.zip` con rutas inseguras rechazado; guiones ejecutados de verdad con `.tar` y rutas con espacios y comillas), `hostenv` (`TestDescribeBundledNode`, tres estados y `node` fuera de la lista del sistema), `service` (`TestBundledNodeOverAPI`: Node espera a Python, error en estado, informe y en `node` de `run_command`, componente desconocido rechazado, `env.repair {component: node}` lo deja listo, el comando usa `node`, `npx` y la caché de npm del motor, el servidor MCP recibe las carpetas y variables; `TestNoBundledNode`).
- `GOOS=windows go vet` limpio en `internal/nodeenv`, `internal/pyenv`, `internal/shim` e `internal/quarantine` (los errores de `enginelink`, `internal/mcp` e `internal/run` ya estaban: TASK-043).
- `E2E_ONLY=nodeenv node scripts/extension-e2e.mjs`: 25/25 en Chrome real (espejo local con un Node simulado; Ayuda muestra "Listo: Node.js 26.0.0.", con el espejo en 503 el error, "Reintentar" y el detalle `HTTP 503`; reintentar lo deja listo; las instrucciones describen el Node incluido; el comando aprobado usa el `node` y el `npx` incluidos con la caché de npm del motor). Capturas revisadas: la sección Node.js se ve bajo Python.
- Batería completa `caffeinate -i node scripts/extension-e2e.mjs` en verde (788 comprobaciones, el motor de prueba con Python y Node simulados). `node scripts/kit-e2e.mjs` en verde (desinstalar borra también `nodeenv` con la caché de npm). `cd desktop && go test -race .` en verde.
- Tamaño medido con el archivo real (descargado, hash comprobado y abierto sin ejecutarlo): 224 MB abierto, de ellos 64 MB de `include/`, que se borra. `codesign -dv`: firmado por la OpenJS Foundation con hardened runtime.

2026-12-05, prueba real de Juan Diego (motor real tras `register-host.sh`, extensión 0.18.1):

- El motor descargó Node.js 26.14.0 de nodejs.org y lo dejó listo en 7 s (`agentd.log`: `nodeenv: Node.js 26.14.0 ready in 7s`); `env.status` por el socket: `node: ready, 26.14.0`.
- Conectores → `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-everything"]}` → Probar: "Funciona (mcp-servers/everything 2.4.1): 16 herramientas" (echo, get-sum, get-tiny-image, gzip-file-as-resource, toggle-simulated-logging…). El equipo tiene además su propio Node, pero el motor pone el incluido primero en el `PATH`, así que el servidor arrancó con ese, igual que en un equipo sin Node.
- Primer intento: Ayuda → Node.js se quedó en "Consultando…" porque el panel se abrió con el motor anterior, que no informa de `node`. Corregido en la extensión 0.18.1: lo dice y vuelve a preguntar solo. De paso, las pruebas del host y las E2E descargan su trabajo de launchd al terminar (dejaban trabajos registrados).

## Notas

Pendiente de Juan Diego (no lo puede hacer la sesión: ejecuta binarios y paquetes descargados):

1. `cd engine && AGENTD_TEST_REAL_NODE=1 go test -run RealNode -v -timeout 10m ./internal/nodeenv/` (descarga Node de nodejs.org y ejecuta `node -v`, `npm --version`, `npx --version`).
2. `scripts/register-host.sh`, recargar la extensión (0.18.0), Ayuda → Node.js debe pasar a "Listo: Node.js 26.14.0" tras Python. Luego Conectores → añadir `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-everything"]}` y "Probar": debe arrancar aunque el equipo no tenga Node propio.
