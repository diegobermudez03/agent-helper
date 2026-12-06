// Package files guarda el contenido binario que llega a una tarea (una
// imagen de un conector MCP, el cuerpo binario de http_request; TASK-056)
// como archivos en <carpeta de datos>/files/<tarea>/. La IA recibe el tipo,
// el tamaño y la ruta, y puede usarla con run_command (copiarla a la carpeta
// del proyecto, convertirla) con aprobación. La limpieza de datos viejos
// borra la carpeta de cada tarea terminada (service, pruneData).
package files

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/diegobermudez03/agent-helper/engine/internal/quarantine"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// MaxBytes es el tamaño máximo de un archivo guardado.
const MaxBytes = 32 << 20

// Saved es un archivo guardado.
type Saved struct {
	Path     string
	MimeType string
	Bytes    int
}

// Store guarda archivos bajo Dir.
type Store struct {
	Dir string

	mu   sync.Mutex
	next map[string]int // tarea/acción → siguiente número
}

// New crea el Store; dir vacío = no se guarda nada (Save falla).
func New(dir string) *Store { return &Store{Dir: dir, next: map[string]int{}} }

// ErrUnavailable: no hay carpeta para guardar (p. ej. el CLI sin tarea).
var ErrUnavailable = errors.New("there is no folder to save files for this task")

var safeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// Save guarda data para la acción del contexto. hint sugiere el nombre (un
// nombre de archivo o una URI; se limpia), mimeType la extensión si hint no
// trae una.
func (s *Store) Save(ctx context.Context, hint, mimeType string, data []byte) (Saved, error) {
	if s == nil || s.Dir == "" {
		return Saved{}, ErrUnavailable
	}
	ref, ok := tools.ActionFrom(ctx)
	if !ok {
		return Saved{}, ErrUnavailable
	}
	if len(data) > MaxBytes {
		return Saved{}, fmt.Errorf("the content takes %d bytes; the limit is %d", len(data), MaxBytes)
	}
	dir := filepath.Join(s.Dir, safeName.ReplaceAllString(ref.RunID, "_"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Saved{}, err
	}
	s.mu.Lock()
	key := ref.RunID + "/" + ref.ActionID
	s.next[key]++
	n := s.next[key]
	s.mu.Unlock()
	name := baseName(hint)
	ext := filepath.Ext(name)
	if ext == "" {
		ext = extFor(mimeType)
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if stem == "" {
		stem = "file"
	}
	stem = clip(stem, 60)
	file := fmt.Sprintf("%s-%d-%s%s", safeName.ReplaceAllString(ref.ActionID, "_"), n, stem, ext)
	p := filepath.Join(dir, file)
	// O_EXCL: nunca pisar un archivo (un motor reiniciado vuelve a contar
	// desde 1 para una acción que se repite).
	for i := 2; ; i++ {
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) && i < 1000 {
			p = filepath.Join(dir, fmt.Sprintf("%s-%d-%s-%d%s", safeName.ReplaceAllString(ref.ActionID, "_"), n, stem, i, ext))
			continue
		}
		if err != nil {
			return Saved{}, err
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if err := errors.Join(werr, cerr); err != nil {
			os.Remove(p)
			return Saved{}, err
		}
		break
	}
	// Lo que escribe el motor no debería llevar cuarentena (ADR-0032), pero
	// un motor lanzado como hijo de Chrome la hereda: la IA podría querer
	// ejecutar o abrir el archivo.
	quarantine.Clear(p)
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return Saved{Path: p, MimeType: mimeType, Bytes: len(data)}, nil
}

// baseName saca un nombre de archivo de un nombre o una URI.
func baseName(hint string) string {
	hint = strings.TrimSpace(hint)
	if i := strings.IndexAny(hint, "?#"); i >= 0 {
		hint = hint[:i]
	}
	hint = strings.TrimRight(hint, "/")
	if i := strings.LastIndexAny(hint, `/\:`); i >= 0 {
		hint = hint[i+1:]
	}
	hint = strings.Trim(safeName.ReplaceAllString(hint, "_"), "._")
	return hint
}

var knownExt = map[string]string{
	"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp", "image/svg+xml": ".svg",
	"audio/mpeg": ".mp3", "audio/wav": ".wav", "audio/x-wav": ".wav", "audio/ogg": ".ogg", "audio/mp4": ".m4a",
	"application/pdf": ".pdf", "application/zip": ".zip", "application/json": ".json", "text/plain": ".txt",
	"application/octet-stream": ".bin",
}

func extFor(mimeType string) string {
	mt, _, err := mime.ParseMediaType(mimeType)
	if err != nil {
		return ".bin"
	}
	if e, ok := knownExt[mt]; ok {
		return e
	}
	if exts, err := mime.ExtensionsByType(mt); err == nil && len(exts) > 0 {
		return exts[0]
	}
	return ".bin"
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Describe es la línea que recibe la IA por un archivo guardado.
func (f Saved) Describe(what string) string {
	return fmt.Sprintf("[%s %s, %s, saved as file: %s. Use it with run_command (for example, copy it into the project folder); it is deleted some days after the task ends]",
		what, f.MimeType, Size(f.Bytes), f.Path)
}

// Size es un tamaño legible.
func Size(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}
