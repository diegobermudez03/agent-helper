// Command faketool hace de uv, python, node, npx o uvx en las pruebas de
// punta a punta de Windows (TASK-045, ADR-0052), donde esos programas tienen
// que ser ejecutables de verdad y no se pueden escribir como guiones de
// shell. Decide qué imita por el nombre con el que se le llama.
//
// Solo para desarrollo: no entra en ninguna instalación.
//
//	uv python install …   → sale bien, o falla como sin red si existe el
//	                        archivo que nombra $FAKE_UV_OFFLINE
//	uv venv … <dir>       → deja <dir>\Scripts\python.exe (una copia propia)
//	uv pip install …      → sale bien
//	python -c …           → "bundled python: …" (y la versión si le piden
//	                        python_version)
//	node -e …             → la versión que diga $FAKE_NODE_VERSION (26.0.0)
//	node …npx-cli.js …    → "bundled npx: …"
//	node …                → "bundled node: …"
//	uvx …                 → "bundled uvx …"
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	name := strings.ToLower(filepath.Base(os.Args[0]))
	name = strings.TrimSuffix(name, filepath.Ext(name))
	args := os.Args[1:]
	switch {
	case strings.HasPrefix(name, "uvx"):
		fmt.Println("bundled uvx " + strings.Join(args, " "))
	case strings.HasPrefix(name, "uv"):
		os.Exit(uv(args))
	case strings.HasPrefix(name, "python"):
		python(args)
	case strings.HasPrefix(name, "node"):
		node(args)
	default:
		fmt.Fprintf(os.Stderr, "faketool: no sé imitar a %q\n", name)
		os.Exit(2)
	}
}

func uv(args []string) int {
	if len(args) == 0 {
		return 0
	}
	switch args[0] {
	case "python":
		if f := os.Getenv("FAKE_UV_OFFLINE"); f != "" {
			if _, err := os.Stat(f); err == nil {
				fmt.Fprintln(os.Stderr, "error: Failed to download cpython: dns error: failed to lookup address information")
				return 1
			}
		}
	case "venv":
		// El último argumento es la carpeta del entorno.
		dir := args[len(args)-1]
		bin := filepath.Join(dir, "Scripts")
		if err := os.MkdirAll(bin, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if err := copySelf(filepath.Join(bin, "python.exe")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return 0
}

func python(args []string) {
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "python_version") {
		fmt.Println("3.13.9")
		return
	}
	fmt.Println("bundled python: " + joined)
}

func node(args []string) {
	if len(args) > 0 && args[0] == "-e" {
		v := os.Getenv("FAKE_NODE_VERSION")
		if v == "" {
			v = "26.0.0"
		}
		fmt.Print(v)
		return
	}
	if len(args) > 0 && strings.HasSuffix(args[0], "npx-cli.js") {
		fmt.Println("bundled npx: " + strings.Join(args[1:], " "))
		return
	}
	fmt.Println("bundled node: " + strings.Join(args, " "))
}

func copySelf(dst string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	in, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
