#!/bin/bash
# Registra el host de Native Messaging de Agent Helper para desarrollo (macOS).
#
# Compila agentd y agentd-host juntos (el host lanza el agentd que está a su
# lado) fuera del repo: Chrome no puede ejecutar nada dentro de ~/Documents
# (permisos TCC de macOS; el puerto se cierra con "Native host has exited").
# Por defecto en ~/Library/Application Support/agent-helper-dev/bin. Escribe
# el manifiesto del host, con allowed_origins limitado a las extensiones
# dadas, en la carpeta NativeMessagingHosts de Chrome (o de un perfil concreto
# con --profile; Chrome también la busca en su carpeta de datos).
#
# Uso:
#   scripts/register-host.sh [--profile <carpeta de datos de Chrome>]
#                            [--engine-dir <dir del motor>]
#                            [--bin-dir <carpeta de los binarios>]
#                            [--extension-id <id>]...
#                            [--picker <comando>] [--opener <comando>]
#   scripts/register-host.sh --unregister [--profile <carpeta>]
#
# Sin --extension-id se autorizan las dos extensiones de desarrollo:
# extension/agent-helper y extension/host-test (ids fijos por su "key").
# Con --engine-dir el manifiesto apunta a un envoltorio que fija
# AGENT_HELPER_DIR (y AGENTD_KEYRING=memory, AGENTD_TRASH=off, AGENTD_UV=off,
# AGENTD_NODE=off),
# para no tocar el motor, la base, el llavero ni la papelera reales. Con --picker el
# envoltorio fija AGENT_HELPER_PICKER: el host usa ese comando en lugar del
# diálogo de carpetas del sistema (pruebas). Con --opener fija
# AGENT_HELPER_OPENER: el comando que abre los archivos de una tarea
# (host.open_path, TASK-064) recibe --open o --reveal y la ruta.
#
# Junto a los binarios deja uv y uvx (kit/uv-release.txt, con scripts/fetch-uv.sh):
# el motor prepara con ellos el Python incluido en su carpeta de datos la
# primera vez (TASK-031, ADR-0031; descarga ~70 MB). Sin red, sigue sin uv.
# Un motor de prueba (--engine-dir) no lo usa (AGENTD_UV=off), salvo que el
# entorno de Chrome traiga otro AGENTD_UV (un uv simulado en las pruebas).
# Con uv al lado, el motor descarga también Node.js de nodejs.org (TASK-047,
# ADR-0035; ~30 MB); un motor de prueba no (AGENTD_NODE=off).
#
# Cada registro compila una versión distinta (0.1.0-dev+<commit>.<fecha>) y,
# al final, cierra el motor que use estos binarios: el siguiente contacto de
# la extensión lanza el nuevo. Aunque no se cerrara, el host reinicia un motor
# de otra versión en cuanto no tenga tareas en marcha (TASK-041).
set -euo pipefail

NAME=io.github.diegobermudez03.agent_helper
TEST_EXTENSION_ID=pjblliehkdopjgodmphmpkmchkofknmd
APP_EXTENSION_ID=hnpdfckddgpkleccllneojefccdpmefn
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT="$HOME/Library/Application Support/agent-helper-dev/bin"

profile=""
engine_dir=""
picker=""
opener=""
ids=()
unregister=0
while [ $# -gt 0 ]; do
  case $1 in
    --profile) profile=$2; shift 2 ;;
    --engine-dir) engine_dir=$2; shift 2 ;;
    --bin-dir) OUT=$2; shift 2 ;;
    --extension-id) ids+=("$2"); shift 2 ;;
    --picker) picker=$2; shift 2 ;;
    --opener) opener=$2; shift 2 ;;
    --unregister) unregister=1; shift ;;
    -h|--help) sed -n '2,28p' "$0"; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

case $OUT in
  "$HOME/Documents"*|"$HOME/Desktop"*|"$HOME/Downloads"*)
    echo "warning: chrome cannot run a host under $OUT (macOS privacy protection)" >&2 ;;
esac

if [ -n "$profile" ]; then
  hosts_dir=$profile/NativeMessagingHosts
else
  hosts_dir="$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts"
fi
manifest=$hosts_dir/$NAME.json

if [ $unregister = 1 ]; then
  rm -f "$manifest"
  echo "removed $manifest"
  exit 0
fi

[ ${#ids[@]} -eq 0 ] && ids=("$APP_EXTENSION_ID" "$TEST_EXTENSION_ID")
for id in "${ids[@]}"; do
  if ! [[ $id =~ ^[a-p]{32}$ ]]; then
    echo "invalid extension id: $id" >&2
    exit 2
  fi
done

mkdir -p "$OUT"
version="0.1.0-dev+$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo local).$(date -u +%Y%m%d%H%M%S)"
ext_version=$(sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' "$ROOT/extension/agent-helper/manifest.json" | head -1)
pkg=github.com/diegobermudez03/agent-helper/engine/internal/version
# Se compila aparte y se mueve al final: así un motor que arranque durante la
# compilación no queda con un binario a medio copiar.
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
(cd "$ROOT/engine" && CGO_ENABLED=0 go build -ldflags "-X $pkg.Engine=$version -X $pkg.Extension=$ext_version" -o "$build/" ./cmd/agentd ./cmd/agentd-host)
mv -f "$build/agentd" "$build/agentd-host" "$OUT/"
want_uv=$(awk '$1 == "version" { print $2 }' "$ROOT/kit/uv-release.txt")
# Un motor de prueba no usa el uv instalado: no hace falta descargarlo.
if [ -z "$engine_dir" ] && { [ ! -x "$OUT/uv" ] || [ "$(cat "$OUT/uv.version" 2>/dev/null)" != "$want_uv" ]; }; then
  "$ROOT/scripts/fetch-uv.sh" "$OUT" || echo "warning: could not get uv $want_uv; the engine runs without the bundled Python" >&2
fi

path=$OUT/agentd-host
if [ -n "$engine_dir$picker$opener" ]; then
  # El nombre del envoltorio lleva un resumen de sus variables para que dos
  # registros de prueba no se pisen.
  tag=$(printf '%s\n%s\n%s' "$engine_dir" "$picker" "$opener" | shasum | cut -c1-8)
  path=$OUT/agentd-host-$tag.sh
  {
    printf '#!/bin/sh\n'
    # Un motor de prueba guarda los secretos de MCP en memoria (nunca en el
    # llavero real), no usa la papelera del sistema ni descarga el Python y
    # el Node incluidos.
    [ -n "$engine_dir" ] && printf 'export AGENT_HELPER_DIR=%q\nexport AGENTD_KEYRING=memory\nexport AGENTD_TRASH=off\nexport AGENTD_UV="${AGENTD_UV:-off}"\nexport AGENTD_NODE="${AGENTD_NODE:-off}"\n' "$engine_dir"
    [ -n "$picker" ] && printf 'export AGENT_HELPER_PICKER=%q\n' "$picker"
    [ -n "$opener" ] && printf 'export AGENT_HELPER_OPENER=%q\n' "$opener"
    printf 'exec %q "$@"\n' "$OUT/agentd-host"
  } > "$path"
  chmod 0755 "$path"
fi

origins=""
for id in "${ids[@]}"; do
  origins+="${origins:+, }\"chrome-extension://$id/\""
done

mkdir -p "$hosts_dir"
cat > "$manifest" <<EOF
{
  "name": "$NAME",
  "description": "Agent Helper engine bridge",
  "path": "$path",
  "type": "stdio",
  "allowed_origins": [$origins]
}
EOF
echo "registered $manifest -> $path (engine $version, extension $ext_version)"

# El motor que corría con los binarios anteriores se cierra (sus tareas siguen
# en la base y se reanudan); el host lanza el nuevo cuando Chrome lo necesite.
# Antes se cierran los hosts viejos que sigan conectados a Chrome: si no, uno
# de ellos relanzaría el motor nuevo con su código viejo (p. ej. como hijo
# suyo, con la cuarentena de Chrome, ADR-0032). La extensión se reconecta
# sola y Chrome abre el host nuevo.
pkill -TERM -f "^$OUT/agentd-host" 2>/dev/null || true
sleep 0.3
if [ -n "$engine_dir" ]; then
  pkill -TERM -f "agentd serve --dir $engine_dir" 2>/dev/null || true
else
  pkill -TERM -f "$OUT/agentd serve" 2>/dev/null || true
fi
