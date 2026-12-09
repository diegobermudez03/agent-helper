package doctext

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"time"
)

// ChildCommand es el subcomando oculto de agentd que ejecuta ServeChild.
const ChildCommand = "__doctext"

// childMemoryLimit es el objetivo de memoria del proceso hijo: el recolector
// trabaja más antes de pasarlo. No es un tope duro; el tiempo máximo sí lo es.
const childMemoryLimit = 1 << 30

// childResult es lo que el hijo escribe en su salida estándar.
type childResult struct {
	Doc   *Doc   `json:"doc,omitempty"`
	Error *Error `json:"error,omitempty"`
}

// ServeChild es el cuerpo del proceso hijo: lee el archivo de stdin, extrae
// su texto y escribe el resultado en JSON. args es el tipo de documento.
func ServeChild(args []string, stdin io.Reader, stdout io.Writer) int {
	debug.SetMemoryLimit(childMemoryLimit)
	if len(args) != 1 {
		fmt.Fprintf(stdout, `{"error":{"code":"unsupported","message":"usage: %s <kind>"}}`+"\n", ChildCommand)
		return 2
	}
	data, err := io.ReadAll(io.LimitReader(stdin, MaxInputBytes+1))
	if err != nil {
		return 1
	}
	var res childResult
	doc, err := Extract(Kind(args[0]), data)
	var e *Error
	switch {
	case err == nil:
		res.Doc = doc
	case errors.As(err, &e):
		res.Error = e
	default:
		res.Error = errorf(CodeDamaged, "%v", err)
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(res); err != nil {
		return 1
	}
	return 0
}

// Subprocess devuelve un Extractor que lanza exe con ChildCommand (exe suele
// ser el propio agentd: os.Executable) y le pasa el archivo por stdin. El hijo
// no abre ningún archivo. Si tarda más de lo que permite ctx, se mata.
func Subprocess(exe string) Extractor {
	return func(ctx context.Context, kind Kind, data []byte) (*Doc, error) {
		cmd := exec.CommandContext(ctx, exe, ChildCommand, string(kind))
		cmd.Stdin = bytes.NewReader(data)
		// Una carpeta que existe en todos los sistemas y no es la del
		// proyecto: el hijo no abre ningún archivo.
		cmd.Dir = os.TempDir()
		cmd.WaitDelay = 2 * time.Second
		out := &capped{max: 2*MaxTextBytes + 64<<10}
		var stderr capped
		stderr.max = 4 << 10
		cmd.Stdout, cmd.Stderr = out, &stderr
		err := cmd.Run()
		if ctxErr := ctx.Err(); ctxErr != nil {
			if errors.Is(ctxErr, context.DeadlineExceeded) {
				return nil, timeoutError(kind)
			}
			return nil, ctxErr
		}
		var res childResult
		if jerr := json.Unmarshal(out.buf.Bytes(), &res); jerr != nil || (res.Doc == nil && res.Error == nil) {
			if err == nil {
				err = errors.New("no result")
			}
			return nil, errorf(CodeDamaged, "could not read the %s file (the reader stopped: %v); it may be damaged", kind.Label(), err)
		}
		if res.Error != nil {
			return nil, res.Error
		}
		return res.Doc, nil
	}
}

// capped guarda hasta max bytes y descarta el resto.
type capped struct {
	buf bytes.Buffer
	max int
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - c.buf.Len(); room > 0 {
		c.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
