package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/projfile"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// Exportar e importar chats (TASK-032, ADR-0038; un chat desde TASK-068). El archivo viaja a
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
	folderPlaceholder = "<chat folder>"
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

func (s *Service) exportChat(ctx context.Context, p api.ChatParams) (api.ExportResult, error) {
	c, err := s.cfg.Store.GetChat(ctx, p.ChatID)
	if err != nil {
		return api.ExportResult{}, err
	}
	a, err := s.cfg.Store.ExportChat(ctx, c.ID)
	if err != nil {
		return api.ExportResult{}, err
	}
	rep, err := s.pathReplacer(ctx, c)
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
		return api.ExportResult{}, invalid("the chat file would take %d MB; the limit is %d MB", buf.Len()>>20, projfile.MaxFileBytes>>20)
	}
	id := s.xfers.put(&transfer{data: buf.Bytes()})
	s.cfg.Logf("chat %s: exported %d tasks (%d bytes, %d unfinished skipped)", c.ID, len(a.Runs), buf.Len(), a.Manifest.Skipped)
	return api.ExportResult{TransferID: id, FileName: exportFileName(c.Title), Size: buf.Len(), Chunks: (buf.Len() + transferChunk - 1) / transferChunk,
		Chats: len(a.Chats), Runs: len(a.Runs), Skipped: a.Manifest.Skipped}, nil
}

// pathReplacer reemplaza las rutas del equipo que pueden aparecer en los
// textos del chat: la carpeta de cada tarea, los adjuntos (por la ruta con
// que los ve la IA) y la carpeta personal.
func (s *Service) pathReplacer(ctx context.Context, c store.Chat) (*projfile.Replacer, error) {
	rep := &projfile.Replacer{}
	// Una misma carpeta puede estar escrita de varias formas (en macOS con
	// /private, en Windows con el nombre corto de 8.3): se quitan todas.
	add := func(path, with string) {
		for _, form := range pathForms(path) {
			rep.Add(form, with)
		}
	}
	atts, err := s.cfg.Store.ListAttachments(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range atts {
		add(a.Path, workspace.AttachPrefix+"/"+a.Name)
	}
	runs, err := s.cfg.Store.ListRuns(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	dirs := map[string]bool{run.ResolveWorkdir(c, s.cfg.Home): true}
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

// exportFileName sugiere un nombre de archivo a partir del nombre del chat,
// sin caracteres que algún sistema rechace.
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
		base = "chat"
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

func (s *Service) uploadChat(_ context.Context, p api.UploadParams) (api.UploadResult, error) {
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
		return api.UploadResult{}, invalidFor("import_too_large", map[string]any{"max_mb": projfile.MaxFileBytes >> 20}, "the file is too large: the maximum is %d MB", projfile.MaxFileBytes>>20)
	}
	x.data = append(x.data, chunk...)
	out := api.UploadResult{TransferID: id, Size: len(x.data)}
	if !p.Done {
		return out, nil
	}
	a, err := projfile.Decode(x.data)
	if err != nil {
		s.xfers.drop(id)
		s.cfg.Logf("chat import: %q", err.Error())
		return api.UploadResult{}, importError(err)
	}
	x.archive, x.data = a, nil
	if len(a.Chats) == 0 {
		s.xfers.drop(id)
		return api.UploadResult{}, invalidFor("import_empty", nil, "this file has no chat to import")
	}
	out.Preview = &api.ImportPreview{Name: a.Manifest.Name, AppVersion: a.Manifest.AppVersion, ExportedAt: a.Manifest.ExportedAt,
		Chats: len(a.Chats), Runs: len(a.Runs), Memory: a.Chats[0].Memory}
	return out, nil
}

// importError dice por qué no se puede importar (el panel lo traduce por su motivo).
func importError(err error) error {
	switch {
	case errors.Is(err, projfile.ErrNewer):
		return invalidFor("import_newer", nil, "this chat was exported with a newer version of Agent Helper")
	case errors.Is(err, projfile.ErrTooLarge):
		return invalidFor("import_too_large_content", nil, "the file is too large to import")
	case errors.Is(err, projfile.ErrDamaged):
		return invalidFor("import_damaged", nil, "the file is damaged and cannot be imported")
	default:
		return invalidFor("import_not_chat", nil, "this file is not a chat exported from Agent Helper")
	}
}

func (s *Service) importChats(ctx context.Context, p api.ImportParams) (api.ImportResult, error) {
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
	if strings.TrimSpace(p.Name) != "" && len(a.Chats) != 1 {
		return api.ImportResult{}, invalid("a name only applies to a file with one chat (this one has %d)", len(a.Chats))
	}
	dir := ""
	if p.Workdir != "" {
		if dir, err = s.checkWorkdir(p.Workdir); err != nil {
			return api.ImportResult{}, err
		}
	}
	targets := make([]store.ImportTarget, 0, len(a.Chats))
	var made []string // carpetas creadas aquí, por si no se importa
	defer func() {
		for _, d := range made {
			os.Remove(d)
		}
	}()
	for _, c := range a.Chats {
		if len(c.Memory) > maxMemoryBytes {
			return api.ImportResult{}, invalidFor("import_memory_too_long", map[string]any{"title": c.Title, "bytes": len(c.Memory), "max": maxMemoryBytes},
				"the memory of chat %q is too long (%d bytes; the maximum is %d)", c.Title, len(c.Memory), maxMemoryBytes)
		}
		title := c.Title
		if strings.TrimSpace(p.Name) != "" {
			title = p.Name
		}
		if title, err = cleanTitle(title); err != nil {
			return api.ImportResult{}, err
		}
		t := store.ImportTarget{Title: title, Workdir: dir, RunWorkdir: dir}
		switch dir {
		case "":
			// Cada chat importado tiene su carpeta propia, como uno nuevo.
			if t.Workdir, err = run.ChatFolder(s.cfg.Home, title); err != nil {
				return api.ImportResult{}, err
			}
			made = append(made, t.Workdir)
			t.RunWorkdir, t.Own = t.Workdir, true
		case store.WorkdirHome:
			t.RunWorkdir = s.cfg.Home
		}
		t.RunWorkdir = filepath.Clean(t.RunWorkdir)
		targets = append(targets, t)
	}
	chats, err := s.cfg.Store.ImportChats(ctx, a, targets)
	if err != nil {
		return api.ImportResult{}, err
	}
	made = nil
	x.archive = nil // una subida se importa una sola vez
	s.xfers.drop(p.TransferID)
	out := api.ImportResult{Chats: make([]api.ChatDetail, 0, len(chats)), Runs: len(a.Runs)}
	for _, c := range chats {
		d, err := s.chatDetail(ctx, c)
		if err != nil {
			return api.ImportResult{}, err
		}
		out.Chats = append(out.Chats, d)
		s.cfg.Logf("chat %s: imported", c.ID)
	}
	s.cfg.Logf("import: %d chats and %d tasks", len(chats), len(a.Runs))
	return out, nil
}
