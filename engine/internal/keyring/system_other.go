//go:build !darwin && !windows

package keyring

// Sin llavero conocido en este sistema.

func (k System) available() error { return ErrUnsupported }

func (k System) getRaw(string) (string, error) { return "", ErrUnsupported }

func (k System) setRaw(string, string) error { return ErrUnsupported }

func (k System) deleteRaw(string) error { return ErrUnsupported }
