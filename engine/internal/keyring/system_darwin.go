//go:build darwin

// El llavero de macOS: la herramienta security con el modo interactivo (-i)
// y los comandos por la entrada estándar, para que el secreto no aparezca en
// la lista de procesos.
package keyring

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// available dice si este sistema tiene llavero.
func (k System) available() error { return nil }

func (k System) tool() (string, error) {
	if k.Tool != "" {
		return k.Tool, nil
	}
	return "/usr/bin/security", nil
}

// comillas dobles, con la barra invertida escapando el carácter siguiente.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func (k System) args(base ...string) []string {
	if k.Keychain != "" {
		base = append(base, k.Keychain)
	}
	return base
}

// getRaw lee un elemento tal cual está guardado.
func (k System) getRaw(key string) (string, error) {
	tool, err := k.tool()
	if err != nil {
		return "", err
	}
	var out, errOut bytes.Buffer
	cmd := exec.Command(tool, k.args("find-generic-password", "-s", k.service(), "-a", key, "-w")...)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 44 {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("%v (%s)", err, strings.TrimSpace(errOut.String()))
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}

func (k System) setRaw(key, stored string) error {
	tool, err := k.tool()
	if err != nil {
		return err
	}
	line := strings.Join([]string{"add-generic-password", "-U", "-s", quote(k.service()), "-a", quote(key), "-w", quote(stored)}, " ")
	if k.Keychain != "" {
		line += " " + quote(k.Keychain)
	}
	var errOut bytes.Buffer
	cmd := exec.Command(tool, "-i")
	cmd.Stdin = strings.NewReader(line + "\n")
	cmd.Stdout, cmd.Stderr = &errOut, &errOut
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%v (%s)", err, strings.TrimSpace(errOut.String()))
	}
	if msg := strings.TrimSpace(errOut.String()); msg != "" {
		if got, err := k.getRaw(key); err != nil || got != stored {
			return errors.New(msg)
		}
	}
	return nil
}

func (k System) deleteRaw(key string) error {
	tool, err := k.tool()
	if err != nil {
		return err
	}
	var errOut bytes.Buffer
	cmd := exec.Command(tool, k.args("delete-generic-password", "-s", k.service(), "-a", key)...)
	cmd.Stdout, cmd.Stderr = &errOut, &errOut
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 44 {
			return nil
		}
		return fmt.Errorf("%v (%s)", err, strings.TrimSpace(errOut.String()))
	}
	return nil
}
