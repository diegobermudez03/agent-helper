#!/bin/bash
# Instala Agent Helper (versión de prueba) para el usuario actual de este Mac.
#
#   bash instalar.sh [--reiniciar-practica]
#
# - Copia el motor, el host y uv a ~/Library/Application Support/AgentHelper/bin.
#   La primera vez que arranca, el motor descarga con uv un Python propio con
#   bibliotecas de documentos (~70 MB) y después Node.js (~30 MB, para los
#   conectores que se lanzan con npx) en su carpeta de datos.
# - Registra el host para Google Chrome (solo la extensión de Agent Helper).
# - Copia la extensión a ~/AgentHelper/extension para cargarla en Chrome.
# - Copia los archivos de práctica a ~/AgentHelper/practica. Si ya existen,
#   los deja; con --reiniciar-practica guarda la carpeta anterior con la fecha
#   y pone una copia limpia.
# No pide contraseña de administrador ni instala nada fuera de tu carpeta.
set -euo pipefail

NAME=io.github.diegobermudez03.agent_helper
EXTENSION_ID=hnpdfckddgpkleccllneojefccdpmefn
KIT=$(cd "$(dirname "$0")" && pwd)
BIN="$HOME/Library/Application Support/AgentHelper/bin"
HOSTS="$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts"
WORK="$HOME/AgentHelper"

reset_practice=0
while [ $# -gt 0 ]; do
  case $1 in
    --reiniciar-practica) reset_practice=1; shift ;;
    -h|--help) sed -n '2,12p' "$0"; exit 0 ;;
    *) echo "Opción desconocida: $1" >&2; exit 2 ;;
  esac
done

if [ "$(uname)" != Darwin ]; then
  echo "Este kit solo funciona en macOS." >&2
  exit 1
fi
for f in bin/agentd bin/agentd-host bin/uv bin/uvx extension/manifest.json practica; do
  if [ ! -e "$KIT/$f" ]; then
    echo "Falta $f junto a instalar.sh: descomprime el kit completo y vuelve a intentarlo." >&2
    exit 1
  fi
done
if [ ! -d "/Applications/Google Chrome.app" ] && [ ! -d "$HOME/Applications/Google Chrome.app" ]; then
  echo "Aviso: no encontré Google Chrome en Aplicaciones. Hace falta para usar Agent Helper." >&2
fi

# Los binarios se copian con otro nombre y se mueven: un motor que esté
# corriendo sigue con su archivo hasta cerrarse.
mkdir -p "$BIN"
for b in agentd agentd-host uv uvx; do
  cp "$KIT/bin/$b" "$BIN/.$b.new"
  chmod 0755 "$BIN/.$b.new"
  mv -f "$BIN/.$b.new" "$BIN/$b"
done

mkdir -p "$WORK"
rm -rf "$WORK/extension"
cp -R "$KIT/extension" "$WORK/extension"

if [ -e "$WORK/practica" ] && [ $reset_practice = 1 ]; then
  mv "$WORK/practica" "$WORK/practica-anterior-$(date +%Y%m%d-%H%M%S)"
fi
practice_note="Archivos de práctica: $WORK/practica"
if [ -e "$WORK/practica" ]; then
  practice_note="$practice_note (ya existían; no los toqué)"
else
  cp -R "$KIT/practica" "$WORK/practica"
fi

# Lo copiado de un .zip descargado lleva la marca de cuarentena y, sin firma
# de Apple, macOS no dejaría a Chrome ejecutar el host.
xattr -dr com.apple.quarantine "$BIN" "$WORK" 2>/dev/null || true

mkdir -p "$HOSTS"
cat > "$HOSTS/$NAME.json" <<EOF
{
  "name": "$NAME",
  "description": "Agent Helper engine bridge",
  "path": "$BIN/agentd-host",
  "type": "stdio",
  "allowed_origins": ["chrome-extension://$EXTENSION_ID/"]
}
EOF

if ! "$BIN/agentd-host" --version >/dev/null 2>&1; then
  echo "El host quedó copiado pero no arranca en este Mac. Revisa Ajustes del Sistema > Privacidad y seguridad." >&2
  exit 1
fi

# Un motor de una instalación anterior seguiría corriendo con el binario
# viejo: se cierra al final (sus tareas siguen guardadas) y el host lanza el
# nuevo cuando Chrome lo necesite. Si no se cerrara, el host lo reinicia en
# cuanto no tenga una tarea en marcha.
pkill -TERM -f "$BIN/agentd serve" 2>/dev/null || true

cat <<EOF
Listo. Agent Helper $(cat "$KIT/VERSION" 2>/dev/null || echo "") quedó instalado.
$practice_note

Falta cargar la extensión en Chrome (una sola vez):
  1. Abre chrome://extensions y activa "Modo de desarrollador" (arriba a la derecha).
  2. Pulsa "Cargar extensión sin empaquetar" y elige la carpeta:
       $WORK/extension
     (en el diálogo, Cmd+Shift+H va a tu carpeta personal; ahí está AgentHelper).
  3. Abre chatgpt.com, gemini.google.com o chat.deepseek.com y pulsa el ícono de Agent Helper.
Si Chrome ya tenía la extensión cargada, pulsa el botón de recargar de su tarjeta.

La primera vez, Agent Helper descarga Python y bibliotecas para documentos
(unos 70 MB) para que la IA pueda crear y editar Word, Excel y PDF, y Node.js
(unos 30 MB) para los conectores. Lo ves en el panel: Ayuda > Python y
Ayuda > Node.js.
EOF
