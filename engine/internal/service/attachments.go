package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// Archivos adjuntos desde el panel (TASK-037, ADR-0033). El panel abre el
// diálogo de archivos (host.pick_files), comprueba lo elegido con
// chats.check_files y manda las rutas con runs.start. El motor autoriza
// cada archivo de fuera de la carpeta del chat (solo ese archivo, para las
// tareas del chat) y añade al mensaje una lista con la ruta con que la IA lo
// ve, su tipo y su tamaño.

// MaxAttachmentsPerMessage es el tope de archivos adjuntos a un mensaje.
const MaxAttachmentsPerMessage = 10

// attachHeader abre la lista de adjuntos que el motor añade al mensaje. Cada
// línea siguiente es `- "<ruta>" (<detalle>)`, con la ruta entre comillas de
// Go para poder separarla al mostrar el mensaje (attachmentsOf).
const attachHeader = "Attached files (chosen by the user; read them with read_files):"

// attachEnvPrefix: run_command recibe la ruta real de cada adjunto de fuera
// de la carpeta en la variable ATTACHED_<id>.
const attachEnvPrefix = "ATTACHED_"

func attachEnv(id int64) string { return attachEnvPrefix + strconv.FormatInt(id, 10) }

// chatDir es la carpeta en la que trabajan las tareas del chat ("" si aún
// no tiene: todo archivo queda fuera).
func (s *Service) chatDir(c store.Chat) string {
	return run.ResolveWorkdir(c, s.cfg.Home)
}

// fileKind describe el tipo de archivo, en inglés (lo lee la IA).
func fileKind(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		return "PDF"
	case ".docx":
		return "Word document"
	case ".doc":
		return "old Word document"
	case ".xlsx", ".xlsm":
		return "Excel workbook"
	case ".xls":
		return "old Excel workbook"
	case ".pptx":
		return "PowerPoint presentation"
	case ".csv":
		return "CSV file"
	case ".txt", ".md":
		return "text file"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".heic":
		return "image"
	}
	return "file"
}

func humanSize(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d bytes", n)
	case n < 1<<20:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	case n < 1<<30:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}

func (s *Service) checkFiles(ctx context.Context, p api.CheckFilesParams) (api.CheckFilesResult, error) {
	if len(p.Paths) > MaxAttachmentsPerMessage {
		return api.CheckFilesResult{}, invalid("at most %d files per message", MaxAttachmentsPerMessage)
	}
	var c store.Chat
	existing := []store.Attachment{}
	if p.ChatID != "" {
		var err error
		if c, err = s.cfg.Store.GetChat(ctx, p.ChatID); err != nil {
			return api.CheckFilesResult{}, err
		}
		if existing, err = s.cfg.Store.ListAttachments(ctx, c.ID); err != nil {
			return api.CheckFilesResult{}, err
		}
	}
	out := api.CheckFilesResult{Files: []api.FileCheck{}}
	for _, path := range p.Paths {
		fc := api.FileCheck{Path: path, Name: filepath.Base(path)}
		ck, err := workspace.CheckAttachment(path, s.chatDir(c), s.cfg.Home)
		if err != nil {
			fc.Error = err.Error()
			var ae *workspace.AttachError
			if errors.As(err, &ae) {
				fc.ErrorCode, fc.ErrorParams = ae.Code, map[string]string{"name": ae.Name}
			}
			out.Files = append(out.Files, fc)
			continue
		}
		fc.Size, fc.Kind, fc.InFolder = ck.Size, fileKind(ck.Path), ck.InProject
		if ck.InProject {
			fc.Shown = ck.Rel
		} else {
			fc.Shown = workspace.AttachedPath(filepath.Base(ck.Path))
			for _, a := range existing {
				if a.Path == ck.Path {
					fc.Shown = workspace.AttachedPath(a.Name)
				}
			}
		}
		out.Files = append(out.Files, fc)
	}
	return out, nil
}

// attachFiles comprueba y autoriza los archivos de un mensaje y devuelve la
// lista que se añade al mensaje para la IA. undo quita los adjuntos que esta
// llamada creó (si después no se puede empezar la tarea).
func (s *Service) attachFiles(ctx context.Context, ch store.Chat, paths []string) (block string, undo func(), err error) {
	undo = func() {}
	if len(paths) == 0 {
		return "", undo, nil
	}
	if len(paths) > MaxAttachmentsPerMessage {
		return "", undo, invalid("at most %d files per message", MaxAttachmentsPerMessage)
	}
	checks := make([]workspace.AttachmentCheck, 0, len(paths))
	for _, p := range paths {
		c, err := workspace.CheckAttachment(p, s.chatDir(ch), s.cfg.Home)
		if err != nil {
			var ae *workspace.AttachError
			if errors.As(err, &ae) {
				return "", undo, invalidFor("attach_"+ae.Code, map[string]any{"name": ae.Name}, "%v", err)
			}
			return "", undo, invalid("%v", err)
		}
		checks = append(checks, c)
	}
	before, err := s.cfg.Store.ListAttachments(ctx, ch.ID)
	if err != nil {
		return "", undo, err
	}
	known := map[int64]bool{}
	for _, a := range before {
		known[a.ID] = true
	}
	var created []int64
	undo = func() {
		for _, id := range created {
			s.cfg.Store.RemoveAttachment(context.Background(), ch.ID, id)
		}
	}
	var b strings.Builder
	b.WriteString(attachHeader)
	seen := map[string]bool{}
	for _, c := range checks {
		if seen[c.Path] {
			continue
		}
		seen[c.Path] = true
		detail := fileKind(c.Path) + ", " + humanSize(c.Size)
		shown := c.Rel
		if !c.InProject {
			a, err := s.cfg.Store.AddAttachment(ctx, ch.ID, c.Path)
			if err != nil {
				undo()
				if errors.Is(err, store.ErrTooManyAttachments) {
					return "", func() {}, invalid("the chat already has %d attached files; remove some in the panel", store.MaxAttachments)
				}
				return "", func() {}, err
			}
			if !known[a.ID] {
				created = append(created, a.ID)
			}
			shown = workspace.AttachedPath(a.Name)
			detail += fmt.Sprintf(`, outside the working folder: only this file is shared. In run_command its full path is in "%s"`, command.EnvRef(attachEnv(a.ID)))
		}
		fmt.Fprintf(&b, "\n- %q (%s)", shown, detail)
	}
	return b.String(), undo, nil
}

// attachmentsOf separa del objetivo guardado la lista de adjuntos que añadió
// el motor. Si el final del objetivo no tiene la forma exacta de esa lista,
// lo devuelve sin cambios.
func attachmentsOf(goal string) (string, []string) {
	i := strings.LastIndex(goal, "\n\n"+attachHeader+"\n")
	if i < 0 {
		return goal, nil
	}
	var shown []string
	for _, line := range strings.Split(goal[i+len(attachHeader)+3:], "\n") {
		rest, ok := strings.CutPrefix(line, "- ")
		if !ok {
			return goal, nil
		}
		q, err := strconv.QuotedPrefix(rest)
		if err != nil {
			return goal, nil
		}
		p, _ := strconv.Unquote(q)
		shown = append(shown, p)
	}
	return goal[:i], shown
}

func (s *Service) attachments(ctx context.Context, p api.ChatParams) (api.AttachmentsResult, error) {
	if _, err := s.cfg.Store.GetChat(ctx, p.ChatID); err != nil {
		return api.AttachmentsResult{}, err
	}
	list, err := s.cfg.Store.ListAttachments(ctx, p.ChatID)
	if err != nil {
		return api.AttachmentsResult{}, err
	}
	out := api.AttachmentsResult{Attachments: make([]api.Attachment, 0, len(list))}
	for _, a := range list {
		it := api.Attachment{ID: a.ID, Name: a.Name, Shown: workspace.AttachedPath(a.Name), Path: a.Path, CreatedAt: a.CreatedAt.UnixMilli()}
		if info, err := os.Lstat(a.Path); err == nil && info.Mode().IsRegular() {
			it.Size = info.Size()
		} else {
			it.Missing = true
		}
		out.Attachments = append(out.Attachments, it)
	}
	return out, nil
}

func (s *Service) detach(ctx context.Context, p api.DetachParams) (api.AttachmentsResult, error) {
	if err := s.cfg.Store.RemoveAttachment(ctx, p.ChatID, p.AttachmentID); err != nil {
		return api.AttachmentsResult{}, err
	}
	s.cfg.Logf("chat %s: an attached file was removed", p.ChatID)
	return s.attachments(ctx, api.ChatParams{ChatID: p.ChatID})
}

// attachedFor devuelve los adjuntos del chat para abrir su entorno.
func attachedFor(st *store.Store) func(context.Context, string) ([]store.Attachment, error) {
	if st == nil {
		return nil
	}
	return st.ListAttachments
}
