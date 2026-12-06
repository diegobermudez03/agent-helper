package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/files"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Catalog da los servidores habilitados, listos para lanzar (con su entorno
// y sus secretos).
type Catalog func(ctx context.Context) ([]Spec, error)

// ManagerConfig configura un Manager.
type ManagerConfig struct {
	Catalog       Catalog
	ClientVersion string
	// StartTimeout acota el arranque y el saludo (npx puede descargar el
	// paquete la primera vez). Por defecto 90 s.
	StartTimeout time.Duration
	// IdleTimeout cierra un servidor sin uso. Por defecto 10 min.
	IdleTimeout time.Duration
	Logf        func(format string, args ...any)
	// Files guarda el contenido binario de los resultados (imágenes, audio,
	// recursos con blob; TASK-056). nil = se describe sin guardarlo.
	Files *files.Store
	// OnProgress recibe el progreso de una llamada en curso (la acción del
	// contexto) y nil al terminar. Puede ser nil.
	OnProgress func(ref tools.ActionRef, p *Progress)
}

// Manager mantiene en marcha los servidores que se usan: los lanza al
// necesitarlos, los relanza si su configuración cambió o si terminaron, y
// cierra los que llevan un rato sin uso.
type Manager struct {
	cfg  ManagerConfig
	mu   sync.Mutex
	srv  map[string]*entry
	stop chan struct{}
	wg   sync.WaitGroup
}

type entry struct {
	fp      string
	client  *Client
	ready   chan struct{} // se cierra al terminar el arranque (bien o mal)
	err     error
	stderr  string // del último arranque fallido
	started time.Time
}

// NewManager crea el Manager y su limpieza periódica. Llama a Close al salir.
func NewManager(cfg ManagerConfig) *Manager {
	if cfg.StartTimeout == 0 {
		cfg.StartTimeout = 90 * time.Second
	}
	if cfg.IdleTimeout == 0 {
		cfg.IdleTimeout = 10 * time.Minute
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	m := &Manager{cfg: cfg, srv: map[string]*entry{}, stop: make(chan struct{})}
	m.wg.Add(1)
	go m.reap()
	return m
}

// Servers son los servidores habilitados.
func (m *Manager) Servers(ctx context.Context) ([]Spec, error) {
	if m.cfg.Catalog == nil {
		return nil, nil
	}
	return m.cfg.Catalog(ctx)
}

func fingerprint(s Spec) string {
	b, _ := json.Marshal(s)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Client devuelve el cliente en marcha del servidor, lanzándolo si hace
// falta. Varias llamadas a la vez esperan al mismo arranque.
func (m *Manager) Client(ctx context.Context, spec Spec) (*Client, error) {
	fp := fingerprint(spec)
	for {
		m.mu.Lock()
		e := m.srv[spec.ID]
		if e != nil && e.fp == fp {
			select {
			case <-e.ready:
				if e.err == nil && e.client.Err() == nil {
					m.mu.Unlock()
					return e.client, nil
				}
				if e.err != nil && time.Since(e.started) < 3*time.Second {
					// Un arranque que acaba de fallar no se repite en bucle.
					m.mu.Unlock()
					return nil, e.err
				}
			default:
				m.mu.Unlock()
				select {
				case <-e.ready:
					continue
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
		}
		// Sin cliente, con otra configuración o terminado: arrancar uno nuevo.
		ne := &entry{fp: fp, ready: make(chan struct{}), started: time.Now()}
		m.srv[spec.ID] = ne
		m.mu.Unlock()
		if e != nil && e.client != nil {
			go e.client.Close()
		}
		m.launch(ne, spec)
		if ne.err != nil {
			return nil, ne.err
		}
		return ne.client, nil
	}
}

func (m *Manager) launch(e *entry, spec Spec) {
	defer close(e.ready)
	// El arranque no depende de quien lo pidió: si este cancela, otros
	// pueden estar esperando el mismo servidor.
	ctx, cancel := context.WithTimeout(context.Background(), m.cfg.StartTimeout)
	defer cancel()
	c, err := Start(ctx, spec, m.cfg.ClientVersion)
	if err != nil {
		e.err = fmt.Errorf("the MCP server %q could not start: %w", spec.Name, err)
		if c != nil {
			e.stderr = c.Stderr()
		}
		m.cfg.Logf("mcp %q: %q", spec.Name, err.Error()) // puede nombrar el host de un remoto
		return
	}
	e.client = c
	m.cfg.Logf("mcp %q: started (%q %q)", spec.Name, c.Info().Name, c.Info().Version)
}

// Status es el estado de un servidor para la vista.
type Status struct {
	Running bool
	Info    ServerInfo
	Tools   int // -1 si no se conocen
	Error   string
	Stderr  string
	// AuthRequired: el último arranque falló porque el servidor pide
	// iniciar sesión.
	AuthRequired bool
}

// Status dice si el servidor está en marcha y qué pasó en su último arranque.
func (m *Manager) Status(id string) Status {
	m.mu.Lock()
	e := m.srv[id]
	m.mu.Unlock()
	st := Status{Tools: -1}
	if e == nil {
		return st
	}
	select {
	case <-e.ready:
	default:
		return st
	}
	if e.err != nil {
		st.Error, st.Stderr, st.AuthRequired = e.err.Error(), e.stderr, errors.Is(e.err, ErrAuthRequired)
		return st
	}
	st.Stderr = e.client.Stderr()
	if err := e.client.Err(); err != nil {
		st.Error = err.Error()
		return st
	}
	st.Running, st.Info = true, e.client.Info()
	e.client.mu.Lock()
	if e.client.toolsOK {
		st.Tools = len(e.client.tools)
	}
	e.client.mu.Unlock()
	return st
}

// Stop cierra el servidor si está en marcha (por ejemplo, al borrarlo o
// cambiar su configuración).
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	e := m.srv[id]
	delete(m.srv, id)
	m.mu.Unlock()
	if e == nil {
		return
	}
	<-e.ready
	if e.client != nil {
		e.client.Close()
	}
}

// Probe lanza el servidor aparte (sin guardarlo), pide sus herramientas y lo
// cierra: es la prueba del panel antes o después de guardar.
func (m *Manager) Probe(ctx context.Context, spec Spec) (ServerInfo, []Tool, string, error) {
	ctx, cancel := context.WithTimeout(ctx, m.cfg.StartTimeout)
	defer cancel()
	c, err := Start(ctx, spec, m.cfg.ClientVersion)
	if err != nil {
		stderr := ""
		if c != nil {
			stderr = c.Stderr()
		}
		return ServerInfo{}, nil, stderr, err
	}
	defer c.Close()
	tools, err := c.Tools(ctx)
	return c.Info(), tools, c.Stderr(), err
}

// Close cierra todos los servidores.
func (m *Manager) Close() {
	select {
	case <-m.stop:
		return
	default:
		close(m.stop)
	}
	m.wg.Wait()
	m.mu.Lock()
	all := m.srv
	m.srv = map[string]*entry{}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, e := range all {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-e.ready
			if e.client != nil {
				e.client.Close()
			}
		}()
	}
	wg.Wait()
}

func (m *Manager) reap() {
	defer m.wg.Done()
	every := m.cfg.IdleTimeout / 4
	if every > 30*time.Second {
		every = 30 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case now := <-t.C:
			m.mu.Lock()
			var idle []*Client
			for id, e := range m.srv {
				select {
				case <-e.ready:
				default:
					continue
				}
				if e.client == nil {
					continue
				}
				if e.client.Err() != nil || e.client.Idle(now) >= m.cfg.IdleTimeout {
					idle = append(idle, e.client)
					delete(m.srv, id)
				}
			}
			m.mu.Unlock()
			for _, c := range idle {
				m.cfg.Logf("mcp %q: stopped (idle)", c.spec.Name)
				c.Close()
			}
		}
	}
}
