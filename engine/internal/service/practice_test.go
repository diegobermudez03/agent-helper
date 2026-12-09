package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/practice"
)

// TASK-061: chats.practice crea un chat con su carpeta propia ya llena con
// los archivos de ejemplo del idioma; otra vez, otro chat y otra carpeta.
// Su nombre no lo cambia la primera respuesta de la IA.
func TestPracticeChat(t *testing.T) {
	h := newHarness(t, 0)
	home, _ := filepath.EvalSymlinks(h.home)

	var c api.ChatDetail
	h.must(api.MethodChatsPractice, api.PracticeParams{Provider: "script:final", Language: "es"}, &c)
	want := filepath.Join(home, "Agent Helper", "Práctica")
	if c.Title != "Práctica" || c.TitleSource != "user" || c.Workdir != want || !c.WorkdirOwn {
		t.Fatalf("chat = %+v", c)
	}
	for _, name := range practice.Names("es") {
		if info, err := os.Stat(filepath.Join(want, name)); err != nil || info.Size() == 0 {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if names := practice.Names("es"); len(names) != 2 {
		t.Fatalf("names = %v", names)
	}
	var kind api.FolderKindResult
	h.must(api.MethodChatsFolderKind, api.ChatParams{ChatID: c.ID}, &kind)
	if kind.Kind != api.FolderDocuments {
		t.Fatalf("kind = %q", kind.Kind)
	}
	r := h.startRun(c.ID, "Resume las notas")
	if r.Workdir != want {
		t.Fatalf("run workdir %q", r.Workdir)
	}
	h.waitState(r.ID, api.RunCompleted)

	var again api.ChatDetail
	h.must(api.MethodChatsPractice, api.PracticeParams{Provider: "script:final", Language: "xx"}, &again)
	if again.ID == c.ID || again.Title != "Practice" || again.Workdir != filepath.Join(home, "Agent Helper", "Practice") {
		t.Fatalf("second = %+v", again)
	}
	if _, err := os.Stat(filepath.Join(again.Workdir, "meeting-notes.txt")); err != nil {
		t.Fatal(err)
	}
	var fr api.ChatDetail
	h.must(api.MethodChatsPractice, api.PracticeParams{Provider: "script:final", Language: "fr"}, &fr)
	var fr2 api.ChatDetail
	h.must(api.MethodChatsPractice, api.PracticeParams{Provider: "script:final", Language: "fr"}, &fr2)
	if fr2.Title != "Entraînement 2" || filepath.Base(fr2.Workdir) != "Entraînement 2" {
		t.Fatalf("fr2 = %+v", fr2)
	}
	if err := h.call(api.MethodChatsPractice, api.PracticeParams{Provider: "nope", Language: "es"}, nil); err == nil {
		t.Fatal("unknown provider accepted")
	}
}

// Cada idioma de la interfaz tiene sus archivos y su nombre.
func TestPracticeLanguages(t *testing.T) {
	for _, lang := range []string{"en", "es", "pt_BR", "fr"} {
		if practice.Title(lang) == "" || len(practice.Names(lang)) != 2 {
			t.Errorf("%s: title %q, files %v", lang, practice.Title(lang), practice.Names(lang))
		}
	}
}

func TestFolderKind(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"empty":       {nil, api.FolderEmpty},
		"only hidden": {map[string]string{".DS_Store": "x"}, api.FolderEmpty},
		"documents":   {map[string]string{"informe.docx": "x", "notas.txt": "x", "fotos/a.jpg": "x"}, api.FolderDocuments},
		"go module":   {map[string]string{"go.mod": "module x", "README.md": "x"}, api.FolderCode},
		"git repo":    {map[string]string{".git/HEAD": "ref", "notas.txt": "x"}, api.FolderCode},
		"scripts":     {map[string]string{"src/a.py": "x", "src/b.py": "x", "leeme.txt": "x"}, api.FolderCode},
		// node_modules no cuenta: es ruido, no el contenido de la carpeta.
		"deps ignored": {map[string]string{"node_modules/x/index.js": "x", "node_modules/x/y.js": "x", "carta.docx": "x"}, api.FolderDocuments},
		// Un package.json en una subcarpeta no hace de toda la carpeta un
		// proyecto.
		"nested marker": {map[string]string{"descargas/package.json": "{}", "a.pdf": "x", "b.pdf": "x"}, api.FolderDocuments},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for p, content := range tc.files {
				writeFile(t, filepath.Join(dir, p), content)
			}
			if got := kindOf(dir); got != tc.want {
				t.Fatalf("kindOf = %q, want %q", got, tc.want)
			}
		})
	}
}

// Un chat sin carpeta todavía (la crea su primera tarea) está vacío; uno en
// la carpeta personal es de documentos sin recorrerla.
func TestFolderKindOfChats(t *testing.T) {
	h := newHarness(t, 0)
	var made api.ChatDetail
	h.must(api.MethodChatsCreate, api.CreateChatParams{Title: "Notas", Provider: "script:final"}, &made)
	var kind api.FolderKindResult
	h.must(api.MethodChatsFolderKind, api.ChatParams{ChatID: made.ID}, &kind)
	if kind.Kind != api.FolderEmpty {
		t.Fatalf("new chat kind = %q", kind.Kind)
	}
	writeFile(t, filepath.Join(h.home, "main.go"), "package main")
	home := h.home
	var c api.ChatDetail
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: made.ID, Workdir: &home}, &c)
	h.must(api.MethodChatsFolderKind, api.ChatParams{ChatID: made.ID}, &kind)
	if !c.WorkdirIsHome || kind.Kind != api.FolderDocuments {
		t.Fatalf("home chat = %+v, kind %q", c, kind.Kind)
	}
	if err := h.call(api.MethodChatsFolderKind, api.ChatParams{ChatID: "chat_nope"}, nil); err == nil {
		t.Fatal("unknown chat accepted")
	}
}
