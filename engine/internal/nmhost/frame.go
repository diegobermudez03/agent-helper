// Package nmhost es el host de Native Messaging de Chrome: traduce los
// mensajes de la extensión (JSON con prefijo de longitud por stdin/stdout) a
// peticiones al socket del motor (paquete ipc) y lanza el motor si no corre.
//
// Con la extensión se habla el mismo protocolo que en el socket (ADR-0007),
// un mensaje de Chrome por petición:
//
//	extensión → {"id":1,"method":"hello","params":{"protocol":1,"client":"ext/0.1.0"}}
//	host      → {"id":1,"result":{"protocol":1,"engine":"0.1.0-dev","pid":123,"host":"0.1.0-dev","launched":true}}
//	extensión → {"id":2,"method":"ping"}
//	host      → {"id":2,"result":{}}
//
// El saludo lo responde el host: compara la versión de protocolo de la
// extensión con la suya (que es la del motor con el que se compiló), conecta
// con el motor, lanzándolo si hace falta, y devuelve los datos del motor. El
// resto de peticiones se reenvían tal cual y se responden en orden.
package nmhost

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// HostName es el nombre del host en el manifiesto de Native Messaging y en
// chrome.runtime.connectNative.
const HostName = "io.github.diegobermudez03.agent_helper"

// MaxToChrome es el máximo que Chrome acepta en un mensaje del host (1 MB).
// Un mensaje mayor hace que Chrome corte la conexión.
const MaxToChrome = 1 << 20

// MaxFromChrome es el máximo que Chrome envía en un mensaje al host (64 MiB).
// Un prefijo mayor solo puede ser un flujo corrupto.
const MaxFromChrome = 64 << 20

// TooLargeError: el mensaje leído supera el límite pedido. Su contenido ya se
// descartó, así que el flujo sigue alineado y se puede leer el siguiente.
type TooLargeError struct{ Size, Limit int }

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("message of %d bytes is larger than %d", e.Size, e.Limit)
}

// ErrCorrupt: el prefijo de longitud no puede venir de Chrome.
var ErrCorrupt = errors.New("nmhost: corrupt message length")

// ReadMessage lee un mensaje: 4 bytes de longitud en el orden nativo del
// equipo y luego el contenido. Al final limpio del flujo devuelve io.EOF; si
// se corta a mitad de un mensaje, io.ErrUnexpectedEOF. Si el mensaje supera
// limit, lo descarta y devuelve *TooLargeError.
func ReadMessage(r io.Reader, limit int) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.NativeEndian.Uint32(hdr[:])
	if n > MaxFromChrome {
		return nil, ErrCorrupt
	}
	if int(n) > limit {
		if _, err := io.CopyN(io.Discard, r, int64(n)); err != nil {
			return nil, noEOF(err)
		}
		return nil, &TooLargeError{Size: int(n), Limit: limit}
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, noEOF(err)
	}
	return buf, nil
}

func noEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// WriteMessage escribe un mensaje con su prefijo en una sola escritura. Se
// niega a escribir más de MaxToChrome.
func WriteMessage(w io.Writer, msg []byte) error {
	if len(msg) > MaxToChrome {
		return &TooLargeError{Size: len(msg), Limit: MaxToChrome}
	}
	buf := make([]byte, 4+len(msg))
	binary.NativeEndian.PutUint32(buf, uint32(len(msg)))
	copy(buf[4:], msg)
	_, err := w.Write(buf)
	return err
}
