//go:build windows

package commandtest

// Command es el comando de PowerShell que lanza el servidor (necesita Bin en
// el entorno).
const Command = `$env:` + ServerEnv + ` = '1'` + "\n" + `& $env:` + Bin
