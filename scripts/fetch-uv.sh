#!/bin/bash
# Deja uv y uvx (la versión fijada en kit/uv-release.txt) en una carpeta
# (TASK-031, ADR-0031). Descarga de GitHub una sola vez a una caché y
# comprueba el sha256 de cada archivo antes de usarlo.
#
#   scripts/fetch-uv.sh <carpeta>               # el del Mac que lo corre
#   scripts/fetch-uv.sh --universal <carpeta>   # Apple silicon + Intel (kit)
#   scripts/fetch-uv.sh --arch arm64|amd64 <carpeta>   # una arquitectura (.pkg)
#
# Escribe también <carpeta>/uv.version con la versión. No ejecuta uv.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
RELEASE=$ROOT/kit/uv-release.txt
universal=0
arch=$(uname -m)
case ${1:-} in
  --universal) universal=1; shift ;;
  --arch) arch=${2:-}; shift 2 ;;
esac
[ $# -eq 1 ] || { sed -n '2,10p' "$0" >&2; exit 2; }
out=$1

version=$(awk '$1 == "version" { print $2 }' "$RELEASE")
cache="${XDG_CACHE_HOME:-$HOME/Library/Caches}/agent-helper-dev/uv/$version"
mkdir -p "$cache" "$out"

# fetch <archivo>: deja el archivo verificado en la caché e imprime su ruta.
fetch() {
  local name=uv-$1 want got
  want=$(awk -v a="$1" '$1 == a { print $2 }' "$RELEASE")
  [ -n "$want" ] || { echo "fetch-uv: $1 is not in $RELEASE" >&2; exit 1; }
  if [ ! -f "$cache/$name" ]; then
    curl -fsSL --retry 2 -o "$cache/.$name.part" "https://github.com/astral-sh/uv/releases/download/$version/$name"
    mv "$cache/.$name.part" "$cache/$name"
  fi
  got=$(shasum -a 256 "$cache/$name" | cut -d' ' -f1)
  if [ "$got" != "$want" ]; then
    rm -f "$cache/$name"
    echo "fetch-uv: checksum mismatch for $name (got $got)" >&2
    exit 1
  fi
  printf '%s\n' "$cache/$name"
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# extract <triple>: saca uv y uvx a $tmp/<triple>/.
extract() {
  local archive
  archive=$(fetch "$1.tar.gz")
  mkdir -p "$tmp/$1"
  tar -xzf "$archive" -C "$tmp/$1" --strip-components 1 "uv-$1/uv" "uv-$1/uvx"
}

if [ $universal = 1 ]; then
  extract aarch64-apple-darwin
  extract x86_64-apple-darwin
  for b in uv uvx; do
    lipo -create -output "$tmp/$b" "$tmp/aarch64-apple-darwin/$b" "$tmp/x86_64-apple-darwin/$b"
    # lipo invalida la firma; Apple silicon no ejecuta binarios sin firma.
    codesign --force --sign - "$tmp/$b"
  done
  src=$tmp
else
  case $arch in
    arm64) triple=aarch64-apple-darwin ;;
    x86_64|amd64) triple=x86_64-apple-darwin ;;
    *) echo "fetch-uv: unsupported architecture $arch" >&2; exit 1 ;;
  esac
  extract $triple
  src=$tmp/$triple
fi
# Se copian con otro nombre y se mueven: un uv en uso sigue con su archivo.
for b in uv uvx; do
  chmod 0755 "$src/$b"
  cp "$src/$b" "$out/.$b.new"
  mv -f "$out/.$b.new" "$out/$b"
done
printf '%s\n' "$version" > "$out/uv.version"
echo "uv $version -> $out"
