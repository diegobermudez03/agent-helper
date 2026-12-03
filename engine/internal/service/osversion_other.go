//go:build !darwin

package service

// osVersion devuelve la versión del sistema para el informe. Fuera de macOS
// todavía no se conoce (Windows: TASK-043).
func osVersion() string { return "" }
