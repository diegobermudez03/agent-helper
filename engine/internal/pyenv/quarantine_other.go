//go:build !darwin

package pyenv

func clearQuarantine(string) (int, error) { return 0, nil }
