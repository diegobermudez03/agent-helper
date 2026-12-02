package keyring

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// System es el llavero del sistema. Keychain, si no está vacío, es la ruta de
// otro llavero (pruebas con un llavero temporal); vacío = el de inicio de
// sesión.
type System struct {
	Keychain string
	// Tool es la ruta de security (por defecto /usr/bin/security).
	Tool string
}

func (k System) tool() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", ErrUnsupported
	}
	if k.Tool != "" {
		return k.Tool, nil
	}
	return "/usr/bin/security", nil
}

// quote escribe un argumento para el modo interactivo de security: entre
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

// Get lee un secreto.
func (k System) Get(key string) (string, error) {
	tool, err := k.tool()
	if err != nil {
		return "", err
	}
	var out, errOut bytes.Buffer
	cmd := exec.Command(tool, k.args("find-generic-password", "-s", Service, "-a", key, "-w")...)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 44 {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("keyring: read %s: %v (%s)", key, err, strings.TrimSpace(errOut.String()))
	}
	return decodeValue(strings.TrimSuffix(out.String(), "\n")), nil
}

// Los valores se guardan en base64 con este prefijo: security imprime en
// hexadecimal los que no son ASCII, y así lo leído no es ambiguo.
const b64Prefix = "b64:"

func encodeValue(v string) string { return b64Prefix + base64.StdEncoding.EncodeToString([]byte(v)) }

func decodeValue(v string) string {
	if rest, ok := strings.CutPrefix(v, b64Prefix); ok {
		if b, err := base64.StdEncoding.DecodeString(rest); err == nil {
			return string(b)
		}
	}
	return v
}

// Set guarda o reemplaza un secreto. El valor viaja por la entrada estándar,
// en base64.
func (k System) Set(key, value string) error {
	if !Valid(value) || !Valid(key) {
		return ErrInvalid
	}
	tool, err := k.tool()
	if err != nil {
		return err
	}
	line := strings.Join([]string{"add-generic-password", "-U", "-s", quote(Service), "-a", quote(key), "-w", quote(encodeValue(value))}, " ")
	if k.Keychain != "" {
		line += " " + quote(k.Keychain)
	}
	var errOut bytes.Buffer
	cmd := exec.Command(tool, "-i")
	cmd.Stdin = strings.NewReader(line + "\n")
	cmd.Stdout, cmd.Stderr = &errOut, &errOut
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("keyring: save %s: %v", key, err)
	}
	// security -i sale con 0 aunque falle un comando: se comprueba leyendo.
	got, err := k.Get(key)
	if err != nil {
		return fmt.Errorf("keyring: save %s: %v (%s)", key, err, strings.TrimSpace(errOut.String()))
	}
	if got != value {
		return fmt.Errorf("keyring: save %s: the stored value does not match", key)
	}
	return nil
}

// Delete borra un secreto; si no existe, no hace nada.
func (k System) Delete(key string) error {
	tool, err := k.tool()
	if err != nil {
		return err
	}
	var errOut bytes.Buffer
	cmd := exec.Command(tool, k.args("delete-generic-password", "-s", Service, "-a", key)...)
	cmd.Stdout, cmd.Stderr = &errOut, &errOut
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 44 {
			return nil
		}
		return fmt.Errorf("keyring: delete %s: %v (%s)", key, err, strings.TrimSpace(errOut.String()))
	}
	return nil
}
