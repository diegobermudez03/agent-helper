package trash

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// macOS 15 trae /usr/bin/trash, que usa la API del sistema (la misma que el
// Finder) sin pedir permisos de automatización. En versiones anteriores no
// existe y el motor borra (la copia del motor permite deshacer igual).
const trashTool = "/usr/bin/trash"

// maxTrashTime es el tope de una llamada: mover a la papelera en el mismo
// disco es un cambio de nombre.
const maxTrashTime = 30 * time.Second

func systemTrash() Func {
	if _, err := os.Stat(trashTool); err != nil {
		return nil
	}
	return func(ctx context.Context, abs string) error {
		ctx, cancel := context.WithTimeout(ctx, maxTrashTime)
		defer cancel()
		if strings.HasPrefix(abs, "-") {
			return fmt.Errorf("trash: path must be absolute")
		}
		var out bytes.Buffer
		cmd := exec.CommandContext(ctx, trashTool, abs)
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(out.String())
			if len(msg) > 300 {
				msg = msg[:300]
			}
			return fmt.Errorf("%w: %v: %s", ErrUnavailable, err, msg)
		}
		return nil
	}
}
