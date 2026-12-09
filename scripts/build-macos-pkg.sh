#!/bin/bash
# Arma el instalador .pkg de macOS (TASK-079, ADR-0051) con las herramientas
# del sistema (pkgbuild y productbuild), sin firma de Apple.
#
#   scripts/build-macos-pkg.sh [--arch arm64|amd64] [--version <versión>]
#                              [--extension-id <id>]... [--out <carpeta>]
#
# Deja <carpeta>/agent-helper-darwin-<arch>.pkg (por defecto en dist/), el
# nombre que enlaza el asistente de la extensión (TASK-081). El paquete se
# instala solo para el usuario actual, sin contraseña de administrador, en
# ~/Library/Application Support/AgentHelper:
#   bin/          agentd, agentd-host, uv y uvx (firma ad hoc)
#   licenses/     licencias de lo que se distribuye (uv)
#   uninstall.sh  el desinstalador (un .pkg no trae uno)
#   THIRD_PARTY_NOTICES.txt
#   VERSION
# y su postinstall registra el host para Google Chrome.
#
# Sin --extension-id se autoriza solo la extensión de desarrollo (id fijo por
# su "key"), y la versión lleva "-dev". El paquete público pasa el id de la
# Chrome Web Store (TASK-084).
# Apple silicon (arm64) es la arquitectura validada; amd64 se compila pero no
# se ha probado (ADR-0047).
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
SRC=$ROOT/installer/macos
DEV_EXTENSION_ID=hnpdfckddgpkleccllneojefccdpmefn
PKG_ID=io.github.diegobermudez03.agent_helper.engine
OUT=$ROOT/dist
arch=arm64
version=""
ids=()
while [ $# -gt 0 ]; do
  case $1 in
    --arch) arch=$2; shift 2 ;;
    --version) version=$2; shift 2 ;;
    --extension-id) ids+=("$2"); shift 2 ;;
    --out) OUT=$2; shift 2 ;;
    -h|--help) sed -n '2,22p' "$0"; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done
case $arch in
  arm64) host_arch=arm64 ;;
  amd64) host_arch=x86_64 ;;
  *) echo "unsupported arch: $arch (arm64 or amd64)" >&2; exit 2 ;;
esac

dev=0
if [ ${#ids[@]} -eq 0 ]; then
  ids=("$DEV_EXTENSION_ID")
  dev=1
fi
origins=""
for id in "${ids[@]}"; do
  if ! [[ $id =~ ^[a-p]{32}$ ]]; then
    echo "invalid extension id: $id" >&2
    exit 2
  fi
  origins+="${origins:+, }\"chrome-extension://$id/\""
done

if [ -z "$version" ]; then
  version="0.1.0-pkg.$(git -C "$ROOT" describe --always --dirty)"
fi
[ $dev = 1 ] && [[ $version != *-dev* ]] && version="$version-dev"
if ! [[ $version =~ ^[0-9A-Za-z.+-]+$ ]]; then
  echo "invalid version: $version" >&2
  exit 2
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
root=$tmp/root
app="$root/Library/Application Support/AgentHelper"
mkdir -p "$app/bin" "$app/licenses" "$tmp/scripts" "$tmp/component"

# Motor y host, sin cgo (SQLite es Go puro). Go firma ad hoc al enlazar en
# darwin/arm64; se vuelve a firmar igual para amd64 y para que todo quede
# con la misma forma.
ext_version=$(jq -r .version "$ROOT/extension/agent-helper/manifest.json")
vpkg=github.com/diegobermudez03/agent-helper/engine/internal/version
ldflags="-s -w -X $vpkg.Engine=$version -X $vpkg.Extension=$ext_version"
(cd "$ROOT/engine" && CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "$ldflags" -o "$app/bin/" ./cmd/agentd ./cmd/agentd-host)
"$ROOT/scripts/fetch-uv.sh" --arch "$arch" "$tmp/uv" >/dev/null
mv "$tmp/uv/uv" "$tmp/uv/uvx" "$app/bin/"
for b in agentd agentd-host uv uvx; do
  codesign --force --sign - "$app/bin/$b" 2>/dev/null
  chmod 0755 "$app/bin/$b"
done
cp "$ROOT/kit/licencias/"* "$app/licenses/"
# Avisos de terceros (TASK-083): se comprueba que estén al día con lo que se compila.
node "$ROOT/scripts/third-party-notices.mjs" --check >/dev/null
cp "$ROOT/THIRD_PARTY_NOTICES.txt" "$app/"
cp "$SRC/uninstall.sh" "$app/uninstall.sh"
chmod 0755 "$app/uninstall.sh"
printf '%s\n' "$version" > "$app/VERSION"

sed "s|@ORIGINS@|$origins|" "$SRC/scripts/postinstall" > "$tmp/scripts/postinstall"
chmod 0755 "$tmp/scripts/postinstall"

# El componente se instala en la carpeta personal (el dominio del usuario):
# la raíz del contenido es la de esa carpeta.
pkgbuild --quiet --root "$root" --scripts "$tmp/scripts" --identifier "$PKG_ID" \
  --version "$version" --install-location / --ownership recommended \
  "$tmp/component/engine.pkg"

sed -e "s|@VERSION@|$version|" -e "s|@ARCHS@|$host_arch|" -e "s|@COMPONENT@|engine.pkg|" \
  "$SRC/distribution.xml" > "$tmp/distribution.xml"
mkdir -p "$OUT"
pkg=$OUT/agent-helper-darwin-$arch.pkg
rm -f "$pkg"
productbuild --quiet --distribution "$tmp/distribution.xml" --resources "$SRC/resources" \
  --package-path "$tmp/component" "$pkg"
echo "pkg: $pkg ($version)"
