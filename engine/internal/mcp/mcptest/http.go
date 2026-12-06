package mcptest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// Server es un servidor MCP remoto de prueba.
type Server struct {
	Tools *Tools
	// Auth, si no es nil, exige un token de ese servidor de autorización.
	Auth *AuthServer
	// SSE: responde cada petición con un flujo de eventos (con una
	// notificación antes de la respuesta) en vez de JSON.
	SSE bool
	// Legacy: solo el transporte HTTP+SSE antiguo, en Path (GET abre el
	// flujo; POST a Path da 405).
	Legacy bool
	// Path del endpoint MCP; por defecto /mcp.
	Path string

	mu       sync.Mutex
	sessions map[string]bool
	streams  map[string]chan []byte // transporte antiguo
	calls    map[string]int
	auths    []string // cabecera Authorization de cada POST
}

func (s *Server) path() string {
	if s.Path == "" {
		return "/mcp"
	}
	return s.Path
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Base es el origen de la petición (el servidor de prueba no sabe su puerto
// de antemano).
func Base(r *http.Request) string { return "http://" + r.Host }

// Handler sirve el endpoint MCP, los metadatos del recurso protegido y, con
// Auth, el servidor de autorización.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.mu.Lock()
	s.sessions, s.streams, s.calls = map[string]bool{}, map[string]chan []byte{}, map[string]int{}
	s.mu.Unlock()
	if s.Auth != nil {
		prm := func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, 200, map[string]any{
				"resource":                 Base(r) + s.path(),
				"authorization_servers":    []string{Base(r) + authPrefix},
				"scopes_supported":         []string{"mcp"},
				"bearer_methods_supported": []string{"header"},
			})
		}
		mux.HandleFunc("GET /.well-known/oauth-protected-resource"+s.path(), prm)
		s.Auth.register(mux)
	}
	mux.HandleFunc(s.path(), s.serveMCP)
	mux.HandleFunc("/messages", s.serveLegacyPost)
	return mux
}

// Calls dice cuántas veces se llamó cada herramienta.
func (s *Server) Calls(tool string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[tool]
}

// Authorizations son las cabeceras Authorization recibidas.
func (s *Server) Authorizations() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.auths...)
}

// ExpireSessions olvida todas las sesiones (el siguiente POST recibe 404).
func (s *Server) ExpireSessions() {
	s.mu.Lock()
	s.sessions = map[string]bool{}
	s.mu.Unlock()
}

// authorized comprueba el token; si falta o no vale, responde 401.
func (s *Server) authorized(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.Auth == nil {
		return "", true
	}
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	user, ok := s.Auth.Valid(tok, Base(r)+s.path())
	if !ok {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource%s", scope="mcp"`, Base(r), s.path()))
		writeJSON(w, 401, map[string]any{"error": "invalid_token"})
		return "", false
	}
	return user, true
}

func (s *Server) serveMCP(w http.ResponseWriter, r *http.Request) {
	if s.Legacy {
		if r.Method == http.MethodGet {
			s.serveLegacyStream(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	switch r.Method {
	case http.MethodPost:
	case http.MethodDelete:
		s.mu.Lock()
		delete(s.sessions, r.Header.Get("Mcp-Session-Id"))
		s.mu.Unlock()
		w.WriteHeader(200)
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	s.auths = append(s.auths, r.Header.Get("Authorization"))
	s.mu.Unlock()
	user, ok := s.authorized(w, r)
	if !ok {
		return
	}
	var m Msg
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&m); err != nil {
		http.Error(w, "bad json", 400)
		return
	}
	sid := r.Header.Get("Mcp-Session-Id")
	if m.Method == "initialize" {
		sid = newID()
		s.mu.Lock()
		s.sessions[sid] = true
		s.mu.Unlock()
		w.Header().Set("Mcp-Session-Id", sid)
	} else {
		s.mu.Lock()
		known := s.sessions[sid]
		s.mu.Unlock()
		if sid == "" {
			http.Error(w, "missing session", 400)
			return
		}
		if !known {
			http.Error(w, "unknown session", 404)
			return
		}
		if r.Header.Get("MCP-Protocol-Version") == "" {
			http.Error(w, "missing MCP-Protocol-Version", 400)
			return
		}
	}
	if len(m.ID) == 0 || m.Method == "" {
		s.Tools.Respond(r.Context(), m, "")
		w.WriteHeader(http.StatusAccepted)
		return
	}
	s.count(m)
	extra := ""
	if user != "" {
		extra = " (as " + user + ")"
	}
	fl, _ := w.(http.Flusher)
	var mu sync.Mutex
	var notes [][]byte
	event := func(b []byte) {
		fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
		if fl != nil {
			fl.Flush()
		}
	}
	if s.SSE {
		w.Header().Set("Content-Type", "text/event-stream")
		note, _ := json.Marshal(Msg{JSONRPC: "2.0", Method: "notifications/message", Params: json.RawMessage(`{"level":"info","data":"working"}`)})
		event(note)
	}
	// Las notificaciones (progreso) van en vivo con SSE; en JSON, si hay
	// alguna, la respuesta pasa a ser un flujo de eventos.
	notify := func(n Msg) {
		b, _ := json.Marshal(n)
		mu.Lock()
		defer mu.Unlock()
		if s.SSE {
			event(b)
		} else {
			notes = append(notes, b)
		}
	}
	reply := s.Tools.RespondNotify(r.Context(), m, extra, notify)
	if reply == nil {
		return // cancelada
	}
	b, _ := json.Marshal(reply)
	mu.Lock()
	defer mu.Unlock()
	if !s.SSE && len(notes) == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
		return
	}
	if !s.SSE {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, n := range notes {
			event(n)
		}
	}
	fmt.Fprintf(w, "id: 1\nevent: message\ndata: %s\n\n", b)
}

func (s *Server) count(m Msg) {
	if m.Method != "tools/call" {
		return
	}
	var p struct {
		Name string `json:"name"`
	}
	json.Unmarshal(m.Params, &p)
	s.mu.Lock()
	s.calls[p.Name]++
	s.mu.Unlock()
}

// serveLegacyStream abre el flujo del transporte antiguo.
func (s *Server) serveLegacyStream(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authorized(w, r); !ok {
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", 500)
		return
	}
	sid := newID()
	ch := make(chan []byte, 16)
	s.mu.Lock()
	s.streams[sid] = ch
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.streams, sid)
		s.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, "event: endpoint\ndata: /messages?session=%s\n\n", sid)
	fl.Flush()
	for {
		select {
		case b := <-ch:
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
			fl.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) serveLegacyPost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	user, ok := s.authorized(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	ch := s.streams[r.URL.Query().Get("session")]
	s.mu.Unlock()
	if ch == nil {
		http.Error(w, "unknown session", 404)
		return
	}
	var m Msg
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&m); err != nil {
		http.Error(w, "bad json", 400)
		return
	}
	w.WriteHeader(http.StatusAccepted)
	s.count(m)
	extra := ""
	if user != "" {
		extra = " (as " + user + ")"
	}
	go func() {
		notify := func(n Msg) {
			b, _ := json.Marshal(n)
			ch <- b
		}
		if reply := s.Tools.RespondNotify(context.Background(), m, extra, notify); reply != nil {
			b, _ := json.Marshal(reply)
			ch <- b
		}
	}()
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
