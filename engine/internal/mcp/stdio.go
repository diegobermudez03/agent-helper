package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/shim"
)

// stdioTransport habla con un proceso local por su entrada y su salida
// estándar: un mensaje JSON-RPC por línea (ADR-0022).
type stdioTransport struct {
	c      *Client
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	wmu    sync.Mutex
	errBuf *tail
}

// startStdio lanza el proceso del servidor (sin saludo).
func startStdio(spec Spec) (*Client, error) {
	if spec.Command == "" {
		return nil, errors.New("the server has no command")
	}
	var cmd *exec.Cmd
	env := spec.Env
	if spec.Shell != "" {
		// exec "$0" "$@": la shell solo carga el perfil y se reemplaza por el
		// comando, con los argumentos tal cual (sin volver a partirlos).
		cmd = exec.Command(spec.Shell, append([]string{"-l", "-c", pathFirstScript(spec.PathFirst) + `exec "$0" "$@"`, spec.Command}, spec.Args...)...)
	} else {
		env = withPathFirst(env, spec.PathFirst)
		// shim.Command envuelve los guiones por lotes de Windows (ADR-0052).
		cmd = shim.Command(lookPathIn(spec.Command, spec.PathFirst), spec.Args...)
	}
	cmd.Env = env
	cmd.Dir = spec.Dir
	// Si un nieto retiene stderr tras salir el servidor, Wait no espera más.
	cmd.WaitDelay = closeWait
	newProcessGroup(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c := newClient(spec)
	t := &stdioTransport{c: c, cmd: cmd, stdin: stdin, errBuf: &tail{max: stderrKeep}}
	c.t = t
	cmd.Stderr = t.errBuf
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("could not start %q: %w", spec.Command, unwrapExec(err))
	}
	// El grupo (o el Job Object de Windows) se completa con el proceso ya
	// creado: así mueren también sus hijos.
	afterStart(cmd)
	go t.read(stdout)
	return c, nil
}

func (t *stdioTransport) stderr() string { return t.errBuf.String() }

func (t *stdioTransport) send(_ context.Context, m message, _ string) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	t.wmu.Lock()
	defer t.wmu.Unlock()
	if _, err := t.stdin.Write(b); err != nil {
		if e := t.c.Err(); e != nil {
			return e
		}
		return fmt.Errorf("%w: %v", ErrClosed, err)
	}
	return nil
}

// read lee mensajes del servidor hasta que cierra su salida.
func (t *stdioTransport) read(stdout io.Reader) {
	br := bufio.NewReaderSize(stdout, 64<<10)
	var readErr error
	for {
		line, err := readLine(br, MaxMessageBytes)
		if len(bytes.TrimSpace(line)) > 0 {
			t.c.handle(line)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				readErr = err
			}
			break
		}
	}
	if readErr != nil {
		killGroup(t.cmd) // mensaje demasiado grande: el canal ya no es fiable
	}
	waitErr := t.cmd.Wait()
	switch {
	case readErr != nil:
		t.c.finish(fmt.Errorf("%w: %v", ErrClosed, readErr))
	case waitErr != nil:
		t.c.finish(fmt.Errorf("%w: it exited (%v)", ErrClosed, waitErr))
	default:
		t.c.finish(fmt.Errorf("%w: it exited", ErrClosed))
	}
}

// close cierra la entrada, espera un poco, y termina y mata el grupo.
func (t *stdioTransport) close() {
	t.wmu.Lock()
	_ = t.stdin.Close()
	t.wmu.Unlock()
	select {
	case <-t.c.done:
	case <-time.After(closeWait):
		terminateGroup(t.cmd)
		select {
		case <-t.c.done:
		case <-time.After(closeWait):
			killGroup(t.cmd)
			<-t.c.done
		}
	}
	killGroup(t.cmd) // lo que quede del grupo
}

var errTooLarge = fmt.Errorf("a message from the server is larger than %d bytes", MaxMessageBytes)

func readLine(br *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := br.ReadSlice('\n')
		if len(buf)+len(chunk) > max {
			return nil, errTooLarge
		}
		buf = append(buf, chunk...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return buf, err
	}
}

func unwrapExec(err error) error {
	var ee *exec.Error
	if errors.As(err, &ee) {
		return ee.Err
	}
	return err
}

// tail guarda los últimos max bytes escritos.
type tail struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// pathFirstScript antepone dirs al PATH dentro del guion de la shell (tras
// leer el perfil, que en macOS reordena el PATH).
func pathFirstScript(dirs []string) string {
	if len(dirs) == 0 {
		return ""
	}
	q := make([]string, len(dirs))
	for i, d := range dirs {
		q[i] = "'" + strings.ReplaceAll(d, "'", `'\''`) + "'"
	}
	return "PATH=" + strings.Join(q, ":") + `"${PATH:+:$PATH}"; export PATH; `
}

// withPathFirst antepone dirs a la variable PATH de env (sin shell).
func withPathFirst(env, dirs []string) []string {
	if len(dirs) == 0 {
		return env
	}
	out := make([]string, 0, len(env)+1)
	path := ""
	for _, kv := range env {
		// En Windows la variable se llama "Path": los nombres no distinguen
		// mayúsculas y dejarla suelta daría dos PATH (TASK-043).
		if n, v, ok := strings.Cut(kv, "="); ok && envNameEqual(n, "PATH") {
			path = v
			continue
		}
		out = append(out, kv)
	}
	p := strings.Join(dirs, string(os.PathListSeparator))
	if path != "" {
		p += string(os.PathListSeparator) + path
	}
	return append(out, "PATH="+p)
}

// lookPathIn busca un comando sin carpeta primero en dirs: exec.Command lo
// buscaría en el PATH del motor, no en el del proceso.
func lookPathIn(command string, dirs []string) string {
	if strings.ContainsAny(command, `/\`) {
		return command
	}
	for _, d := range dirs {
		if p, err := exec.LookPath(filepath.Join(d, command)); err == nil {
			return p
		}
	}
	return command
}
