//go:build !unix

package ipc

import "net"

// checkPeer: fuera de Unix no hay credenciales del otro extremo de un socket
// (Windows no las da para AF_UNIX). Quien puede abrir el socket lo decide la
// lista de control de acceso de la carpeta del motor, que solo deja al
// usuario actual (secureDir, ADR-0052).
func checkPeer(*net.UnixConn) error { return nil }
