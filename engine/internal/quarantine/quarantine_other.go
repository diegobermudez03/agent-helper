//go:build !darwin

package quarantine

func Clear(string) (int, error) { return 0, nil }
