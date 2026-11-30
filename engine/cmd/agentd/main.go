// Command agentd es el proceso del motor local. Por ahora solo informa su
// versión; el IPC y el bucle de ejecución llegan en tareas posteriores.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("agentd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print version and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintf(stdout, "agentd %s (protocol %d)\n", version.Engine, protocol.Version)
		return 0
	}
	fs.Usage()
	return 2
}
