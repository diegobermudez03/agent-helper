//go:build unix

package workspace

import (
	"path/filepath"
	"syscall"
	"testing"
)

// Abrir un FIFO bloquearía la llamada; debe rechazarse antes de abrirlo.
func TestReadFileRejectsFIFO(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "pipe"})
	wantKind(t, err, KindNotRegular)
	out, err := w.SearchFiles(ctx, SearchArgs{Query: "x"})
	if err != nil || out.Text != "no matches\n[0 matches in 0 files; examined 0 files]\n" {
		t.Errorf("search_files con FIFO: %q, %v", out.Text, err)
	}
}
