package keyring

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// System es el llavero del sistema. Keychain, si no está vacío, es la ruta de
// otro llavero (pruebas con un llavero temporal); vacío = el de inicio de
// sesión.
type System struct {
	Keychain string
	// Tool es la ruta de security (por defecto /usr/bin/security).
	Tool string
	// Name es el servicio de los elementos (macOS) o el prefijo del nombre
	// de la credencial (Windows). Vacío = Service.
	Name string
}

// service es el servicio (o prefijo) de los elementos de este llavero.
func (k System) service() string {
	if k.Name != "" {
		return k.Name
	}
	return Service
}

// Get lee un secreto.
func (k System) Get(key string) (string, error) {
	raw, err := k.getRaw(key)
	if errors.Is(err, ErrNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("keyring: read %s: %v", key, err)
	}
	if n, first, ok := chunked(raw); ok {
		parts := []string{first}
		for i := 1; i < n; i++ {
			p, err := k.getRaw(chunkKey(key, i))
			if err != nil {
				return "", fmt.Errorf("keyring: read %s: part %d: %w", key, i, err)
			}
			parts = append(parts, p)
		}
		return decodeValue(b64Prefix + strings.Join(parts, "")), nil
	}
	return decodeValue(raw), nil
}

// security -i lee cada orden en una línea de unos 4 KB: un valor más largo
// (un token de OAuth, TASK-035) se guarda en partes. El elemento principal
// lleva "b64n:<partes>:" y la primera parte del base64; las demás van en
// "<clave>#<i>".
const (
	chunkPrefix = "b64n:"
	chunkSize   = 2000
)

func chunkKey(key string, i int) string { return fmt.Sprintf("%s#%d", key, i) }

// chunked dice si un valor guardado es el principal de uno en partes.
func chunked(raw string) (n int, first string, ok bool) {
	rest, ok := strings.CutPrefix(raw, chunkPrefix)
	if !ok {
		return 0, "", false
	}
	num, first, ok := strings.Cut(rest, ":")
	if !ok {
		return 0, "", false
	}
	n, err := strconv.Atoi(num)
	if err != nil || n < 1 || n > 1000 {
		return 0, "", false
	}
	return n, first, true
}

// parts cuántas partes tiene lo guardado en key (0 si no existe).
func (k System) parts(key string) int {
	raw, err := k.getRaw(key)
	if err != nil {
		return 0
	}
	if n, _, ok := chunked(raw); ok {
		return n
	}
	return 1
}

// Los valores se guardan en base64 con este prefijo: security imprime en
// hexadecimal los que no son ASCII, y así lo leído no es ambiguo.
const b64Prefix = "b64:"

func decodeValue(v string) string {
	if rest, ok := strings.CutPrefix(v, b64Prefix); ok {
		if b, err := base64.StdEncoding.DecodeString(rest); err == nil {
			return string(b)
		}
	}
	return v
}

// Set guarda o reemplaza un secreto. El valor viaja por la entrada estándar,
// en base64 (en partes si es largo).
func (k System) Set(key, value string) error {
	if !Valid(value) || !Valid(key) {
		return ErrInvalid
	}
	if err := k.available(); err != nil {
		return err
	}
	old := k.parts(key)
	enc := base64.StdEncoding.EncodeToString([]byte(value))
	var items []string
	if len(enc) <= chunkSize {
		items = []string{b64Prefix + enc}
	} else {
		for len(enc) > 0 {
			n := min(chunkSize, len(enc))
			items = append(items, enc[:n])
			enc = enc[n:]
		}
		items[0] = fmt.Sprintf("%s%d:%s", chunkPrefix, len(items), items[0])
	}
	// Las partes primero y el principal al final: quien lea a mitad ve el
	// valor anterior o el nuevo entero, salvo que el anterior también
	// tuviera partes.
	for i := len(items) - 1; i >= 0; i-- {
		name := key
		if i > 0 {
			name = chunkKey(key, i)
		}
		if err := k.setRaw(name, items[i]); err != nil {
			return fmt.Errorf("keyring: save %s: %w", key, err)
		}
	}
	for i := len(items); i < old; i++ {
		_ = k.deleteRaw(chunkKey(key, i))
	}
	// security -i sale con 0 aunque falle un comando: se comprueba leyendo.
	got, err := k.Get(key)
	if err != nil {
		return fmt.Errorf("keyring: save %s: %v", key, err)
	}
	if got != value {
		return fmt.Errorf("keyring: save %s: the stored value does not match", key)
	}
	return nil
}

// Delete borra un secreto (con sus partes); si no existe, no hace nada.
func (k System) Delete(key string) error {
	n := k.parts(key)
	if err := k.deleteRaw(key); err != nil {
		return fmt.Errorf("keyring: delete %s: %w", key, err)
	}
	for i := 1; i < n; i++ {
		_ = k.deleteRaw(chunkKey(key, i))
	}
	return nil
}
