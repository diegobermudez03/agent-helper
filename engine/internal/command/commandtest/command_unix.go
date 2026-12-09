//go:build !windows

package commandtest

// Command es el comando de terminal que lanza el servidor (necesita Bin en
// el entorno).
const Command = ServerEnv + `=1 exec "$` + Bin + `"`
