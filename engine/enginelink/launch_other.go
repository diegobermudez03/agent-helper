//go:build !darwin

package enginelink

import "fmt"

// Fuera de macOS el motor se lanza como proceso propio en su sesión.
func start(bin, dir, launcher string) (*launch, error) {
	if launcher != "" && launcher != "direct" {
		return nil, fmt.Errorf("unknown launcher %q (want direct)", launcher)
	}
	return launchDirect(bin, dir)
}

type job struct{}

func (*job) launched(int) bool { return false }
func (*job) poll() error       { return nil }
