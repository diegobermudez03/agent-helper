package service

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/practice"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// Primer uso guiado (TASK-061): el chat de práctica y el tipo de carpeta de
// un chat para los ejemplos del estado vacío.

// createPractice crea un chat con el nombre de práctica del idioma y su
// carpeta propia en "Agent Helper", con los archivos de ejemplo. Cada vez
// es un chat y una carpeta nuevos ("Práctica 2"…): nunca toca una carpeta
// que ya exista.
func (s *Service) createPractice(ctx context.Context, p api.PracticeParams) (api.ChatDetail, error) {
	if err := s.cfg.Providers.Check(p.Provider); err != nil {
		return api.ChatDetail{}, invalid("%v", err)
	}
	if s.cfg.Home == "" {
		return api.ChatDetail{}, errors.New("the home folder is unknown")
	}
	title := practice.Title(p.Language)
	dir, err := run.ChatFolder(s.cfg.Home, title)
	if err != nil {
		return api.ChatDetail{}, err
	}
	if err := practice.Write(dir, p.Language); err != nil {
		os.RemoveAll(dir)
		return api.ChatDetail{}, err
	}
	// El nombre de la carpeta puede llevar un número ("Práctica 2"): el
	// chat se llama igual, para que se distingan en "Chats recientes".
	c, err := s.cfg.Store.CreateChat(ctx, store.NewChat{Title: filepath.Base(dir), TitleSource: store.TitleUser, Transport: p.Provider})
	if err != nil {
		os.RemoveAll(dir)
		return api.ChatDetail{}, err
	}
	if _, err := s.cfg.Store.ClaimChatWorkdir(ctx, c.ID, dir); err != nil {
		return api.ChatDetail{}, err
	}
	s.cfg.Logf("chat %s: practice folder (%s)", c.ID, practice.Lang(p.Language))
	return s.getChat(ctx, api.ChatParams{ChatID: c.ID})
}

func (s *Service) folderKind(ctx context.Context, p api.ChatParams) (api.FolderKindResult, error) {
	c, err := s.cfg.Store.GetChat(ctx, p.ChatID)
	if err != nil {
		return api.FolderKindResult{}, err
	}
	if c.Workdir == store.WorkdirHome {
		return api.FolderKindResult{Kind: api.FolderDocuments}, nil
	}
	dir := run.ResolveWorkdir(c, s.cfg.Home)
	if dir == "" {
		return api.FolderKindResult{Kind: api.FolderEmpty}, nil
	}
	return api.FolderKindResult{Kind: kindOf(dir)}, nil
}

// Hasta dónde mira kindOf: dos niveles y kindMaxEntries entradas bastan
// para distinguir un proyecto de programación de una carpeta de documentos,
// también en carpetas enormes.
const (
	kindMaxDepth   = 2
	kindMaxEntries = 2000
)

// Archivos que solo tiene un proyecto de programación.
var codeMarkers = map[string]bool{
	"go.mod": true, "package.json": true, "pyproject.toml": true, "requirements.txt": true, "setup.py": true,
	"cargo.toml": true, "pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "gemfile": true,
	"composer.json": true, "makefile": true, "cmakelists.txt": true, "pubspec.yaml": true, "package.swift": true,
	"tsconfig.json": true, "deno.json": true, "mix.exs": true,
}

var codeExts = map[string]bool{
	".go": true, ".py": true, ".js": true, ".mjs": true, ".ts": true, ".tsx": true, ".jsx": true, ".java": true,
	".kt": true, ".rs": true, ".c": true, ".h": true, ".cpp": true, ".cc": true, ".hpp": true, ".cs": true,
	".rb": true, ".php": true, ".swift": true, ".m": true, ".scala": true, ".sh": true, ".lua": true,
	".dart": true, ".vue": true, ".svelte": true, ".sql": true, ".ex": true, ".exs": true,
}

// kindOf dice si dir está vacía, parece un proyecto de programación (un
// archivo de proyecto, una carpeta .git o más archivos de código que de
// otro tipo) o tiene documentos.
func kindOf(dir string) string {
	skip := map[string]bool{}
	for _, d := range workspace.DefaultSkipDirs {
		skip[strings.ToLower(d)] = true
	}
	var code, other, seen int
	marker := false
	stop := errors.New("stop")
	root := filepath.Clean(dir)
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			return nil
		}
		if p == root {
			return nil
		}
		seen++
		if seen > kindMaxEntries || marker {
			return stop
		}
		name := strings.ToLower(d.Name())
		depth := strings.Count(strings.TrimPrefix(p, root+string(filepath.Separator)), string(filepath.Separator)) + 1
		if d.IsDir() {
			if name == ".git" || strings.HasSuffix(name, ".xcodeproj") {
				marker = true
				return stop
			}
			if skip[name] || strings.HasPrefix(name, ".") || depth >= kindMaxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		if (depth == 1 && codeMarkers[name]) || strings.HasSuffix(name, ".sln") || strings.HasSuffix(name, ".csproj") {
			marker = true
			return stop
		}
		if codeExts[filepath.Ext(name)] {
			code++
		} else {
			other++
		}
		return nil
	})
	switch {
	case marker || code > other:
		return api.FolderCode
	case code+other == 0:
		return api.FolderEmpty
	}
	return api.FolderDocuments
}
