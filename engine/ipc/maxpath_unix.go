//go:build !windows

package ipc

// maxSocketPath es el límite de sun_path en macOS (104 bytes con el NUL).
const maxSocketPath = 103
