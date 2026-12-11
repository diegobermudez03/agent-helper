package enginelink

import "fmt"

// El motor se lanza como proceso propio en su sesión (ADR-0053: solo Windows).
func start(bin, dir, launcher string) (*launch, error) {
	if launcher != "" && launcher != "direct" {
		return nil, fmt.Errorf("unknown launcher %q (want direct)", launcher)
	}
	return launchDirect(bin, dir)
}

// UnloadJob no hace nada: no hay trabajos del sistema que descargar.
func UnloadJob(string) {}

type job struct{}

func (*job) launched(int) bool { return false }
func (*job) poll() error       { return nil }
