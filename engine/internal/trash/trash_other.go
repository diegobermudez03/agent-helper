//go:build !darwin && !windows

package trash

// En otros sistemas el motor no usa papelera: borra, y la copia del motor
// permite deshacer.
func systemTrash() Func { return nil }
