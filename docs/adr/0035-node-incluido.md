# ADR-0035: Node incluido para servidores MCP de `npx`

- Fecha: 2026-12-03
- Estado: Aceptada (TASK-047). Concreta el punto 1 de ADR-0027 para Node; sigue el patrón de ADR-0031 (Python incluido).

## Contexto

La mayoría de los servidores MCP que el catálogo (TASK-036) ofrecerá se lanzan con `npx -y <paquete>`. En un equipo sin Node, ese servidor no arranca, y una persona no técnica no va a instalar Node. La IA también escribe `node` o `npx` por reflejo en sus comandos. Quedaban por decidir: de dónde sale Node, cuándo se descarga, cuánto ocupa, cómo se llama el comando, qué ve la IA si no está listo y qué pasa con las licencias.

## Decisión

1. **El motor descarga Node él mismo** desde `https://nodejs.org/dist/v<versión>/` (o el espejo de `--node-mirror`/`$AGENTD_NODE_MIRROR`), sin `uv` ni otra herramienta. La versión y el sha256 de cada archivo están fijados en `engine/internal/nodeenv/node-release.txt` (Node **26.14.0 LTS**, "Lithium"): `darwin-arm64.tar.xz`, `darwin-x64.tar.xz`, `win-x64.zip`, `win-arm64.zip`. El hash se comprueba antes de abrir el archivo. En macOS se usa `.tar.xz` (31 MB frente a 58 MB del `.tar.gz`) y lo abre el `tar` del sistema, que rechaza rutas con `..` o absolutas; en Windows el `.zip` se abre en Go con las mismas reglas (sin enlaces). Así no se suma ninguna dependencia al motor.
2. **Cuándo**: al arrancar, como Python, pero **después** de que termine la preparación de Python (que la IA usa más), para no repartir la conexión. Se descartó la descarga perezosa ("al configurar el primer servidor de `npx`"): la IA no podría usar `node` sin que antes alguien configurara un conector, un servidor recién añadido fallaría su primer arranque mientras se descarga, y habría que inventar un disparador desde los comandos. Si falla (sin red, espejo caído), queda en error con Reintentar en el panel y se reintenta en el siguiente arranque.
3. **Se activa con el entorno de la instalación**: `agentd serve --node auto|on|off` (`$AGENTD_NODE`); `auto` lo enciende solo cuando la instalación trae `uv` junto a `agentd` (el kit y `register-host.sh`). Un motor de prueba o de desarrollo no descarga nada: sin `uv` al lado, con un `uv` simulado o con `register-host.sh --engine-dir` (que fija `AGENTD_NODE=off`). `AGENTD_NODE_RELEASE=<archivo>` reemplaza versión y hashes (solo desarrollo: la prueba en Chrome sirve un Node simulado desde un espejo local).
4. **Carpeta** `<datos>/nodeenv/`: `versions/<clave>/node/` (Node abierto, con `ready.json` al lado), `bin/` (guiones), `npm-cache/`, `global/` (lo que instala `npm install -g`) y `downloads/` (temporal, se borra). La clave es un hash de la forma de la carpeta, el archivo y su sha256: una versión nueva del motor con otro Node descarga el nuevo y mientras tanto sigue usando el anterior, que se borra en el arranque siguiente. Se quitan `include/` (cabeceras de C, 64 MB; `node-gyp` las descarga si un módulo nativo las necesita), `share/` y `CHANGELOG.md`; `LICENSE` se queda.
5. **Los comandos se llaman `node`, `npm` y `npx`**: `bin/` tiene guiones que lanzan el `node` del entorno (`npm` y `npx` como `node <npm-cli.js|npx-cli.js>`, no por su `#!/usr/bin/env node`). Van en el `PATH` de `run_command` y de los servidores MCP junto al `bin/` del Python incluido, después del perfil de la shell (ADR-0031), y detrás de ellos `global/bin`. Variables: `npm_config_cache` y `npm_config_prefix` en la carpeta del motor (se borran al desinstalar), `npm_config_yes=true` (ni los servidores MCP ni los comandos tienen terminal para confirmar la instalación de `npx`), y sin avisos de actualización ni de financiación. La terminal del usuario y su Node no cambian. Los guiones y la marca de cuarentena se comparten con Python (`internal/shim`, `internal/quarantine`); el binario de nodejs.org viene firmado y notarizado por la OpenJS Foundation, pero los módulos nativos que instale `npx` no.
6. **Mientras no está listo**, `node`, `npm` y `npx` imprimen en inglés que se está instalando o por qué falló ("ask the user to press Repair under Node.js") y salen con 1; nunca caen en otro Node del sistema. Un servidor MCP de `npx` que arranque antes falla con ese texto en su salida, y el gestor de MCP lo reintenta en la siguiente llamada.
7. **La IA lo sabe** por `hostenv` (ADR-0018, TASK-042): "node, npm and npx run Node.js 26.14.0 included with Agent Helper…", o que se está instalando, o que falló. `node` deja de listarse como utilidad del sistema. Cambia el prompt: llega a un chat abierto solo con `fresh_conversation`.
8. **Panel**: Ayuda → Node.js muestra el estado (`env.status` trae `node` junto a `python`: paso N de 3, MB descargados, versión, error con detalle) y Preparar / Reintentar / Reparar (`env.repair {component: "node"}`; sin `component` sigue siendo Python). El informe para soporte lleva estado, versión y error corto.
9. **Desinstalar** borra `<datos>/nodeenv` con `<datos>/pyenv`.

### Tamaño (medido el 2026-12-03 con 26.14.0)

| | Descarga | En disco |
|---|---|---|
| macOS arm64 | 30,7 MB (`.tar.xz`) | 224 MB abierto, ~160 MB sin `include/` |
| macOS Intel | 32,7 MB (`.tar.xz`) | similar |
| Windows x64 / arm64 | 41,1 / 36,8 MB (`.zip`) | sin medir (TASK-043) |

Más la caché de npm, que crece con cada paquete de `npx` (un servidor MCP típico, 5–50 MB).

### Licencias

Node.js es MIT; su `LICENSE` lista las licencias de lo que trae dentro (V8, libuv, OpenSSL 3 con Apache-2.0, ICU, npm con Artistic-2.0, undici, zlib, brotli, c-ares, nghttp2, llhttp, simdjson y otras, todas permisivas). El producto no redistribuye Node: el motor lo descarga de nodejs.org en el equipo de la persona y `LICENSE` queda en su carpeta. El LEEME del kit lo dice. Los paquetes que `npx` descargue son elección de la persona al configurar un conector, con sus propias licencias.

## Alternativas

- **Node dentro del kit**: +31–41 MB por plataforma en cada kit y en cada actualización. Se descarga una vez.
- **Usar el Node del sistema si existe**: ahorra la descarga a quien ya lo tiene, pero la versión y la configuración de npm varían; con uno propio, lo que se prueba es lo que corre. El Node del usuario sigue en su terminal.
- **Descargar con `uv`/`uvx`** (hay paquetes de PyPI que traen Node): otra capa sin necesidad; Go descarga y comprueba el hash en pocas líneas.
- **`.tar.gz` abierto en Go en macOS**: sin depender del `tar` del sistema, pero 27 MB más de descarga; `.tar.xz` en Go exigiría una dependencia nueva.
- **Descarga perezosa**: ver el punto 2.

## Consecuencias

- La primera vez hace falta internet para unos 100 MB en total (Python ~70 MB y Node ~31 MB).
- Subir de versión de Node rehace la carpeta en cada equipo al actualizar el motor: es otra descarga.
- Windows: guiones `.cmd`, `node.exe` en la raíz del `.zip` y `npm install -g` en el prefijo; sin probar hasta TASK-043.
- Prueba real con nodejs.org solo a pedido: `AGENTD_TEST_REAL_NODE=1 go test -run RealNode -v ./internal/nodeenv/` (ejecuta un binario descargado, así que la corre Juan Diego).
