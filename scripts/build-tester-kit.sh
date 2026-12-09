#!/bin/bash
# Arma el kit para las sesiones de validación (TASK-017): todo lo que hace
# falta para probar Agent Helper en un Mac sin Go ni el repositorio.
#
#   scripts/build-tester-kit.sh [--out <carpeta>]
#
# Deja en <carpeta> (por defecto dist/) la carpeta agent-helper-kit-<versión>
# y su .zip:
#   bin/          agentd, agentd-host, uv y uvx universales (Apple silicon e Intel)
#   licencias/    licencias de lo que se distribuye (uv)
#   extension/    la extensión, sin los permisos del sitio de pruebas
#   practica/     archivos de ejemplo para las tareas de la sesión
#   instalar.sh, desinstalar.sh, LEEME.txt
#
# Los binarios no llevan firma de Apple (D6): instalar.sh les quita la marca
# de "descargado de internet" para que Chrome pueda lanzarlos.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT=$ROOT/dist
while [ $# -gt 0 ]; do
  case $1 in
    --out) OUT=$2; shift 2 ;;
    -h|--help) sed -n '2,16p' "$0"; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

version="0.1.0-kit.$(git -C "$ROOT" describe --always --dirty)"
kit=$OUT/agent-helper-kit-$version
rm -rf "$kit" "$kit.zip"
mkdir -p "$kit/bin" "$kit/extension"

# Binarios universales. Cada mitad se compila sin cgo (SQLite es Go puro) y
# el resultado se firma ad hoc: Apple silicon no ejecuta binarios sin firma.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# El motor sabe qué extensión trae su kit: la extensión avisa si la que está
# cargada en Chrome es otra (TASK-041).
ext_version=$(jq -r .version "$ROOT/extension/agent-helper/manifest.json")
ldflags="-s -w -X github.com/diegobermudez03/agent-helper/engine/internal/version.Engine=$version -X github.com/diegobermudez03/agent-helper/engine/internal/version.Extension=$ext_version"
for arch in arm64 amd64; do
  mkdir -p "$tmp/$arch"
  (cd "$ROOT/engine" && CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "$ldflags" -o "$tmp/$arch/" ./cmd/agentd ./cmd/agentd-host)
done
for b in agentd agentd-host; do
  lipo -create -output "$kit/bin/$b" "$tmp/arm64/$b" "$tmp/amd64/$b"
  codesign --force --sign - "$kit/bin/$b"
done
# uv prepara el Python incluido la primera vez (TASK-031, ADR-0031).
"$ROOT/scripts/fetch-uv.sh" --universal "$tmp/uv"
mv "$tmp/uv/uv" "$tmp/uv/uvx" "$kit/bin/"

# La extensión, sin los matches de 127.0.0.1 que solo usa el sitio de pruebas.
cp -R "$ROOT/extension/agent-helper/content" "$ROOT/extension/agent-helper/sidepanel" "$ROOT/extension/agent-helper/background.js" "$ROOT/extension/agent-helper/i18n.js" "$ROOT/extension/agent-helper/install.js" "$ROOT/extension/agent-helper/_locales" "$kit/extension/"
jq '.content_scripts |= map(.matches |= map(select(startswith("http://127.0.0.1") | not)))' \
  "$ROOT/extension/agent-helper/manifest.json" > "$kit/extension/manifest.json"

cp -R "$ROOT/kit/practica" "$kit/practica"
cp -R "$ROOT/kit/licencias" "$kit/licencias"
node "$ROOT/scripts/third-party-notices.mjs" --check >/dev/null
cp "$ROOT/THIRD_PARTY_NOTICES.txt" "$kit/"
cp "$ROOT/kit/instalar.sh" "$ROOT/kit/desinstalar.sh" "$ROOT/kit/LEEME.txt" "$kit/"
chmod 0755 "$kit/instalar.sh" "$kit/desinstalar.sh" "$kit/bin/agentd" "$kit/bin/agentd-host" "$kit/bin/uv" "$kit/bin/uvx"
printf '%s\n' "$version" > "$kit/VERSION"

(cd "$OUT" && ditto -c -k --keepParent "$(basename "$kit")" "$(basename "$kit").zip")
echo "kit: $kit"
echo "zip: $kit.zip"
