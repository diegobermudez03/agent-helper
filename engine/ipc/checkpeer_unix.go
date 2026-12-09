//go:build unix

package ipc

import (
	"fmt"
	"net"
	"os"
)

// checkPeer rechaza una conexión que no venga del mismo usuario.
func checkPeer(c *net.UnixConn) error {
	uid, err := peerUID(c)
	if err != nil {
		return err
	}
	if uid != os.Getuid() {
		return fmt.Errorf("peer uid %d is not the current user", uid)
	}
	return nil
}
