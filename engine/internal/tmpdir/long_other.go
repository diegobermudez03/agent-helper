//go:build !windows

package tmpdir

// longForm no hace nada fuera de Windows.
func longForm(p string) string { return p }
