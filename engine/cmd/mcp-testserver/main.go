// Command mcp-testserver es un servidor MCP mínimo para las pruebas del motor
// y de la extensión (TASK-023, TASK-035). Solo desarrollo: no va en el kit.
// Las herramientas y los recursos están en internal/mcp/mcptest (echo,
// write_note, slow, fail, picture, progress, structured, linked).
//
// Por defecto habla stdio. Opciones: --name <nombre del servidor>,
// --exit-after-init (termina tras el saludo, para probar caídas), --noise
// (escribe basura en stdout antes del saludo, como un servidor mal hecho),
// --env <VAR> (echo añade el valor de esa variable, para probar los
// secretos).
//
// Servidor remoto: --http <dirección> (p. ej. 127.0.0.1:0) sirve el
// endpoint en /mcp por streamable HTTP e imprime en la primera línea de
// stdout "listening <url>". Con --oauth exige iniciar sesión en un servidor
// de autorización de prueba en el mismo origen (/auth, con una página con
// los botones Autorizar y Denegar; --auto-approve la salta). --sse responde
// con flujos de eventos; --legacy usa solo el transporte HTTP+SSE antiguo.
// --access-ttl fija la vida del token de acceso. Rutas de control para las
// pruebas: POST /control/revoke (invalida todos los tokens), POST
// /control/expire (vencen los de acceso) y GET /control/stats.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/mcp/mcptest"
)

var (
	out   = bufio.NewWriter(os.Stdout)
	outMu sync.Mutex
)

func send(m *mcptest.Msg) {
	if m == nil {
		return
	}
	m.JSONRPC = "2.0"
	b, _ := json.Marshal(m)
	outMu.Lock()
	defer outMu.Unlock()
	out.Write(append(b, '\n'))
	out.Flush()
}

func main() {
	name := flag.String("name", "testserver", "server name")
	exitAfterInit := flag.Bool("exit-after-init", false, "exit after initialize")
	noise := flag.Bool("noise", false, "print junk on stdout first")
	envVar := flag.String("env", "", "variable to echo")
	httpAddr := flag.String("http", "", "serve streamable HTTP at this address instead of stdio")
	oauth := flag.Bool("oauth", false, "require OAuth sign-in (with --http)")
	autoApprove := flag.Bool("auto-approve", false, "approve sign-ins without the page")
	sse := flag.Bool("sse", false, "answer with event streams")
	legacy := flag.Bool("legacy", false, "only the old HTTP+SSE transport")
	accessTTL := flag.Duration("access-ttl", time.Hour, "access token lifetime")
	die := flag.String("die", "", "print this on stderr and exit: un programa que no habla MCP")
	flag.Parse()
	if *die != "" {
		fmt.Fprintln(os.Stderr, *die)
		os.Exit(1)
	}
	tools := &mcptest.Tools{Name: *name, EnvVar: *envVar}
	if *httpAddr != "" {
		serveHTTP(*httpAddr, tools, *oauth, *autoApprove, *sse, *legacy, *accessTTL)
		return
	}
	fmt.Fprintf(os.Stderr, "mcp-testserver %s starting\n", *name)
	if *noise {
		fmt.Println("not json at all")
	}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 16<<20)
	for in.Scan() {
		var m mcptest.Msg
		if json.Unmarshal(in.Bytes(), &m) != nil {
			continue
		}
		if m.Method == "tools/call" {
			go func() {
				send(tools.RespondNotify(context.Background(), m, "", func(n mcptest.Msg) { send(&n) }))
			}()
			continue
		}
		send(tools.Respond(context.Background(), m, ""))
		if m.Method == "initialize" && *exitAfterInit {
			os.Exit(0)
		}
	}
}

func serveHTTP(addr string, tools *mcptest.Tools, oauth, autoApprove, sse, legacy bool, ttl time.Duration) {
	srv := &mcptest.Server{Tools: tools, SSE: sse, Legacy: legacy}
	if oauth {
		srv.Auth = &mcptest.AuthServer{AutoApprove: autoApprove, AccessTTL: ttl}
	}
	mux := http.NewServeMux()
	mux.Handle("/", srv.Handler())
	mux.HandleFunc("POST /control/revoke", func(w http.ResponseWriter, r *http.Request) {
		if srv.Auth != nil {
			srv.Auth.Revoke()
		}
	})
	mux.HandleFunc("POST /control/expire", func(w http.ResponseWriter, r *http.Request) {
		if srv.Auth != nil {
			srv.Auth.ExpireAccess()
		}
	})
	mux.HandleFunc("GET /control/stats", func(w http.ResponseWriter, r *http.Request) {
		st := mcptest.Stats{}
		if srv.Auth != nil {
			st = srv.Auth.Stats()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"auth": st, "calls": map[string]int{"echo": srv.Calls("echo"), "write_note": srv.Calls("write_note")}})
	})
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("listening http://%s/mcp\n", ln.Addr())
	if err := http.Serve(ln, mux); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
