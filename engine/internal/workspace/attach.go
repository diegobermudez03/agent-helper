package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Adjuntos (ADR-0033): un archivo que el usuario elige en el panel y que está
// fuera de la carpeta del proyecto se autoriza solo a él, no a su carpeta. La
// IA lo ve como "@attached/<nombre>". Cada adjunto es una raíz de un solo
// archivo: un os.Root abierto en su carpeta, pero resolve rechaza cualquier
// ruta real que no sea ese nombre (también un symlink que lo reemplace y
// apunte a un vecino). Se lee como cualquier archivo y se cambia con
// apply_patch, con aprobación según el modo de permisos; no se borra ni se
// mueve con delete_path o move_path.

// AttachPrefix es el primer componente de las rutas de los adjuntos. Una
// carpeta del proyecto con ese nombre queda tapada para las herramientas.
const AttachPrefix = "@attached"

// Límites de los adjuntos.
const (
	MaxAttachNameBytes = 200 // nombre que ve la IA
)

// Attached es un adjunto autorizado: Name es como lo ve la IA (sin el
// prefijo) y Path, la ruta absoluta real del archivo.
type Attached struct {
	Name string
	Path string
}

// AttachedPath devuelve la ruta con la que la IA ve el adjunto name.
func AttachedPath(name string) string { return AttachPrefix + "/" + name }

// attachRootName es el nombre interno de la raíz de un adjunto: no puede
// chocar con el de una raíz normal porque lleva "/".
func attachRootName(name string) string { return AttachPrefix + "/" + name }

// openAttached abre la carpeta de cada adjunto. Si no se puede (se borró o se
// desmontó), el adjunto queda sin raíz y su ruta responde not_found: una
// carpeta perdida no impide abrir el proyecto. Un nombre no válido o repetido
// (no debería llegar: CheckAttachment y la base lo impiden) se omite por la
// misma razón.
func (w *Workspace) openAttached(list []Attached) error {
	for _, a := range list {
		if !validAttachName(a.Name) || w.attachedByName(a.Name) != nil {
			continue
		}
		rt := &root{name: attachRootName(a.Name), only: filepath.Base(a.Path), shown: AttachedPath(a.Name)}
		if dir := filepath.Dir(a.Path); filepath.IsAbs(a.Path) {
			if r, err := os.OpenRoot(dir); err == nil {
				rt.r, rt.abs = r, dir
			}
		}
		w.attached = append(w.attached, rt)
	}
	return nil
}

func (w *Workspace) attachedByName(name string) *root {
	for _, r := range w.attached {
		if r.name == attachRootName(name) {
			return r
		}
	}
	return nil
}

// rootByName busca una raíz normal o la de un adjunto (registros de deshacer).
func (w *Workspace) rootByName(name string) *root {
	for _, r := range w.roots {
		if r.name == name {
			return r
		}
	}
	for _, r := range w.attached {
		if r.name == name && r.r != nil {
			return r
		}
	}
	return nil
}

// locateAttached resuelve una ruta que empieza por AttachPrefix. c ya está
// limpia.
func (w *Workspace) locateAttached(p, c string) (*root, string, error) {
	name, rest, _ := strings.Cut(strings.TrimPrefix(c, AttachPrefix+"/"), "/")
	if c == AttachPrefix || name == "" {
		return nil, "", errf(KindInvalid, p, "name one attached file: %s", w.attachedList())
	}
	r := w.attachedByName(name)
	switch {
	case r == nil:
		return nil, "", errf(KindNotFound, p, "is not an attached file (attached: %s)", w.attachedList())
	case rest != "":
		return nil, "", errf(KindNotDir, AttachedPath(name), "is a file, not a folder")
	case r.r == nil:
		return nil, "", errf(KindNotFound, AttachedPath(name), "the attached file's folder is no longer available")
	}
	return r, r.only, nil
}

func (w *Workspace) attachedList() string {
	if len(w.attached) == 0 {
		return "none"
	}
	names := make([]string, len(w.attached))
	for i, r := range w.attached {
		names[i] = r.shown
	}
	return strings.Join(names, ", ")
}

// errAttachedOp rechaza borrar o mover un adjunto.
func errAttachedOp(r *root) error {
	return errf(KindInvalid, r.shown, "is a file the user attached from outside the project: it can be read and changed with apply_patch, but not deleted or moved")
}

func validAttachName(s string) bool {
	if s == "" || len(s) > MaxAttachNameBytes || s == "." || s == ".." || strings.ContainsAny(s, `/\`) {
		return false
	}
	for _, c := range s {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

// AttachmentCheck es el resultado de CheckAttachment.
type AttachmentCheck struct {
	// Path es la ruta absoluta real del archivo (carpetas resueltas).
	Path string
	// InProject: el archivo está dentro de la carpeta del proyecto y Rel es
	// su ruta relativa (con "/"), como la ve la IA. Entonces no hace falta
	// autorizar nada.
	InProject bool
	Rel       string
	Size      int64
}

// AttachError es un adjunto rechazado. Message va en inglés (registros); el
// panel lo muestra en el idioma de la persona por Code, con Name (el nombre
// del archivo) como parámetro (ADR-0048).
type AttachError struct {
	Code    string
	Name    string
	Message string
}

func (e *AttachError) Error() string { return e.Message }

func attachErr(code, name, format string, args ...any) error {
	return &AttachError{Code: code, Name: name, Message: fmt.Sprintf(format, args...)}
}

// CheckAttachment decide si el archivo p (absoluto, elegido por el usuario)
// se puede adjuntar a un proyecto con raíz projectRoot, dada la carpeta
// personal home (vacía = sin reglas de la personal). Rechaza lo que no es un
// archivo normal, los enlaces simbólicos (el último componente; las carpetas
// se resuelven), los secretos de la lista y las zonas sensibles de la
// personal (~/.ssh, ~/Library…), salvo las carpetas de iCloud Drive y de
// otros servicios en la nube dentro de ~/Library.
func CheckAttachment(p, projectRoot, home string) (AttachmentCheck, error) {
	if p == "" || !filepath.IsAbs(p) || strings.ContainsAny(p, "\x00\n\r") || len(p) > 4096 {
		return AttachmentCheck{}, attachErr("bad_path", "", "the file path is not valid")
	}
	p = filepath.Clean(p)
	base := filepath.Base(p)
	dir, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return AttachmentCheck{}, attachErr("no_folder", base, "the folder of %s cannot be found", base)
	}
	full := filepath.Join(dir, base)
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return AttachmentCheck{}, attachErr("gone", base, "%s no longer exists", base)
	case err != nil:
		return AttachmentCheck{}, attachErr("unreadable", base, "%s cannot be read", base)
	case info.Mode()&fs.ModeSymlink != 0:
		return AttachmentCheck{}, attachErr("symlink", base, "%s is a shortcut (link); attach the original file", base)
	case info.IsDir():
		return AttachmentCheck{}, attachErr("is_dir", base, "%s is a folder; attach files", base)
	case !info.Mode().IsRegular():
		return AttachmentCheck{}, attachErr("not_regular", base, "%s is not a regular file", base)
	}
	if secretPath(full, home) {
		return AttachmentCheck{}, attachErr("private", base, "%s holds keys, passwords or private app data and cannot be attached", base)
	}
	out := AttachmentCheck{Path: full, Size: info.Size()}
	if projectRoot != "" {
		rootReal := realPath(projectRoot)
		if rel, err := filepath.Rel(rootReal, full); err == nil && rel != "." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".." {
			out.InProject, out.Rel = true, filepath.ToSlash(rel)
		}
	}
	if !out.InProject && !validAttachName(base) {
		return AttachmentCheck{}, attachErr("bad_name", base, "the name of %s is too long or has characters that cannot be used", base)
	}
	return out, nil
}

// cloudInLibrary son las carpetas de ~/Library donde macOS guarda archivos
// del usuario sincronizados (iCloud Drive, Google Drive, OneDrive, Dropbox):
// el diálogo de archivos las muestra como carpetas normales.
var cloudInLibrary = []string{"Library/Mobile Documents", "Library/CloudStorage"}

// secretPath aplica a una ruta absoluta la lista de secretos (en cada
// componente) y, dentro de la personal, sus zonas sensibles.
func secretPath(full, home string) bool {
	defaults, _ := NewDenylist(DefaultSecretPatterns)
	vol := filepath.VolumeName(full)
	if defaults.Match(filepath.ToSlash(strings.TrimPrefix(full, vol))) {
		return true
	}
	if home == "" {
		return false
	}
	home = realPath(home)
	rel, err := filepath.Rel(home, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	rel = filepath.ToSlash(rel)
	for _, c := range cloudInLibrary {
		if strings.HasPrefix(strings.ToLower(rel), strings.ToLower(c)+"/") {
			return false
		}
	}
	homeRules, _ := NewDenylist(HomeSecretPatterns)
	return homeRules.Match(rel)
}
