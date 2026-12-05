#!/bin/bash
# Desinstala Agent Helper (versión de prueba) del usuario actual.
#
#   bash desinstalar.sh [--borrar-datos]
#
# Detiene el motor, quita el registro del host en Chrome, los binarios, el
# Python y el Node incluidos y la copia de la extensión. Deja ~/AgentHelper/practica y
# los datos del motor (proyectos e historial) con los secretos y las sesiones de los conectores
# en el llavero. Con --borrar-datos borra también esos datos, toda la carpeta ~/AgentHelper y
# los elementos del llavero de Agent Helper (servicio "agent-helper").
# La extensión hay que quitarla a mano en chrome://extensions.
set -euo pipefail

NAME=io.github.diegobermudez03.agent_helper
APP="$HOME/Library/Application Support/AgentHelper"
BIN="$APP/bin"
MANIFEST="$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/$NAME.json"
WORK="$HOME/AgentHelper"
DATA="$HOME/Library/Application Support/agent-helper"

wipe=0
while [ $# -gt 0 ]; do
  case $1 in
    --borrar-datos) wipe=1; shift ;;
    -h|--help) sed -n '2,10p' "$0"; exit 0 ;;
    *) echo "Opción desconocida: $1" >&2; exit 2 ;;
  esac
done

pkill -TERM -f "$BIN/agentd serve" 2>/dev/null || true
# El motor corre como trabajo de launchd (ADR-0032): se descarga el de esta
# carpeta de datos (su plist dice qué etiqueta tiene).
if [ -f "$DATA/agentd.plist" ]; then
  label=$(/usr/bin/plutil -extract Label raw "$DATA/agentd.plist" 2>/dev/null || true)
  [ -n "$label" ] && launchctl bootout "gui/$(id -u)/$label" 2>/dev/null || true
fi

# Solo se quita el registro si apunta a esta instalación (no a una de desarrollo).
if [ -f "$MANIFEST" ] && grep -qF "$BIN/agentd-host" "$MANIFEST"; then
  rm -f "$MANIFEST"
fi
rm -rf "$APP"
rm -rf "$WORK/extension"
# El Python y el Node incluidos (con la caché de npm) no son datos del
# usuario: se rehacen al reinstalar.
sleep 1 # el motor deja de usarlos antes de borrarlos
rm -rf "$DATA/pyenv" "$DATA/nodeenv"

if [ $wipe = 1 ]; then
  sleep 1 # el motor cierra la base antes de borrarla
  rm -rf "$DATA" "$WORK"
  # Secretos y sesiones (tokens) de los conectores (ADR-0022, ADR-0036): uno
  # por llamada. Las pruebas del kit corren con un HOME falso y lo saltan
  # para no tocar el llavero real.
  if [ "${AGENT_HELPER_KEEP_KEYCHAIN:-}" != 1 ]; then
    for _ in $(seq 1 1000); do
      /usr/bin/security delete-generic-password -s agent-helper >/dev/null 2>&1 || break
    done
  fi
  echo "Agent Helper desinstalado y sus datos borrados."
else
  echo "Agent Helper desinstalado. Quedan los datos del motor ($DATA) y $WORK/practica."
fi
echo "Quita también la extensión en chrome://extensions (botón Quitar)."
