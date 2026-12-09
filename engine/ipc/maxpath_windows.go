//go:build windows

package ipc

// maxSocketPath es el límite de sun_path en Windows (108 bytes con el NUL).
const maxSocketPath = 107
