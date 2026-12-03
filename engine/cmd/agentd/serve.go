package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/keyring"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/pyenv"
	"github.com/diegobermudez03/agent-helper/engine/internal/service"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/trash"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// cmdServe abre la base y atiende clientes por el socket de --dir hasta
// recibir SIGINT o SIGTERM. Si otro motor ya sirve ese directorio, sale con
// exitRunning sin tocar nada.
func (a *app) cmdServe(ctx context.Context, args []string) int {
	var c common
	fs := a.flags("serve", &c, false)
	dir := fs.String("dir", "", "engine directory for the socket and lock (default: <user config dir>/agent-helper)")
	ollamaURL := fs.String("ollama-url", model.DefaultOllamaURL, "Ollama server URL")
	scripts := fs.String("scripts", os.Getenv("AGENTD_SCRIPTS"), "development only: folder of scripted models (<name>.json → provider script:<name>); default $AGENTD_SCRIPTS")
	scriptDelay := fs.Duration("script-delay", 0, "simulated latency per scripted reply")
	convBytes := fs.Int("conversation-bytes", envInt("AGENTD_CONVERSATION_BYTES"), "development only: size of a web chat conversation (bytes sent and received) at which the engine continues in a new one; default $AGENTD_CONVERSATION_BYTES or each site's own")
	keys := fs.String("keyring", envOr("AGENTD_KEYRING", "system"), "where MCP server secrets are kept: system (the OS keychain) or memory (development only: lost on exit); default $AGENTD_KEYRING or system")
	trashMode := fs.String("trash", envOr("AGENTD_TRASH", "system"), "where delete_path sends what it deletes: system (the OS trash, when there is one) or off (development only: delete; the engine keeps its copy to undo); default $AGENTD_TRASH or system")
	uvPath := fs.String("uv", envOr("AGENTD_UV", "auto"), "uv binary that prepares the bundled Python: auto (uv next to agentd, as installed), a path, or off (no bundled Python); default $AGENTD_UV or auto")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.stderr, "agentd serve: takes no arguments")
		return exitUsage
	}
	if *dir == "" {
		d, err := ipc.DefaultDir()
		if err != nil {
			return a.fail(err)
		}
		*dir = d
	}
	var kr keyring.Keyring
	switch *keys {
	case "system":
		kr = keyring.System{}
	case "memory":
		kr = keyring.NewMemory()
	default:
		fmt.Fprintf(a.stderr, "agentd serve: --keyring must be system or memory (got %q)\n", *keys)
		return exitUsage
	}
	var bin trash.Func
	switch *trashMode {
	case "system":
		bin = trash.Default()
	case "off":
	default:
		fmt.Fprintf(a.stderr, "agentd serve: --trash must be system or off (got %q)\n", *trashMode)
		return exitUsage
	}
	logger := log.New(a.stderr, "agentd: ", log.LstdFlags)
	switch *uvPath {
	case "off":
		*uvPath = ""
	case "auto":
		*uvPath = ""
		if exe, err := os.Executable(); err == nil {
			*uvPath = pyenv.UVNextTo(exe)
		}
	default:
		abs, err := filepath.Abs(*uvPath)
		if err != nil {
			return a.fail(err)
		}
		*uvPath = abs
	}
	// engine.shutdown (TASK-041) cierra el motor como una señal.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	if *scripts != "" {
		abs, err := filepath.Abs(*scripts)
		if err != nil {
			return a.fail(err)
		}
		*scripts = abs
	}
	// Los métodos se enlazan al servicio después de abrir la base, que solo se
	// abre con el candado tomado.
	var svc *service.Service
	methods := map[string]ipc.Handler{}
	srv, err := ipc.Listen(ipc.ServerConfig{
		Dir:      *dir,
		Protocol: protocol.Version,
		Engine:   version.Engine,
		Methods:  methods,
		Logf:     logger.Printf,
	})
	if errors.Is(err, ipc.ErrAlreadyRunning) {
		fmt.Fprintf(a.stderr, "agentd: %v (%s)\n", err, *dir)
		return exitRunning
	}
	if err != nil {
		return a.fail(err)
	}
	// El candado ya es nuestro: nadie más abre esta base desde un motor.
	if c.db == "" {
		c.db = filepath.Join(*dir, "agentd.db")
	}
	st, err := store.Open(ctx, c.db, store.Options{})
	if err != nil {
		srv.Close()
		return a.fail(err)
	}
	defer st.Close()
	dataDir, err := filepath.Abs(filepath.Dir(c.db))
	if err != nil {
		srv.Close()
		return a.fail(err)
	}
	svc = service.New(service.Config{
		Store:     st,
		DataDir:   dataDir,
		Providers: &service.Providers{OllamaURL: *ollamaURL, ScriptsDir: *scripts, ScriptDelay: *scriptDelay, ConversationOverride: *convBytes},
		Keyring:   kr,
		MCPShell:  command.UserShell(os.Environ()),
		Extract:   documentExtractor(),
		Trash:     bin,
		Shutdown:  stop,
		// El motor lanzado por un cliente escribe en <dir>/agentd.log
		// (enginelink); el host, en <dir>/agentd-host.log.
		LogFiles:    []string{filepath.Join(*dir, ipc.LogName), filepath.Join(*dir, ipc.HostLogName)},
		KeyringName: *keys,
		// El Python incluido (TASK-031, ADR-0031) vive junto a la base.
		PyEnv: pyenv.New(pyenv.Config{UV: *uvPath, Dir: filepath.Join(dataDir, "pyenv"), Env: command.FilterEnv(os.Environ()), Logf: logger.Printf}),
		Logf:  logger.Printf,
	})
	for name, h := range svc.Methods() {
		methods[name] = h
	}
	if err := svc.Start(ctx); err != nil {
		srv.Close()
		return a.fail(err)
	}
	// Al salir, las ejecuciones en curso quedan en running y se reanudan en el
	// próximo arranque; se espera a que guarden su estado antes de cerrar la base.
	defer svc.Wait()

	fmt.Fprintf(a.stdout, "agentd %s (protocol %d) listening on %s, db %s\n", version.Engine, protocol.Version, srv.Path(), c.db)
	if err := srv.Serve(ctx); err != nil {
		return a.fail(err)
	}
	fmt.Fprintln(a.stdout, "agentd stopped")
	return exitOK
}

func envInt(name string) int {
	n, _ := strconv.Atoi(os.Getenv(name))
	return max(n, 0)
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}
