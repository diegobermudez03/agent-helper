//go:build windows

package service

import "os"

// shortTempDir es la carpeta temporal del usuario; en Windows ya es corta.
var shortTempDir = os.TempDir()
