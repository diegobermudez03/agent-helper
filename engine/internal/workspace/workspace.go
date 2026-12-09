// Package workspace da acceso a las raíces que el usuario autoriza y expone
// las herramientas list_dir, search_files, read_file y apply_patch. La
// escritura (patch.go) siempre pasa por propuesta, aprobación y aplicación.
//
// Seguridad, en dos capas:
//
//  1. Toda E/S pasa por os.Root, que impide salir de la raíz con "..",
//     rutas absolutas o symlinks, incluso si el árbol cambia durante la
//     operación.
//  2. Antes de abrir nada, el motor resuelve la ruta componente a componente
//     (siguiendo symlinks con un máximo de saltos) para conocer la ruta real
//     dentro de la raíz. Así rechaza escapes con un error claro y aplica la
//     lista de secretos también a symlinks que apuntan a un secreto.
//
// Límite conocido: los hard links a archivos de fuera de la raíz no se pueden
// distinguir de un archivo normal; os.Root tampoco los detecta.
package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/doctext"
	"github.com/diegobermudez03/agent-helper/engine/internal/trash"
)

// Límites por llamada, verificados en el motor. Son constantes a propósito:
// el modelo no puede ampliarlos.
const (
	MaxPathChars  = 1024 // longitud máxima de una ruta recibida
	MaxSymlinkHop = 16   // saltos de symlink al resolver una ruta

	MaxReadLines = 400      // líneas por llamada a read_file
	MaxReadBytes = 64 << 10 // bytes de salida por llamada a read_file
	MaxLineBytes = 2000     // bytes por línea antes de recortarla
	MaxFileBytes = 16 << 20 // read_file rechaza archivos más grandes

	MaxListEntries = 500 // entradas por llamada a list_dir

	MaxSearchResults     = 100     // coincidencias por llamada a search_files
	DefaultSearchResults = 50      // si el modelo no pide otro valor
	MaxSnippetBytes      = 300     // bytes por fragmento de coincidencia
	MaxSearchFiles       = 5000    // archivos examinados por llamada
	MaxSearchFileBytes   = 1 << 20 // archivos más grandes se omiten en búsquedas
	MaxSearchOutputBytes = 64 << 10
	MaxSearchDirs        = 5000             // carpetas recorridas por llamada
	MaxSearchDuration    = 10 * time.Second // tiempo máximo de una búsqueda
	MaxQueryChars        = 512

	sniffBytes = 8 << 10 // bytes iniciales donde se busca un NUL (binario)
)

// Kind clasifica los errores de las herramientas.
type Kind string

const (
	KindInvalid     Kind = "invalid"      // argumento mal formado
	KindOutsideRoot Kind = "outside_root" // la ruta sale de la raíz
	KindSecret      Kind = "secret"       // excluido por la lista de secretos
	KindNotFound    Kind = "not_found"
	KindNotDir      Kind = "not_dir"
	KindIsDir       Kind = "is_dir"
	KindNotRegular  Kind = "not_regular" // dispositivo, FIFO, socket
	KindBinary      Kind = "binary"
	KindTooLarge    Kind = "too_large"
	KindSymlinkLoop Kind = "symlink_loop"
	KindIO          Kind = "io"
	KindNoMatch     Kind = "no_match" // old_text no aparece o aparece varias veces
	KindStale       Kind = "stale"    // base_version ya no es la actual
	KindExists      Kind = "exists"   // se pidió crear un archivo que ya existe
	KindConflict    Kind = "conflict" // el archivo cambió entre propuesta y aplicación
	KindRejected    Kind = "rejected" // el usuario no aprobó la escritura
)

// Error es un error de herramienta. Message está en inglés, pensado para el
// modelo, y nunca incluye rutas absolutas del equipo.
type Error struct {
	Kind    Kind
	Path    string // ruta tal como la ve el modelo
	Message string
}

func (e *Error) Error() string {
	if e.Path == "" {
		return e.Message
	}
	return e.Path + ": " + e.Message
}

// IsDenied indica si el error corresponde a una acción rechazada por política
// o por el usuario (fuera de raíz, secreto, parche no aprobado), para
// reportarla como "denied" y no como fallo.
func IsDenied(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Kind == KindOutsideRoot || e.Kind == KindSecret || e.Kind == KindRejected)
}

func errf(kind Kind, p, format string, args ...any) *Error {
	return &Error{Kind: kind, Path: p, Message: fmt.Sprintf(format, args...)}
}

// RootSpec es una carpeta autorizada. Name es como el modelo la ve cuando hay
// varias raíces.
type RootSpec struct {
	Name string
	Path string
}

// Options configura el acceso. Los campos nil usan los valores por defecto.
type Options struct {
	// SecretPatterns sustituye a DefaultSecretPatterns (ver Denylist).
	SecretPatterns []string
	// SkipDirs sustituye a DefaultSkipDirs (ignore.go).
	SkipDirs []string
	// ApprovePatch decide cada apply_patch. Si es nil, apply_patch nunca
	// escribe: sin aprobación no hay escritura.
	ApprovePatch ApproveFunc
	// Home es la carpeta personal del usuario. Una raíz que sea esa carpeta
	// suma HomeSecretPatterns a sus secretos. Vacío = os.UserHomeDir();
	// "-" desactiva la regla (pruebas).
	Home string
	// Extract saca el texto de PDF, DOCX y XLSX para read_file (ADR-0025).
	// nil = doctext.InProcess (pruebas); el motor pasa doctext.Subprocess.
	Extract doctext.Extractor
	// UndoDir es donde se guarda, antes de cada cambio de apply_patch,
	// delete_path y move_path, lo necesario para deshacerlo (ADR-0028).
	// Vacío = sin copias (pruebas y CLI).
	UndoDir string
	// MaxUndoBytes es el tope de la copia por acción (0 =
	// DefaultMaxUndoBytes).
	MaxUndoBytes int64
	// Trash manda a la papelera del sistema lo que borra delete_path (y lo
	// que pisa un "deshacer de todos modos"). nil = se borra.
	Trash trash.Func
	// Attached son los archivos de fuera de la carpeta que el usuario adjuntó
	// al proyecto (ADR-0033); la IA los ve como "@attached/<nombre>".
	Attached []Attached
}

type root struct {
	name  string
	abs   string // ruta absoluta de la raíz, para fijar el cwd de un proceso
	r     *os.Root
	extra *Denylist // secretos propios de esta raíz (carpeta personal), o nil
	// only y shown: raíz de un adjunto (attach.go). only es el único nombre
	// accesible dentro de la carpeta y shown, la ruta que ve la IA. r es nil
	// si la carpeta ya no se pudo abrir.
	only  string
	shown string
}

// Workspace agrupa las raíces autorizadas. Es seguro para uso concurrente.
type Workspace struct {
	roots    []*root
	attached []*root // adjuntos de fuera de las raíces (attach.go)
	secrets  *Denylist
	skipDirs []string
	approve  ApproveFunc
	// searchTime es MaxSearchDuration; las pruebas lo acortan.
	searchTime time.Duration
	// extract y extractTime leen documentos (readdoc.go); docs guarda los
	// últimos extraídos.
	extract     doctext.Extractor
	extractTime time.Duration
	docs        docCache
	// undoDir, maxUndoBytes y trash: ver Options.
	undoDir      string
	maxUndoBytes int64
	trash        trash.Func
}

var rootNamePattern = func(s string) bool {
	if s == "" || len(s) > 64 || s == "." || s == ".." {
		return false
	}
	return !strings.ContainsAny(s, `/\:`+"\x00")
}

// New abre las raíces. Con una sola raíz las rutas son relativas a ella; con
// varias, el primer componente de la ruta es el nombre de la raíz.
func New(specs []RootSpec, opts Options) (*Workspace, error) {
	if len(specs) == 0 {
		return nil, errors.New("workspace: at least one root is required")
	}
	patterns := opts.SecretPatterns
	if patterns == nil {
		patterns = DefaultSecretPatterns
	}
	secrets, err := NewDenylist(patterns)
	if err != nil {
		return nil, err
	}
	skip := opts.SkipDirs
	if skip == nil {
		skip = DefaultSkipDirs
	}
	w := &Workspace{secrets: secrets, skipDirs: slices.Clone(skip), approve: opts.ApprovePatch, searchTime: MaxSearchDuration,
		extract: opts.Extract, extractTime: MaxExtractDuration, undoDir: opts.UndoDir, maxUndoBytes: opts.MaxUndoBytes, trash: opts.Trash}
	if w.maxUndoBytes <= 0 {
		w.maxUndoBytes = DefaultMaxUndoBytes
	}
	if w.extract == nil {
		w.extract = doctext.InProcess
	}
	home := opts.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "-" {
		home = ""
	}
	var homeRules *Denylist
	if home != "" {
		home = realPath(home)
		if homeRules, err = NewDenylist(HomeSecretPatterns); err != nil {
			return nil, err
		}
	}
	for _, s := range specs {
		if !rootNamePattern(s.Name) {
			w.Close()
			return nil, fmt.Errorf("workspace: invalid root name %q", s.Name)
		}
		for _, existing := range w.roots {
			if existing.name == s.Name {
				w.Close()
				return nil, fmt.Errorf("workspace: duplicate root name %q", s.Name)
			}
		}
		abs, err := filepath.Abs(s.Path)
		if err != nil {
			w.Close()
			return nil, fmt.Errorf("workspace: root %q: %w", s.Name, err)
		}
		r, err := os.OpenRoot(abs)
		if err != nil {
			w.Close()
			return nil, fmt.Errorf("workspace: open root %q: %w", s.Name, err)
		}
		rt := &root{name: s.Name, abs: abs, r: r}
		if homeRules != nil && realPath(abs) == home {
			rt.extra = homeRules
		}
		w.roots = append(w.roots, rt)
	}
	if err := w.openAttached(opts.Attached); err != nil {
		w.Close()
		return nil, err
	}
	return w, nil
}

// Close libera las raíces.
func (w *Workspace) Close() error {
	var errs []error
	for _, r := range w.roots {
		errs = append(errs, r.r.Close())
	}
	for _, r := range w.attached {
		if r.r != nil {
			errs = append(errs, r.r.Close())
		}
	}
	return errors.Join(errs...)
}

func (w *Workspace) multi() bool { return len(w.roots) > 1 }

// secret indica si rel (relativa a la raíz r) está excluida por la lista de
// secretos general o por la propia de la raíz.
func (w *Workspace) secret(r *root, rel string) bool {
	return w.secrets.Match(rel) || (r.extra != nil && r.extra.Match(rel))
}

// target es una ruta ya resuelta dentro de una raíz.
type target struct {
	root *root
	rel  string      // ruta real dentro de la raíz, con "/", "" = la raíz
	info fs.FileInfo // Lstat del destino final (nunca un symlink)
}

// display devuelve la ruta tal como la ve el modelo.
func (w *Workspace) display(r *root, rel string) string {
	if r.only != "" {
		return r.shown
	}
	if w.multi() {
		if rel == "" {
			return r.name
		}
		return r.name + "/" + rel
	}
	if rel == "" {
		return "."
	}
	return rel
}

// clean valida una ruta recibida y la normaliza a forma relativa con "/".
// Devuelve "." para la raíz. La limpieza es léxica (como path.Clean): en
// "link/../x" el ".." anula "link" sin seguirlo. Los ".." que aparecen al
// expandir symlinks sí se aplican sobre la ruta real (ver resolve).
func clean(p string) (string, error) {
	if p == "" {
		p = "."
	}
	if len(p) > MaxPathChars {
		return "", errf(KindInvalid, "", "path is longer than %d characters", MaxPathChars)
	}
	if strings.ContainsRune(p, 0) {
		return "", errf(KindInvalid, "", "path contains a NUL byte")
	}
	if path.IsAbs(p) || filepath.IsAbs(p) || filepath.VolumeName(p) != "" || strings.HasPrefix(p, `\`) {
		return "", errf(KindOutsideRoot, p, "absolute paths are not allowed; use a path relative to the project root")
	}
	c := path.Clean(p)
	if c == ".." || strings.HasPrefix(c, "../") {
		return "", errf(KindOutsideRoot, p, "path escapes the project root")
	}
	if err := checkOSPath(c); err != nil {
		return "", err
	}
	return c, nil
}

// locate elige la raíz y devuelve la ruta relativa a ella ("." = raíz). Con
// varias raíces y ruta ".", devuelve root nil (la vista de todas las raíces).
func (w *Workspace) locate(p string) (*root, string, error) {
	c, err := clean(p)
	if err != nil {
		return nil, "", err
	}
	if c == AttachPrefix || strings.HasPrefix(c, AttachPrefix+"/") {
		return w.locateAttached(p, c)
	}
	if !w.multi() {
		return w.roots[0], c, nil
	}
	if c == "." {
		return nil, ".", nil
	}
	first, rest, _ := strings.Cut(c, "/")
	for _, r := range w.roots {
		if r.name == first {
			if rest == "" {
				rest = "."
			}
			return r, rest, nil
		}
	}
	return nil, "", errf(KindNotFound, p, "unknown root %q (roots: %s)", first, strings.Join(w.rootNames(), ", "))
}

func (w *Workspace) rootNames() []string {
	names := make([]string, len(w.roots))
	for i, r := range w.roots {
		names[i] = r.name
	}
	return names
}

func osPath(rel string) string {
	if rel == "" {
		return "."
	}
	return filepath.FromSlash(rel)
}

// resolve sigue la ruta componente a componente dentro de la raíz, como haría
// el sistema operativo, y devuelve la ruta real. Rechaza symlinks absolutos o
// que salgan de la raíz, cadenas de más de MaxSymlinkHop saltos y cualquier
// componente (pedido o real) que la lista de secretos excluya.
func (w *Workspace) resolve(r *root, rel string) (target, error) {
	shownRel := rel
	if rel == "." {
		shownRel = ""
	}
	shown := w.display(r, shownRel)
	if rel != "." && w.secret(r, rel) {
		return target{}, errf(KindSecret, shown, "excluded by the secrets list; ask the user to share the needed value instead")
	}
	pending := splitPath(rel)
	var resolved []string
	hops := 0
	for len(pending) > 0 {
		part := pending[0]
		pending = pending[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(resolved) == 0 {
				return target{}, errf(KindOutsideRoot, shown, "path escapes the project root")
			}
			resolved = resolved[:len(resolved)-1]
			continue
		}
		cand := path.Join(append(slices.Clone(resolved), part)...)
		info, err := r.r.Lstat(osPath(cand))
		if err != nil {
			return target{}, ioErr(shown, err)
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			// Un componente intermedio que no es carpeta da el mismo error en
			// todos los sistemas: Unix responde ENOTDIR y Windows "no existe"
			// (TASK-043).
			if len(pending) > 0 && !info.IsDir() {
				return target{}, errf(KindNotDir, w.display(r, cand), "is not a directory")
			}
			resolved = append(resolved, part)
			continue
		}
		hops++
		if hops > MaxSymlinkHop {
			return target{}, errf(KindSymlinkLoop, shown, "too many levels of symbolic links")
		}
		link, err := r.r.Readlink(osPath(cand))
		if err != nil {
			return target{}, ioErr(shown, err)
		}
		link = filepath.ToSlash(link)
		if path.IsAbs(link) || filepath.IsAbs(link) || filepath.VolumeName(link) != "" {
			return target{}, errf(KindOutsideRoot, shown, "symbolic link points outside the project root")
		}
		pending = append(splitPath(link), pending...)
	}
	// Con el nombre largo: en Windows, el corto de 8.3 nombraría el mismo
	// archivo sin que la lista de secretos lo reconociera (ADR-0052).
	real := longRel(r.abs, path.Join(resolved...))
	if r.only != "" && real != "" && real != r.only {
		return target{}, errf(KindOutsideRoot, shown, "now points to a file the user did not attach")
	}
	if real != "" && w.secret(r, real) {
		return target{}, errf(KindSecret, shown, "links to a file excluded by the secrets list")
	}
	info, err := r.r.Lstat(osPath(real))
	if err != nil {
		return target{}, ioErr(shown, err)
	}
	return target{root: r, rel: real, info: info}, nil
}

func splitPath(p string) []string {
	if p == "" || p == "." {
		return nil
	}
	return strings.Split(p, "/")
}

// ioErr traduce errores del sistema sin exponer rutas absolutas.
func ioErr(shown string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errf(KindNotFound, shown, "no such file or directory")
	case errors.Is(err, fs.ErrPermission):
		return errf(KindIO, shown, "permission denied")
	case strings.Contains(err.Error(), "path escapes from parent"):
		// Mensaje de os.Root: segunda capa de defensa.
		return errf(KindOutsideRoot, shown, "path escapes the project root")
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return errf(KindIO, shown, "%v", pe.Err)
	}
	return errf(KindIO, shown, "i/o error")
}

// open abre un archivo ya resuelto, siempre a través de os.Root.
func (t target) open() (*os.File, error) {
	return t.root.r.Open(osPath(t.rel))
}

// Dir resuelve una carpeta dentro de una raíz, con las mismas reglas que las
// herramientas de lectura (sin escapes, symlinks seguidos dentro de la raíz,
// secretos excluidos), y devuelve la ruta que ve el modelo y la ruta absoluta
// real. Sirve para fijar el directorio de trabajo de un proceso. Entre esta
// comprobación y el uso de la ruta, el árbol puede cambiar: quien ejecuta
// código del proyecto no obtiene de aquí un aislamiento, solo el destino
// autorizado.
func (w *Workspace) Dir(p string) (shown, abs string, err error) {
	r, rel, err := w.locate(p)
	if err != nil {
		return "", "", err
	}
	if r == nil {
		return "", "", errf(KindInvalid, ".", "is the list of roots; name one root")
	}
	t, err := w.resolve(r, rel)
	if err != nil {
		return "", "", err
	}
	shown = w.display(r, t.rel)
	if !t.info.IsDir() {
		return "", "", errf(KindNotDir, shown, "is not a directory")
	}
	return shown, filepath.Join(r.abs, osPath(t.rel)), nil
}
