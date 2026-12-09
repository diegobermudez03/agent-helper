//go:build windows

package nmhost

// Rutas absolutas de ejemplo para los diálogos, con la forma de cada sistema
// (TASK-043).
const (
	pickFolderIn   = `C:\Users\x\proyecto\`
	pickFolderWant = `C:\Users\x\proyecto`
	pickFileA      = `C:\Users\x\Downloads\tesis.pdf`
	pickFileBIn    = `C:\Users\x\a\..\b.txt`
	pickFileBWant  = `C:\Users\x\b.txt`
)
