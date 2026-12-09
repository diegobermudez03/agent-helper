//go:build !darwin && !windows

package keyring

import (
	"errors"
	"testing"
)

// Sin llavero conocido, guardar falla con ErrUnsupported.
func TestSystemUnsupported(t *testing.T) {
	if err := (System{}).Set("a", "b"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("set: %v", err)
	}
}
