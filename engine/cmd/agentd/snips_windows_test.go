//go:build windows

package main

// Trozos de guion que cada shell escribe distinto (TASK-043).
const (
	// cmdFails falla con un mensaje reconocible.
	cmdFails = "[Console]::Error.WriteLine('NameError'); exit 1"
	// cmdUpperFromSub lee hello.txt desde la subcarpeta y lo pasa a
	// mayúsculas por una tubería.
	cmdUpperFromSub = "Set-Location sub; Get-Content ../hello.txt | ForEach-Object { $_.ToUpper() }"
	// cmdPwd imprime la carpeta actual.
	cmdPwd = "(Get-Location).Path"
)
