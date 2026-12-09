// Command agentd-host es el host de Native Messaging de Chrome: Chrome lo
// lanza cuando la extensión abre chrome.runtime.connectNative y le pasa como
// argumento el origen de la extensión. Habla con Chrome por stdin/stdout y
// con el motor por su socket; si el motor no corre, lo lanza (paquete
// enginelink), y el motor sigue vivo cuando Chrome cierra el host.
//
// Además atiende host.pick_folder: abre el diálogo de carpetas del sistema
// (osascript en macOS; zenity o kdialog en Linux) y devuelve la ruta; y
// host.open_path: abre un archivo que creó una tarea (open en macOS,
// explorer en Windows, xdg-open en Linux).
//
// Variables de entorno (desarrollo): AGENT_HELPER_DIR cambia el directorio
// del motor y AGENTD_PATH el binario del motor; por defecto se usa el agentd
// que esté junto a este ejecutable. AGENT_HELPER_PICKER reemplaza el diálogo
// por un comando (pruebas) y AGENT_HELPER_OPENER, el programa que abre los
// archivos de una tarea (host.open_path). El registro va a <dir>/agentd-host.log.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/enginelink"
	"github.com/diegobermudez03/agent-helper/engine/internal/nmhost"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// LogName es el registro del host dentro del directorio del motor.
const LogName = ipc.HostLogName

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Printf("agentd-host %s (protocol %d, host %s)\n", version.Engine, protocol.Version, nmhost.HostName)
		return
	}
	// stdout es el canal con Chrome: nada más puede escribir ahí.
	logger := log.New(os.Stderr, "agentd-host: ", log.LstdFlags)

	// Chrome pasa el origen (chrome-extension://<id>/) y, en Windows, el
	// identificador de la ventana; cualquier otro argumento se ignora.
	origin := ""
	for _, a := range os.Args[1:] {
		if strings.HasPrefix(a, "chrome-extension://") {
			origin = a
		}
	}

	cfg := enginelink.Config{}
	dir := os.Getenv("AGENT_HELPER_DIR")
	if dir == "" {
		d, err := ipc.DefaultDir()
		if err != nil {
			logger.Fatal(err)
		}
		dir = d
	}
	cfg.Dir = dir
	if err := os.MkdirAll(dir, 0o700); err == nil {
		if f, err := os.OpenFile(filepath.Join(dir, LogName), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600); err == nil {
			defer f.Close()
			logger.SetOutput(f)
		}
	}
	logger.Printf("start pid %d origin %q", os.Getpid(), origin)

	h := &nmhost.Host{
		Origin:     origin,
		Version:    version.Engine,
		Logf:       logger.Printf,
		PickFolder: pickFolder,
		PickFiles:  pickFiles,
		OpenPath:   openPath,
		Extension:  version.Extension,
		// El motor instalado es el que el host lanzaría (TASK-041).
		Installed: func() (string, error) {
			bin, err := enginelink.FindAgentd(cfg.Agentd)
			if err != nil {
				return "", err
			}
			return enginelink.InstalledVersion(bin)
		},
		Connect: func(ctx context.Context, client string) (*ipc.Client, enginelink.Status, error) {
			c := cfg
			c.Client = client
			return enginelink.Connect(ctx, c)
		},
	}
	// Sin manejo de señales: el host no guarda estado y al morir se cierra
	// su conexión con el motor. Chrome lo termina al cerrar el puerto.
	if err := h.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		logger.Printf("stop: %v", err)
		os.Exit(1)
	}
	logger.Printf("stop: chrome closed the port")
}
