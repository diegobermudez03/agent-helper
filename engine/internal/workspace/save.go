package workspace

import (
	"context"
	"errors"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Guardar contenido que llega de fuera (http_request {save_as}, TASK-059)
// en un archivo de la carpeta: es un cambio de archivo como apply_patch, con
// el mismo camino de escritura atómica y el mismo registro de deshacer
// (ADR-0028). La diferencia es que el contenido no se conoce al proponer:
// SavePlan fija el destino y la versión que tenía, y SaveData escribe lo que
// llegue si el archivo sigue igual.

// MaxSaveBytes es lo más que se guarda de una vez (el contenido va entero en
// memoria y en la copia de deshacer).
const MaxSaveBytes = 32 << 20

// SavePlan es un destino validado para guardar contenido. Es serializable:
// va dentro de la propuesta de la herramienta mientras espera aprobación.
type SavePlan struct {
	Root string `json:"root"`
	Path string `json:"path"` // como la ve el modelo
	Rel  string `json:"rel"`
	// Exists: el archivo ya existe y se reemplaza; BaseVersion es la versión
	// que tenía al proponer y Bytes su tamaño.
	Exists      bool   `json:"exists,omitempty"`
	BaseVersion string `json:"base_version,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"`
}

// PlanSave valida p como destino de un archivo a guardar. No escribe nada.
func (w *Workspace) PlanSave(ctx context.Context, p string) (*SavePlan, error) {
	r, rel, err := w.locate(p)
	if err != nil {
		return nil, err
	}
	if r == nil || rel == "." {
		return nil, errf(KindIsDir, p, "is a directory; save_as needs a file path")
	}
	t, exists, err := w.resolveForWrite(r, rel)
	if err != nil {
		return nil, err
	}
	shown := w.display(r, t.rel)
	sp := &SavePlan{Root: r.name, Path: shown, Rel: t.rel}
	if exists {
		old, err := w.readForPatch(t, shown)
		if err != nil {
			return nil, err
		}
		sp.Exists, sp.BaseVersion, sp.Bytes = true, Version(old), int64(len(old))
	}
	return sp, ctx.Err()
}

// SaveData escribe data en el destino de sp si sigue como cuando se propuso
// (KindStale o KindConflict si no) y guarda antes el registro de deshacer.
// Devuelve la versión nueva.
func (w *Workspace) SaveData(ctx context.Context, sp *SavePlan, data []byte) (string, error) {
	if len(data) > MaxSaveBytes {
		return "", errf(KindTooLarge, sp.Path, "the content takes %d bytes; the limit is %d", len(data), MaxSaveBytes)
	}
	p := &Proposal{Root: sp.Root, Path: sp.Path, Rel: sp.Rel, Create: !sp.Exists, BaseVersion: sp.BaseVersion,
		NewContent: data, NewVersion: Version(data)}
	if p.Create {
		p.BaseVersion = newFileVersion
	}
	v, err := w.ApplyPatch(ctx, p)
	if err != nil {
		return "", saveErr(err)
	}
	return v, nil
}

// SaveStatus dice, tras un corte, si se puede volver a guardar: solo si el
// destino sigue como al proponer. Si ya cambió (quizá lo escribió el intento
// cortado), decide el usuario.
func (w *Workspace) SaveStatus(_ context.Context, sp *SavePlan) (tools.EffectState, error) {
	r := w.rootByName(sp.Root)
	if r == nil {
		return tools.EffectUnknown, nil
	}
	t, err := w.resolve(r, sp.Rel)
	switch {
	case err != nil && isNotFound(err):
		if sp.Exists {
			return tools.EffectUnknown, nil
		}
		return tools.EffectNotApplied, nil
	case err != nil:
		return tools.EffectUnknown, nil
	case !sp.Exists:
		return tools.EffectUnknown, nil
	}
	old, err := w.readForPatch(t, sp.Path)
	if err != nil || Version(old) != sp.BaseVersion {
		return tools.EffectUnknown, nil
	}
	return tools.EffectNotApplied, nil
}

// saveErr cambia los consejos de apply_patch de los errores por los de
// guardar.
func saveErr(err error) error {
	var e *Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Kind {
	case KindStale, KindConflict:
		c := *e
		c.Message = "the file changed after the request was proposed; nothing was saved. Request it again"
		return &c
	}
	return err
}
