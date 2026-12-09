//go:build !windows

package main

// Trozos de guion que cada shell escribe distinto (TASK-043).
const (
	// cmdFails falla con un mensaje reconocible.
	cmdFails = "echo NameError >&2; exit 1"
	// cmdUpperFromSub lee hello.txt desde la subcarpeta y lo pasa a
	// mayúsculas por una tubería.
	cmdUpperFromSub = "cd sub && cat ../hello.txt | tr a-z A-Z"
	// cmdPwd imprime la carpeta actual.
	cmdPwd = "pwd"
)
