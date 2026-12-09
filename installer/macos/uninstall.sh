#!/bin/bash
# Desinstala Agent Helper del usuario actual (TASK-079, ADR-0051). Lo instala
# el .pkg en ~/Library/Application Support/AgentHelper/uninstall.sh; un .pkg
# no trae desinstalador propio.
#
#   bash ~/Library/Application\ Support/AgentHelper/uninstall.sh [--delete-data]
#
# Detiene el motor, quita el registro del host en Chrome, los binarios, el
# Python y el Node que descargó el motor y el recibo del instalador. Deja los
# datos del motor (chats, historial, ajustes, licencia y prueba) y los
# secretos y sesiones de los conectores en el llavero, para reinstalar sin
# perder nada. Con --delete-data (o --borrar-datos) borra también esos datos y
# los elementos del llavero de Agent Helper (servicio "agent-helper"). Nunca
# borra las carpetas de los chats ni otros archivos de la persona.
# La extensión se quita en chrome://extensions.
set -euo pipefail

NAME=io.github.diegobermudez03.agent_helper
PKG_ID=io.github.diegobermudez03.agent_helper.engine
APP="$HOME/Library/Application Support/AgentHelper"
BIN="$APP/bin"
MANIFEST="$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts/$NAME.json"
DATA="$HOME/Library/Application Support/agent-helper"

# Mensajes en el idioma del sistema (ADR-0048): inglés si no es otro de los cuatro.
lang=$(defaults read -g AppleLanguages 2>/dev/null | sed -n '2s/[^a-zA-Z]*\([a-z]*\).*/\1/p')
msg() {
  case "$lang:$1" in
    es:done) echo "Agent Helper se desinstaló. Tus datos siguen en $DATA para cuando lo vuelvas a instalar." ;;
    es:wiped) echo "Agent Helper se desinstaló y sus datos se borraron." ;;
    es:ext) echo "Quita también la extensión en chrome://extensions (botón Quitar)." ;;
    es:usage) echo "Opción desconocida. Uso: uninstall.sh [--delete-data]" ;;
    pt:done) echo "O Agent Helper foi desinstalado. Seus dados continuam em $DATA para quando você o instalar de novo." ;;
    pt:wiped) echo "O Agent Helper foi desinstalado e seus dados foram apagados." ;;
    pt:ext) echo "Remova também a extensão em chrome://extensions (botão Remover)." ;;
    pt:usage) echo "Opção desconhecida. Uso: uninstall.sh [--delete-data]" ;;
    fr:done) echo "Agent Helper a été désinstallé. Vos données restent dans $DATA pour une prochaine installation." ;;
    fr:wiped) echo "Agent Helper a été désinstallé et ses données ont été supprimées." ;;
    fr:ext) echo "Supprimez aussi l’extension dans chrome://extensions (bouton Supprimer)." ;;
    fr:usage) echo "Option inconnue. Utilisation : uninstall.sh [--delete-data]" ;;
    *:done) echo "Agent Helper was uninstalled. Your data stays in $DATA in case you install it again." ;;
    *:wiped) echo "Agent Helper was uninstalled and its data was deleted." ;;
    *:ext) echo "Also remove the extension in chrome://extensions (Remove button)." ;;
    *:usage) echo "Unknown option. Usage: uninstall.sh [--delete-data]" ;;
  esac
}

wipe=0
while [ $# -gt 0 ]; do
  case $1 in
    --delete-data|--borrar-datos) wipe=1; shift ;;
    -h|--help) sed -n '2,16p' "$0"; exit 0 ;;
    *) msg usage >&2; exit 2 ;;
  esac
done

# Primero los hosts (si no, uno conectado a Chrome volvería a lanzar el
# motor), después el motor y su trabajo de launchd (ADR-0032).
pkill -TERM -f "^$BIN/agentd-host" 2>/dev/null || true
pkill -TERM -f "$BIN/agentd serve" 2>/dev/null || true
if [ -f "$DATA/agentd.plist" ]; then
  label=$(/usr/bin/plutil -extract Label raw "$DATA/agentd.plist" 2>/dev/null || true)
  [ -n "$label" ] && launchctl bootout "gui/$(id -u)/$label" 2>/dev/null || true
fi

# Solo se quita el registro si apunta a esta instalación (no a una de desarrollo).
if [ -f "$MANIFEST" ] && grep -qF "$BIN/agentd-host" "$MANIFEST"; then
  rm -f "$MANIFEST"
fi
rm -rf "$APP"
pkgutil --volume "$HOME" --forget "$PKG_ID" >/dev/null 2>&1 || true

# El Python y el Node incluidos (con la caché de npm) no son datos de la
# persona: el motor los vuelve a descargar al reinstalar.
sleep 1 # el motor deja de usarlos antes de borrarlos
rm -rf "$DATA/pyenv" "$DATA/nodeenv"

if [ $wipe = 1 ]; then
  rm -rf "$DATA"
  # Secretos y sesiones de los conectores (ADR-0022, ADR-0036), uno por
  # llamada. Las pruebas corren con un HOME falso y lo saltan para no tocar
  # el llavero real.
  if [ "${AGENT_HELPER_KEEP_KEYCHAIN:-}" != 1 ]; then
    for _ in $(seq 1 1000); do
      /usr/bin/security delete-generic-password -s agent-helper >/dev/null 2>&1 || break
    done
  fi
  msg wiped
else
  msg done
fi
msg ext
