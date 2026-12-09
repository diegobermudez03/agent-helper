//go:build !windows

package nmhost

// Rutas absolutas de ejemplo para los diálogos, con la forma de cada sistema
// (TASK-043).
const (
	pickFolderIn   = "/Users/x/proyecto/"
	pickFolderWant = "/Users/x/proyecto"
	pickFileA      = "/Users/x/Downloads/tesis.pdf"
	pickFileBIn    = "/Users/x/a/../b.txt"
	pickFileBWant  = "/Users/x/b.txt"
)
