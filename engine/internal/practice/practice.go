// Package practice tiene la carpeta de práctica del primer uso (TASK-061):
// unos archivos de ejemplo, en el idioma de la interfaz, sobre los que la
// persona prueba una tarea con un clic antes de usar sus propios archivos.
//
// Los archivos son inventados (ningún dato real). La tarea de ejemplo la
// escribe la extensión en su catálogo (firstrun_example_goal): debe nombrar
// el archivo de notas de cada idioma.
package practice

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"

	"github.com/diegobermudez03/agent-helper/engine/internal/i18n"
)

//go:embed files
var files embed.FS

// titles es el nombre del chat de práctica (y de su carpeta) por idioma.
var titles = map[string]string{
	"en":    "Practice",
	"es":    "Práctica",
	"pt_BR": "Prática",
	"fr":    "Entraînement",
}

// Lang es el idioma de los archivos: lang si es uno de i18n.Langs, si no el
// de respaldo (inglés).
func Lang(lang string) string {
	if i18n.Valid(lang) {
		return lang
	}
	return i18n.Langs[0]
}

// Title es el nombre del chat de práctica en el idioma lang.
func Title(lang string) string {
	return titles[Lang(lang)]
}

// Names son los archivos de la carpeta de práctica en el idioma lang, en
// orden alfabético.
func Names(lang string) []string {
	entries, err := fs.ReadDir(files, path.Join("files", Lang(lang)))
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

// Write copia los archivos del idioma lang en dir, que ya existe y está
// vacía. No pisa nada: un archivo que ya esté ahí es un error.
func Write(dir, lang string) error {
	names := Names(lang)
	if len(names) == 0 {
		return errors.New("practice: no files")
	}
	for _, name := range names {
		data, err := files.ReadFile(path.Join("files", Lang(lang), name))
		if err != nil {
			return err
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return fmt.Errorf("practice: %w", err)
		}
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("practice: %w", err)
		}
	}
	return nil
}
