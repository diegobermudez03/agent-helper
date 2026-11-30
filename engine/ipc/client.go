package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

// Client es una conexión ya saludada con el motor. Las llamadas se
// serializan: una petición a la vez por conexión.
type Client struct {
	conn  net.Conn
	r     *bufio.Reader
	mu    sync.Mutex
	next  uint64
	Hello HelloResult
}

// Dial conecta con el socket y hace el saludo con la versión de protocolo
// dada. Si el motor habla otra versión, devuelve un *Error con
// CodeProtocolMismatch.
func Dial(ctx context.Context, socketPath string, protocolVersion int, clientName string) (*Client, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, r: bufio.NewReaderSize(conn, 64<<10)}
	if err := c.Call(ctx, MethodHello, HelloParams{Protocol: protocolVersion, Client: clientName}, &c.Hello); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

// Call envía una petición y espera su respuesta. out puede ser nil.
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	req := Request{ID: c.next, Method: method}
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		req.Params = b
	}
	line, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if len(line) >= MaxMessageBytes {
		return fmt.Errorf("ipc: request larger than %d bytes", MaxMessageBytes)
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Time{}
	}
	c.conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { c.conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	if _, err := c.conn.Write(append(line, '\n')); err != nil {
		return c.wrap(ctx, err)
	}
	raw, err := c.r.ReadBytes('\n')
	if err != nil {
		return c.wrap(ctx, err)
	}
	var resp Response
	if err := json.Unmarshal(raw, &resp); err != nil {
		return fmt.Errorf("ipc: invalid response: %w", err)
	}
	if resp.Error != nil {
		return resp.Error
	}
	if resp.ID != req.ID {
		return fmt.Errorf("ipc: response id %d does not match request %d", resp.ID, req.ID)
	}
	if out != nil && len(resp.Result) > 0 {
		return json.Unmarshal(resp.Result, out)
	}
	return nil
}

// wrap traduce un error de E/S. Tras uno, la conexión queda cerrada: una
// respuesta tardía desordenaría las siguientes llamadas.
func (c *Client) wrap(ctx context.Context, err error) error {
	c.conn.Close()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	var ne net.Error
	if d, ok := ctx.Deadline(); ok && errors.As(err, &ne) && ne.Timeout() && !time.Now().Before(d) {
		return context.DeadlineExceeded
	}
	return err
}

// Close cierra la conexión.
func (c *Client) Close() error { return c.conn.Close() }

// IsProtocolMismatch dice si err es un rechazo por versión de protocolo.
func IsProtocolMismatch(err error) bool {
	var ie *Error
	return errors.As(err, &ie) && ie.Code == CodeProtocolMismatch
}
