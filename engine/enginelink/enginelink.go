// Package enginelink conecta un cliente con el motor: si agentd no está
// sirviendo el directorio del motor, lo lanza como proceso propio y espera a
// que responda el saludo del protocolo. Lo usan la consola de escritorio y el
// host de Native Messaging de Chrome (agentd-host).
//
// El motor no es hijo del cliente: en macOS es un trabajo de launchd
// (ADR-0032; así no hereda la cuarentena de Chrome) y en los demás sistemas
// corre en su propia sesión (setsid). Sigue vivo al cerrarse quien lo lanzó,
// porque lo comparten varios clientes.
package enginelink

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// Config configura la conexión. Los campos vacíos usan los valores por defecto.
type Config struct {
	// Dir es el directorio del motor (socket, candado, base y registro).
	// Por defecto ipc.DefaultDir(); la variable AGENT_HELPER_DIR lo cambia.
	Dir string
	// Agentd es la ruta del binario. Por defecto: $AGENTD_PATH, luego junto al
	// ejecutable del cliente (Contents/MacOS/agentd en la app), luego el PATH.
	Agentd string
	// Client identifica al cliente en el saludo, p. ej. "desktop/0.1.0".
	Client string
	// StartTimeout es cuánto se espera a que un motor recién lanzado responda.
	StartTimeout time.Duration
	// Launcher elige cómo se lanza el motor: vacío es el de la plataforma
	// (launchd en macOS, ADR-0032), "direct" un proceso propio en su sesión.
	// La variable AGENTD_LAUNCHER lo cambia si está vacío.
	Launcher string
}

// Status describe el motor conectado.
type Status struct {
	Engine   string `json:"engine"`
	Protocol int    `json:"protocol"`
	PID      int    `json:"pid"`
	Socket   string `json:"socket"`
	// Launched dice si esta llamada tuvo que lanzar el motor.
	Launched bool `json:"launched"`
	// Agentd es el binario lanzado; vacío si el motor ya corría.
	Agentd string `json:"agentd,omitempty"`
	// Via dice cómo se lanzó ("launchd" o "direct", con el motivo si launchd
	// falló); vacío si el motor ya corría.
	Via string `json:"via,omitempty"`
}

// Connect devuelve un cliente ya saludado con el motor, lanzándolo si hace
// falta. Un motor que habla otra versión de protocolo es un error: no se
// lanza otro encima.
func Connect(ctx context.Context, cfg Config) (*ipc.Client, Status, error) {
	if err := cfg.defaults(); err != nil {
		return nil, Status{}, err
	}
	sock, err := ipc.SocketPath(cfg.Dir)
	if err != nil {
		return nil, Status{}, err
	}
	c, err := dial(ctx, sock, cfg.Client)
	if err == nil {
		return c, status(c, sock, false, ""), nil
	}
	if ipc.IsProtocolMismatch(err) {
		return nil, Status{}, fmt.Errorf("the running engine is incompatible with this client: %w", err)
	}

	bin, err := FindAgentd(cfg.Agentd)
	if err != nil {
		return nil, Status{}, err
	}
	l, err := start(bin, cfg.Dir, cfg.Launcher)
	if err != nil {
		return nil, Status{}, err
	}
	wait, cancel := context.WithTimeout(ctx, cfg.StartTimeout)
	defer cancel()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for {
		c, err := dial(wait, sock, cfg.Client)
		if err == nil {
			if l.job != nil {
				// launchd no lanza un segundo trabajo con la misma etiqueta:
				// el que responde es el nuestro si su PID es el del trabajo.
				if !l.job.launched(c.Hello.PID) {
					return c, status(c, sock, false, ""), nil
				}
				st := status(c, sock, true, bin)
				st.Via = l.via
				return c, st, nil
			}
			if c.Hello.PID == l.pid {
				st := status(c, sock, true, bin)
				st.Via = l.via
				return c, st, nil
			}
			// Respondió un motor que lanzó otro cliente a la vez. El nuestro
			// tiene que salir con "ya corre"; se espera para no dejarlo suelto.
			if l.exited != nil {
				if err := settle(wait, l.exited, l.pid); err != nil {
					c.Close()
					return nil, Status{}, fmt.Errorf("%w; see %s", err, l.logPath)
				}
			}
			return c, status(c, sock, false, ""), nil
		}
		if ipc.IsProtocolMismatch(err) {
			return nil, Status{}, fmt.Errorf("the running engine is incompatible with this client: %w", err)
		}
		select {
		case werr := <-l.exited:
			// Salir con "ya corre" es una carrera con otro cliente que lo lanzó
			// a la vez: se sigue esperando a ese motor.
			var ee *exec.ExitError
			if !(errors.As(werr, &ee) && ee.ExitCode() == exitRunning) {
				return nil, Status{}, fmt.Errorf("agentd exited before answering (%v); see %s", werr, l.logPath)
			}
			l.exited = nil
		case <-wait.Done():
			return nil, Status{}, fmt.Errorf("agentd did not answer within %s: %v; see %s", cfg.StartTimeout, err, l.logPath)
		case <-tick.C:
			if l.job != nil {
				if err := l.job.poll(); err != nil {
					return nil, Status{}, fmt.Errorf("%w; see %s", err, l.logPath)
				}
			}
		}
	}
}

// exitRunning es el código con el que agentd serve sale si ya hay un motor.
const exitRunning = 5

func (cfg *Config) defaults() error {
	if cfg.Dir == "" {
		cfg.Dir = os.Getenv("AGENT_HELPER_DIR")
	}
	if cfg.Dir == "" {
		d, err := ipc.DefaultDir()
		if err != nil {
			return err
		}
		cfg.Dir = d
	}
	if cfg.Client == "" {
		cfg.Client = "client"
	}
	if cfg.Launcher == "" {
		cfg.Launcher = os.Getenv("AGENTD_LAUNCHER")
	}
	if cfg.StartTimeout <= 0 {
		cfg.StartTimeout = 10 * time.Second
	}
	return nil
}

func dial(ctx context.Context, sock, client string) (*ipc.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return ipc.Dial(ctx, sock, ipc.ProtocolVersion, client)
}

func status(c *ipc.Client, sock string, launched bool, bin string) Status {
	return Status{Engine: c.Hello.Engine, Protocol: c.Hello.Protocol, PID: c.Hello.PID, Socket: sock, Launched: launched, Agentd: bin}
}

// settle espera a que el agentd lanzado salga con exitRunning.
func settle(ctx context.Context, exited <-chan error, pid int) error {
	select {
	case werr := <-exited:
		var ee *exec.ExitError
		if errors.As(werr, &ee) && ee.ExitCode() == exitRunning {
			return nil
		}
		return fmt.Errorf("the agentd launched by this client (pid %d) ended unexpectedly: %v", pid, werr)
	case <-ctx.Done():
		return fmt.Errorf("the agentd launched by this client (pid %d) is still running next to another engine", pid)
	}
}

// FindAgentd resuelve el binario del motor.
func FindAgentd(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if p := os.Getenv("AGENTD_PATH"); p != "" {
		return p, nil
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "agentd")
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	if p, err := exec.LookPath("agentd"); err == nil {
		return p, nil
	}
	return "", errors.New("agentd not found next to this program, in $AGENTD_PATH or in PATH")
}

// launch es un motor recién lanzado: un proceso propio (pid y exited) o un
// trabajo de launchd (job).
type launch struct {
	pid     int
	exited  <-chan error
	job     *job
	via     string
	logPath string
}

// launchDirect arranca "agentd serve" en su propia sesión, con la salida en
// <dir>/agentd.log. El canal recibe el resultado de Wait cuando el proceso
// termina, para no dejar zombis.
func launchDirect(bin, dir string) (*launch, error) {
	logPath, err := prepareDir(dir)
	if err != nil {
		return nil, err
	}
	logf, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(bin, "serve", "--dir", dir)
	cmd.Stdout = logf
	cmd.Stderr = logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	logf.Close()
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", bin, err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return &launch{pid: cmd.Process.Pid, exited: exited, via: "direct", logPath: logPath}, nil
}

// prepareDir crea el directorio del motor y devuelve la ruta de su registro.
func prepareDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, ipc.LogName), nil
}

// installed guarda la última versión leída de cada binario, mientras no
// cambie su tamaño ni su fecha.
var installed struct {
	sync.Mutex
	m map[string]installedEntry
}

type installedEntry struct {
	size    int64
	mod     time.Time
	version string
}

// InstalledVersion devuelve la versión del binario del motor en bin (lo que
// imprime "agentd --version"). El resultado se guarda mientras el archivo no
// cambie, así que se puede llamar en cada contacto (TASK-041).
func InstalledVersion(bin string) (string, error) {
	info, err := os.Stat(bin)
	if err != nil {
		return "", err
	}
	installed.Lock()
	e, ok := installed.m[bin]
	installed.Unlock()
	if ok && e.size == info.Size() && e.mod.Equal(info.ModTime()) {
		return e.version, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("%s --version: %w", bin, err)
	}
	v, err := parseVersion(string(out))
	if err != nil {
		return "", err
	}
	installed.Lock()
	if installed.m == nil {
		installed.m = map[string]installedEntry{}
	}
	installed.m[bin] = installedEntry{size: info.Size(), mod: info.ModTime(), version: v}
	installed.Unlock()
	return v, nil
}

// parseVersion lee "agentd <versión> (protocol N)".
func parseVersion(out string) (string, error) {
	f := strings.Fields(out)
	if len(f) < 2 || f[0] != "agentd" {
		return "", fmt.Errorf("unexpected agentd --version output %q", strings.TrimSpace(out))
	}
	return f[1], nil
}
