//go:build windows

package main

import "os"

// shortTempDir es la carpeta temporal del usuario; en Windows ya es corta.
var shortTempDir = os.TempDir()
