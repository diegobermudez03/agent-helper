package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// folderMapTTL es cuánto vale un mapa guardado si la carpeta no cambió.
const folderMapTTL = 24 * time.Hour

// folderMaps guarda el mapa de cada carpeta de trabajo (TASK-052). Se
// rehace cuando cambia la huella de la carpeta (fechas de cambio de la raíz y
// de sus carpetas de primer nivel: añadir, quitar o renombrar algo en los dos
// primeros niveles las cambia) o pasa folderMapTTL.
type folderMaps struct {
	mu sync.Mutex
	m  map[string]folderMapEntry // por carpeta
}

type folderMapEntry struct {
	stamp string
	at    time.Time
	text  string
}

// folderMap es el mapa de la carpeta dir, o "" si no hay carpeta, está vacía
// o no se pudo leer (el mapa ayuda, pero no es imprescindible).
func (s *Service) folderMap(ctx context.Context, dir string) string {
	if dir == "" {
		return ""
	}
	stamp := folderStamp(dir)
	s.maps.mu.Lock()
	e, ok := s.maps.m[dir]
	s.maps.mu.Unlock()
	if ok && e.stamp == stamp && time.Since(e.at) < folderMapTTL {
		return e.text
	}
	text, err := s.buildFolderMap(ctx, dir)
	if err != nil {
		s.cfg.Logf("folder map of %q: %q", dir, err.Error())
		return ""
	}
	s.maps.mu.Lock()
	if s.maps.m == nil {
		s.maps.m = map[string]folderMapEntry{}
	}
	s.maps.m[dir] = folderMapEntry{stamp: stamp, at: time.Now(), text: text}
	s.maps.mu.Unlock()
	return text
}

func (s *Service) buildFolderMap(ctx context.Context, dir string) (string, error) {
	if err := workspace.CheckRoot(realDir(dir), s.homeDir()); err != nil {
		return "", err
	}
	ws, err := workspace.New([]workspace.RootSpec{{Name: "project", Path: dir}}, workspace.Options{Home: s.cfg.Home})
	if err != nil {
		return "", err
	}
	defer ws.Close()
	return ws.FolderMap(ctx)
}

func (s *Service) homeDir() string {
	if s.cfg.Home != "" {
		return s.cfg.Home
	}
	h, _ := os.UserHomeDir()
	return h
}

func realDir(dir string) string {
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		return r
	}
	return filepath.Clean(dir)
}

// folderStamp resume las fechas de cambio de dir y de sus carpetas de primer
// nivel.
func folderStamp(dir string) string {
	info, err := os.Stat(dir)
	if err != nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d", info.ModTime().UnixNano())
	entries, err := os.ReadDir(dir)
	if err != nil {
		return b.String()
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if fi, err := e.Info(); err == nil {
			fmt.Fprintf(&b, ";%s:%d", e.Name(), fi.ModTime().UnixNano())
		}
	}
	return b.String()
}

// checkWorkdir valida la carpeta de trabajo que llega en runs.start y
// devuelve su ruta absoluta y resuelta.
func (s *Service) checkWorkdir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", invalidFor("no_folder", nil, "the cycle needs a working folder: choose one in the panel")
	}
	if !filepath.IsAbs(dir) {
		return "", invalid("the folder must be an absolute path")
	}
	real := realDir(dir)
	info, err := os.Stat(real)
	if err != nil {
		return "", invalidFor("bad_folder", nil, "the folder is not available: %v", err)
	}
	if !info.IsDir() {
		return "", invalidFor("bad_folder", nil, "%s is not a folder", dir)
	}
	home := s.homeDir()
	if home != "" && home != "-" && real == realDir(home) {
		return "", invalidFor("bad_folder", nil, "the whole home folder cannot be the working folder; choose a folder inside it")
	}
	if err := workspace.CheckRoot(real, home); err != nil {
		return "", invalidFor("bad_folder", nil, "%v", err)
	}
	return real, nil
}

// resultOf decodifica el resultado guardado de una acción, o nil si no lo
// tiene o no se puede leer.
func resultOf(a store.Action) *protocol.ToolResult {
	if a.Result == "" {
		return nil
	}
	var res protocol.ToolResult
	if err := json.Unmarshal([]byte(a.Result), &res); err != nil {
		return nil
	}
	return &res
}
