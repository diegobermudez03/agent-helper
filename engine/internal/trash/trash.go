// Package trash manda archivos y carpetas a la papelera del sistema
// (ADR-0028): la Papelera de macOS y la Papelera de reciclaje de Windows.
//
// Func recibe una ruta absoluta y mueve esa entrada (sin seguir un symlink
// final: se tira el enlace, no su destino). La ruta se pasa al sistema, que
// la vuelve a resolver: quien llama ya comprobó, a través de os.Root, que la
// entrada es la que el usuario aprobó, y lo que haya en la papelera se
// puede recuperar desde ella.
package trash

import (
	"context"
	"errors"
)

// Func manda una entrada a la papelera del sistema.
type Func func(ctx context.Context, abs string) error

// ErrUnavailable: el sistema no tiene papelera para esa ruta (otro disco
// sin papelera, sistema sin la herramienta, etc.). Quien llama borra.
var ErrUnavailable = errors.New("trash: not available")

// Default es la papelera del sistema, o nil si este sistema no tiene una que
// el motor sepa usar.
func Default() Func { return systemTrash() }
