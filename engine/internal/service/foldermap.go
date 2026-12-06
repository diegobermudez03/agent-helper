package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// folderMapTTL es cuánto vale un mapa guardado si la carpeta no cambió.
const folderMapTTL = 24 * time.Hour

// folderMaps guarda el mapa de la carpeta de cada proyecto (TASK-052). Se
// rehace cuando cambia la huella de la carpeta (fechas de cambio de la raíz y
// de sus carpetas de primer nivel: añadir, quitar o renombrar algo en los dos
// primeros niveles las cambia) o pasa folderMapTTL.
type folderMaps struct {
	mu sync.Mutex
	m  map[string]folderMapEntry // por proyecto
}

type folderMapEntry struct {
	dir   string
	stamp string
	at    time.Time
	text  string
}

// folderMap es el mapa de la carpeta del proyecto, o "" si la carpeta está
// vacía o no se pudo leer (el mapa ayuda, pero no es imprescindible).
func (s *Service) folderMap(ctx context.Context, pr store.Project) string {
	dir := pr.Workdir
	if dir == "" {
		dir = s.cfg.Home
	}
	if dir == "" {
		return ""
	}
	stamp := folderStamp(dir)
	s.maps.mu.Lock()
	e, ok := s.maps.m[pr.ID]
	s.maps.mu.Unlock()
	if ok && e.dir == dir && e.stamp == stamp && time.Since(e.at) < folderMapTTL {
		return e.text
	}
	text, err := s.buildFolderMap(ctx, dir)
	if err != nil {
		s.cfg.Logf("folder map of project %s: %q", pr.ID, err.Error())
		return ""
	}
	s.maps.mu.Lock()
	if s.maps.m == nil {
		s.maps.m = map[string]folderMapEntry{}
	}
	s.maps.m[pr.ID] = folderMapEntry{dir: dir, stamp: stamp, at: time.Now(), text: text}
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

// withFolderMap pone el mapa de la carpeta delante del contexto del proyecto.
func withFolderMap(folderMap, context string) string {
	switch {
	case folderMap == "":
		return context
	case context == "":
		return strings.TrimRight(folderMap, "\n")
	}
	return folderMap + "\n" + context
}
