//go:build !windows

package tmpdir

// base es /tmp: las rutas de os.TempDir() en macOS son demasiado largas para
// el socket del motor.
func base() string { return "/tmp" }
