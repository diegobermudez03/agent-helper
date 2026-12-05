package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/projfile"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// Exportar e importar proyectos (TASK-032, ADR-0038). El archivo viaja a
// trozos entre el motor y el panel: el canal de Native Messaging no pasa
// mensajes de más de 1 MB, y así el motor no escribe ni lee archivos fuera de
// su carpeta (Chrome los descarga y el panel los lee con el selector de
// archivos del navegador).

const (
	// transferChunk es lo que lleva cada trozo antes de pasarlo a base64
	// (~700 KB en el mensaje).
	transferChunk = 512 << 10
	// transferTTL es cuánto vive un archivo exportado o una subida sin
	// terminar; maxTransfers, cuántos guarda el motor a la vez.
	transferTTL  = 15 * time.Minute
	maxTransfers = 4
)

// Textos neutros con los que se reemplazan las rutas del equipo al exportar.
const (
	folderPlaceholder = "<project folder>"
	homePlaceholder   = "~"
)

type transfer struct {
	mu      sync.Mutex // serializa los trozos y la importación
	upload  bool
	data    []byte
	archive *projfile.Archive // subida terminada y leída
	expires time.Time
}

type transfers struct {
	mu sync.Mutex
	m  map[string]*transfer
}

func (t *transfers) put(x *transfer) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[string]*transfer{}
	}
	t.expireLocked()
	for len(t.m) >= maxTransfers {
		oldest := ""
		for id, y := range t.m {
			if oldest == "" || y.expires.Before(t.m[oldest].expires) {
				oldest = id
			}
		}
		delete(t.m, oldest)
	}
	id := store.NewID("xfer")
	x.expires = time.Now().Add(transferTTL)
	t.m[id] = x
	return id
}

func (t *transfers) get(id string, upload bool) (*transfer, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.expireLocked()
	x := t.m[id]
	if x == nil || x.upload != upload {
		return nil, invalid("the file transfer %q is unknown or expired; start again", id)
	}
	x.expires = time.Now().Add(transferTTL)
	return x, nil
}

func (t *transfers) drop(id string) {
	t.mu.Lock()
	delete(t.m, id)
	t.mu.Unlock()
}

func (t *transfers) expireLocked() {
	now := time.Now()
	for id, x := range t.m {
		if now.After(x.expires) {
			delete(t.m, id)
		}
	}
}

func (s *Service) exportProject(ctx context.Context, p api.ProjectParams) (api.ExportResult, error) {
	pr, err := s.cfg.Store.GetProject(ctx, p.ProjectID)
	if err != nil {
		return api.ExportResult{}, err
	}
	a, err := s.cfg.Store.ExportProject(ctx, pr.ID)
	if err != nil {
		return api.ExportResult{}, err
	}
	rep, err := s.pathReplacer(ctx, pr)
	if err != nil {
		return api.ExportResult{}, err
	}
	a.Rewrite(rep.Replace)
	a.Manifest.AppVersion = version.Engine
	a.Manifest.ExportedAt = time.Now().UnixMilli()
	var buf bytes.Buffer
	if err := projfile.Encode(&buf, a); err != nil {
		return api.ExportResult{}, err
	}
	if buf.Len() > projfile.MaxFileBytes {
		return api.ExportResult{}, invalid("the project file would take %d MB; the limit is %d MB", buf.Len()>>20, projfile.MaxFileBytes>>20)
	}
	id := s.xfers.put(&transfer{data: buf.Bytes()})
	s.cfg.Logf("project %s: exported %d chats and %d tasks (%d bytes, %d unfinished skipped)", pr.ID, len(a.Chats), len(a.Runs), buf.Len(), a.Manifest.Skipped)
	return api.ExportResult{TransferID: id, FileName: exportFileName(pr.Name), Size: buf.Len(), Chunks: (buf.Len() + transferChunk - 1) / transferChunk,
		Chats: len(a.Chats), Runs: len(a.Runs), Skipped: a.Manifest.Skipped}, nil
}

// pathReplacer reemplaza las rutas del equipo que pueden aparecer en los
// textos del proyecto: la carpeta de cada tarea, los adjuntos (por la ruta
// con que los ve la IA) y la carpeta personal.
func (s *Service) pathReplacer(ctx context.Context, pr store.Project) (*projfile.Replacer, error) {
	rep := &projfile.Replacer{}
	add := func(path, with string) {
		rep.Add(path, with)
		// En macOS /tmp es /private/tmp: la ruta puede salir de las dos formas.
		if rest, ok := strings.CutPrefix(path, "/private/"); ok {
			rep.Add("/"+rest, with)
		}
	}
	atts, err := s.cfg.Store.ListAttachments(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range atts {
		add(a.Path, workspace.AttachPrefix+"/"+a.Name)
	}
	runs, err := s.cfg.Store.ProjectRuns(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	dirs := map[string]bool{pr.Workdir: true}
	for _, r := range runs {
		dirs[r.Workdir] = true
	}
	for d := range dirs {
		if d != "" && d != s.cfg.Home {
			add(d, folderPlaceholder)
		}
	}
	if s.cfg.Home != "" {
		add(s.cfg.Home, homePlaceholder)
	}
	return rep, nil
}

// exportFileName sugiere un nombre de archivo a partir del nombre del
// proyecto, sin caracteres que algún sistema rechace.
func exportFileName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == ' ':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	base := strings.Trim(clip(strings.TrimSpace(b.String()), 80, ""), " -")
	if base == "" {
		base = "proyecto"
	}
	return base + ".agent-helper.zip"
}

func (s *Service) exportChunk(_ context.Context, p api.ChunkParams) (api.ChunkResult, error) {
	x, err := s.xfers.get(p.TransferID, false)
	if err != nil {
		return api.ChunkResult{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	start := p.Index * transferChunk
	if p.Index < 0 || start >= len(x.data) && !(start == 0 && len(x.data) == 0) {
		return api.ChunkResult{}, invalid("chunk %d is out of range", p.Index)
	}
	end := min(start+transferChunk, len(x.data))
	if end == len(x.data) {
		s.xfers.drop(p.TransferID) // último trozo: ya no hace falta
	}
	return api.ChunkResult{Data: base64.StdEncoding.EncodeToString(x.data[start:end])}, nil
}

func (s *Service) uploadProject(_ context.Context, p api.UploadParams) (api.UploadResult, error) {
	chunk, err := base64.StdEncoding.DecodeString(p.Data)
	if err != nil {
		return api.UploadResult{}, invalid("data is not base64: %v", err)
	}
	if len(chunk) > transferChunk {
		return api.UploadResult{}, invalid("each chunk takes at most %d bytes", transferChunk)
	}
	var x *transfer
	id := p.TransferID
	if id == "" {
		x = &transfer{upload: true}
		id = s.xfers.put(x)
	} else if x, err = s.xfers.get(id, true); err != nil {
		return api.UploadResult{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.archive != nil {
		return api.UploadResult{}, invalid("this upload is already complete")
	}
	if len(x.data)+len(chunk) > projfile.MaxFileBytes {
		s.xfers.drop(id)
		return api.UploadResult{}, invalid("El archivo es demasiado grande: el máximo es %d MB.", projfile.MaxFileBytes>>20)
	}
	x.data = append(x.data, chunk...)
	out := api.UploadResult{TransferID: id, Size: len(x.data)}
	if !p.Done {
		return out, nil
	}
	a, err := projfile.Decode(x.data)
	if err != nil {
		s.xfers.drop(id)
		s.cfg.Logf("project import: %q", err.Error())
		return api.UploadResult{}, importError(err)
	}
	x.archive, x.data = a, nil
	out.Preview = &api.ImportPreview{Name: a.Project.Name, AppVersion: a.Manifest.AppVersion, ExportedAt: a.Manifest.ExportedAt,
		Chats: len(a.Chats), Runs: len(a.Runs), Memory: a.Project.Memory}
	return out, nil
}

// importError dice al usuario, en español, por qué no se puede importar.
func importError(err error) error {
	switch {
	case errors.Is(err, projfile.ErrNewer):
		return invalid("Este proyecto se exportó con una versión más nueva de Agent Helper. Actualiza Agent Helper para importarlo.")
	case errors.Is(err, projfile.ErrTooLarge):
		return invalid("El archivo es demasiado grande para importarlo.")
	case errors.Is(err, projfile.ErrDamaged):
		return invalid("El archivo del proyecto está dañado y no se puede importar.")
	default:
		return invalid("Este archivo no es un proyecto exportado de Agent Helper.")
	}
}

func (s *Service) importProject(ctx context.Context, p api.ImportParams) (api.ImportResult, error) {
	x, err := s.xfers.get(p.TransferID, true)
	if err != nil {
		return api.ImportResult{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.archive == nil {
		return api.ImportResult{}, invalid("the upload is not complete")
	}
	a := x.archive
	name := p.Name
	if strings.TrimSpace(name) == "" {
		name = a.Project.Name
	}
	if name, err = cleanName(name); err != nil {
		return api.ImportResult{}, err
	}
	if len(a.Project.Memory) > maxMemoryBytes {
		return api.ImportResult{}, invalid("La memoria del proyecto es demasiado larga (%d bytes; el máximo es %d).", len(a.Project.Memory), maxMemoryBytes)
	}
	dir := ""
	if p.Workdir != "" {
		if dir, err = s.checkWorkdir(p.Workdir); err != nil {
			return api.ImportResult{}, err
		}
	}
	runDir := dir
	if runDir == "" {
		runDir = s.cfg.Home
	}
	if runDir == "" {
		return api.ImportResult{}, errors.New("no home folder to use as the project folder")
	}
	pr, err := s.cfg.Store.ImportProject(ctx, a, name, dir, filepath.Clean(runDir))
	if err != nil {
		return api.ImportResult{}, err
	}
	x.archive = nil // una subida crea un solo proyecto
	s.xfers.drop(p.TransferID)
	s.cfg.Logf("project %s: imported %d chats and %d tasks", pr.ID, len(a.Chats), len(a.Runs))
	return api.ImportResult{Project: s.projectDetail(pr), Chats: len(a.Chats), Runs: len(a.Runs)}, nil
}
