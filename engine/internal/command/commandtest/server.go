// Package commandtest ayuda a probar procesos en segundo plano (TASK-054):
// el binario de prueba de un paquete hace de servidor HTTP cuando un comando
// lo lanza con ServerEnv. Solo para pruebas.
package commandtest

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
)

// ServerEnv, en el entorno del binario de prueba, lo convierte en el
// servidor. Bin es la variable con su ruta.
const (
	ServerEnv = "AH_TEST_HTTP_SERVER"
	Bin       = "AH_TEST_BIN"
	// Command es el comando de terminal que lanza el servidor (necesita
	// Bin en el entorno).
	Command = ServerEnv + `=1 exec "$` + Bin + `"`
	// Body es lo que responde a cada petición.
	Body = "hello from the server"
)

// MaybeServe va al principio de TestMain: si el binario se lanzó como
// servidor, imprime "listening http://<host:puerto>", una línea "<método>
// <ruta>" por petición, y no vuelve.
func MaybeServe() {
	if os.Getenv(ServerEnv) != "1" {
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("listen:", err)
		os.Exit(1)
	}
	fmt.Printf("listening http://%s\n", ln.Addr())
	_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Printf("%s %s\n", r.Method, r.URL.Path)
		io.WriteString(w, Body)
	}))
	os.Exit(0)
}
