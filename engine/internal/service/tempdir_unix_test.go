//go:build !windows

package service

// shortTempDir es una carpeta temporal con ruta corta: el socket del motor
// no cabe en sun_path si cuelga de t.TempDir().
const shortTempDir = "/tmp"
