package run

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Carpeta de cada chat (TASK-068, ADR-0043): un chat nuevo trabaja en
// "<carpeta personal>/Agent Helper/<nombre del chat>", que el motor crea al
// empezar su primera tarea. La IA no ve el resto de la carpeta personal salvo
// que el usuario le dé otra carpeta o adjunte archivos.

// ChatsFolder es el nombre de la carpeta, dentro de la personal, donde viven
// las carpetas de los chats.
const ChatsFolder = "Agent Helper"

// maxFolderName es el largo máximo, en bytes, del nombre de la carpeta de un
// chat (sin el número que la distingue de otra igual).
const maxFolderName = 60

// ChatWorkdir es la ruta absoluta de la carpeta de trabajo del chat. Si el
// chat aún no tiene, crea la suya (ChatFolder) y la guarda en el chat.
func (r *Runner) ChatWorkdir(ctx context.Context, c store.Chat) (string, error) {
	home, err := r.home()
	if dir := ResolveWorkdir(c, home); dir != "" {
		return dir, nil
	}
	if err != nil {
		return "", err
	}
	dir, err := ChatFolder(home, c.Title)
	if err != nil {
		return "", err
	}
	ok, err := r.cfg.Store.ClaimChatWorkdir(ctx, c.ID, dir)
	if err != nil {
		return "", err
	}
	if ok {
		return dir, nil
	}
	// Otra tarea del mismo chat la fijó antes: se usa esa.
	os.Remove(dir)
	again, err := r.cfg.Store.GetChat(ctx, c.ID)
	if err != nil {
		return "", err
	}
	if dir := ResolveWorkdir(again, home); dir != "" {
		return dir, nil
	}
	return "", fmt.Errorf("run: chat %s has no folder", c.ID)
}

func (r *Runner) home() (string, error) {
	if r.cfg.Home != "" {
		return r.cfg.Home, nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("run: the home folder is unknown: %w", err)
	}
	return home, nil
}

// ResolveWorkdir es la carpeta de trabajo del chat sin crear nada: la
// personal (home) para store.WorkdirHome, la guardada, o "" si el chat aún no
// tiene.
func ResolveWorkdir(c store.Chat, home string) string {
	switch c.Workdir {
	case "":
		return ""
	case store.WorkdirHome:
		return home
	default:
		return c.Workdir
	}
}

// ChatFolder crea la carpeta de un chat llamado title dentro de
// home/ChatsFolder y devuelve su ruta absoluta. Si ya hay una con ese nombre,
// usa "<nombre> 2", "<nombre> 3"…: nunca reutiliza una carpeta existente.
func ChatFolder(home, title string) (string, error) {
	if home == "" {
		return "", errors.New("run: the home folder is unknown")
	}
	base := filepath.Join(home, ChatsFolder)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", fmt.Errorf("run: create %s: %w", ChatsFolder, err)
	}
	name := FolderName(title)
	for i := 1; i <= 1000; i++ {
		try := name
		if i > 1 {
			try = fmt.Sprintf("%s %d", name, i)
		}
		dir := filepath.Join(base, try)
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("run: create the chat folder: %w", err)
		}
	}
	return "", fmt.Errorf("run: too many folders named %q in %s", name, ChatsFolder)
}

// FolderName convierte el nombre de un chat en un nombre de carpeta válido en
// macOS y Windows: sin separadores ni caracteres prohibidos, sin espacios ni
// puntos al principio o al final, de maxFolderName bytes como mucho y nunca
// un nombre reservado de Windows. Si no queda nada, "Chat".
func FolderName(title string) string {
	var b strings.Builder
	for _, r := range title {
		switch {
		case r < 0x20 || r == 0x7f || r == utf8.RuneError:
			b.WriteRune(' ')
		case strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteRune('-')
		default:
			b.WriteRune(r)
		}
	}
	name := strings.Join(strings.Fields(b.String()), " ")
	if len(name) > maxFolderName {
		cut := maxFolderName
		for cut > 0 && !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = name[:cut]
	}
	name = strings.Trim(name, " .-")
	if name == "" {
		return "Chat"
	}
	stem, _, _ := strings.Cut(name, ".")
	switch strings.ToUpper(strings.TrimSpace(stem)) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		name = "Chat " + name
	}
	return name
}
