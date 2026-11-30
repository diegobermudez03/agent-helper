package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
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
	logger := log.New(a.stderr, "agentd: ", log.LstdFlags)
	srv, err := ipc.Listen(ipc.ServerConfig{
		Dir:      *dir,
		Protocol: protocol.Version,
		Engine:   version.Engine,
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

	fmt.Fprintf(a.stdout, "agentd %s (protocol %d) listening on %s, db %s\n", version.Engine, protocol.Version, srv.Path(), c.db)
	if err := srv.Serve(ctx); err != nil {
		return a.fail(err)
	}
	fmt.Fprintln(a.stdout, "agentd stopped")
	return exitOK
}
