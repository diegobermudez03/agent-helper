package nodeenv

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/shim"
)

// fakeDist imita nodejs.org/dist: sirve un archivo por versión y cuenta las
// descargas.
type fakeDist struct {
	mu    sync.Mutex
	files map[string][]byte // "/v<versión>/<archivo>" → contenido
	hits  int
	// status, si no es 0, responde con ese código.
	status int
	// hang deja la respuesta a medias hasta que se cancele la petición.
	hang bool
}

func (d *fakeDist) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	d.hits++
	body, ok := d.files[r.URL.Path]
	status, hang := d.status, d.hang
	d.mu.Unlock()
	switch {
	case status != 0:
		w.WriteHeader(status)
	case !ok:
		http.NotFound(w, r)
	case hang:
		w.Header().Set("Content-Length", "1000000")
		w.Write(body[:10])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	default:
		w.Write(body)
	}
}

// nodeZip arma un .zip con la forma de nodejs.org para el sistema que corre
// la prueba: node (un guion que imprime version si lo consultan con -e), y
// los dos programas de npm.
func nodeZip(t *testing.T, version string) []byte {
	t.Helper()
	top := "node-v" + version + "-test/"
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name, body string, mode os.FileMode) {
		h := &zip.FileHeader{Name: top + filepath.ToSlash(name), Method: zip.Deflate}
		h.SetMode(mode)
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	rel := func(p string) string { r, _ := filepath.Rel("R", p); return r }
	add(rel(nodeExe("R")), "#!/bin/sh\nif [ \"$1\" = -e ]; then printf '%s' '"+version+"'; exit 0; fi\necho fakenode \"$@\"\n", 0o755)
	add(rel(npmCLI("R")), "// npm", 0o644)
	add(rel(npxCLI("R")), "// npx", 0o644)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// harness prepara un Env de Windows (zip, que se abre en Go en cualquier
// sistema) contra un nodejs.org simulado.
type harness struct {
	t    *testing.T
	dir  string
	dist *fakeDist
	srv  *httptest.Server
}

func newHarness(t *testing.T) *harness {
	h := &harness{t: t, dir: t.TempDir(), dist: &fakeDist{files: map[string][]byte{}}}
	h.srv = httptest.NewServer(h.dist)
	t.Cleanup(h.srv.Close)
	return h
}

// release publica la versión en el sitio simulado y devuelve su Release.
func (h *harness) release(version string) *Release {
	b := nodeZip(h.t, version)
	h.dist.mu.Lock()
	h.dist.files["/v"+version+"/node-v"+version+"-win-x64.zip"] = b
	h.dist.mu.Unlock()
	return &Release{Version: version, Files: map[string]string{"win-x64.zip": sum(b), "darwin-arm64.tar.xz": "unused"}}
}

func (h *harness) env(rel *Release) *Env {
	return New(Config{Dir: h.dir, BaseURL: h.srv.URL, Release: rel, GOOS: "windows", GOARCH: "amd64", Logf: h.t.Logf,
		Run: func(_ context.Context, name string, args, _ []string) ([]byte, error) {
			b, err := os.ReadFile(name)
			if err != nil {
				return nil, err
			}
			// El node simulado lleva su versión en el texto.
			i := strings.Index(string(b), "printf '%s' '")
			v := string(b)[i+len("printf '%s' '"):]
			return []byte(v[:strings.IndexByte(v, '\'')]), nil
		}})
}

func readShim(t *testing.T, e *Env, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(e.PathDirs()[0], shim.File(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPinnedRelease(t *testing.T) {
	r := Pinned()
	if !strings.HasPrefix(r.Version, "2") || len(r.Files) != 4 {
		t.Fatalf("release = %+v", r)
	}
	for _, p := range [][2]string{{"darwin", "arm64"}, {"darwin", "amd64"}, {"windows", "amd64"}, {"windows", "arm64"}} {
		s := archiveSuffix(p[0], p[1])
		if len(r.Files[s]) != 64 {
			t.Errorf("%s/%s: no sha256 for %q", p[0], p[1], s)
		}
	}
	if archiveSuffix("linux", "amd64") != "" || archiveSuffix("darwin", "386") != "" {
		t.Fatal("unsupported systems must have no archive")
	}
}

func TestUnavailable(t *testing.T) {
	for name, e := range map[string]*Env{
		"no dir":   New(Config{}),
		"linux":    New(Config{Dir: t.TempDir(), GOOS: "linux", GOARCH: "amd64"}),
		"nil":      nil,
		"no files": New(Config{Dir: t.TempDir(), GOOS: "darwin", GOARCH: "arm64", Release: &Release{Version: "1.0.0", Files: map[string]string{"win-x64.zip": "x"}}}),
	} {
		e.Start(context.Background())
		e.Wait()
		if st := e.Status(); st.State != StateUnavailable || st.Usable {
			t.Errorf("%s: status = %+v", name, st)
		}
		if e.PathDirs() != nil || e.Vars() != nil {
			t.Errorf("%s: dirs %v vars %v", name, e.PathDirs(), e.Vars())
		}
		if err := e.Repair(context.Background()); err == nil {
			t.Errorf("%s: repair: want error", name)
		}
	}
}

func TestPrepare(t *testing.T) {
	h := newHarness(t)
	e := h.env(h.release("26.1.0"))
	if st := e.Status(); st.State != StateMissing || st.Usable {
		t.Fatalf("before start: %+v", st)
	}
	if s := readShim(t, e, "npx"); !strings.Contains(s, "still being installed") {
		t.Fatalf("npx before start: %q", s)
	}
	e.Start(context.Background())
	e.Wait()
	st := e.Status()
	if st.State != StateReady || !st.Usable || st.Version != "26.1.0" || st.Error != "" {
		t.Fatalf("status = %+v", st)
	}
	root := filepath.Join(h.dir, "versions", e.key, "node")
	if s := readShim(t, e, "node"); !strings.Contains(s, nodeExe(root)) {
		t.Fatalf("node shim: %q", s)
	}
	if s := readShim(t, e, "npx"); !strings.Contains(s, nodeExe(root)) || !strings.Contains(s, npxCLI(root)) {
		t.Fatalf("npx shim: %q", s)
	}
	if _, err := os.Stat(filepath.Join(h.dir, "downloads")); !os.IsNotExist(err) {
		t.Fatalf("downloads left behind: %v", err)
	}
	// Ya listo: un arranque nuevo no descarga.
	h.dist.hits = 0
	e2 := h.env(h.release("26.1.0"))
	e2.Start(context.Background())
	e2.Wait()
	if st := e2.Status(); st.State != StateReady || h.dist.hits != 0 {
		t.Fatalf("second start: %+v, %d downloads", st, h.dist.hits)
	}
	vars := strings.Join(e.Vars(), "\n")
	for _, want := range []string{"npm_config_cache=" + filepath.Join(h.dir, "npm-cache"), "npm_config_prefix=" + filepath.Join(h.dir, "global"), "npm_config_yes=true"} {
		if !strings.Contains(vars, want) {
			t.Errorf("vars without %s: %s", want, vars)
		}
	}
	if d := e.PathDirs(); len(d) != 2 || d[0] != filepath.Join(h.dir, "bin") {
		t.Fatalf("path dirs = %v", d)
	}
}

func TestNetworkError(t *testing.T) {
	h := newHarness(t)
	rel := h.release("26.1.0")
	h.srv.Close() // nadie escucha
	e := h.env(rel)
	e.Start(context.Background())
	e.Wait()
	st := e.Status()
	if st.State != StateError || !st.Network || st.Usable || !strings.Contains(st.Error, "no internet connection") {
		t.Fatalf("status = %+v", st)
	}
	if s := readShim(t, e, "node"); !strings.Contains(s, "no internet connection") || !strings.Contains(s, "Repair") {
		t.Fatalf("node shim: %q", s)
	}
}

func TestHTTPErrorAndChecksum(t *testing.T) {
	h := newHarness(t)
	rel := h.release("26.1.0")
	h.dist.status = http.StatusNotFound
	e := h.env(rel)
	e.Start(context.Background())
	e.Wait()
	if st := e.Status(); st.State != StateError || st.Network || !strings.Contains(st.Error, "HTTP 404") {
		t.Fatalf("404: %+v", st)
	}

	h.dist.status = 0
	bad := *rel
	bad.Files = map[string]string{"win-x64.zip": strings.Repeat("0", 64)}
	e = h.env(&bad)
	e.Start(context.Background())
	e.Wait()
	if st := e.Status(); st.State != StateError || st.Network || !strings.Contains(st.Error, "checksum mismatch") {
		t.Fatalf("checksum: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(h.dir, "versions", e.key, "node")); !os.IsNotExist(err) {
		t.Fatalf("corrupted download was unpacked: %v", err)
	}
	// Reparar con el archivo bueno lo arregla.
	e = h.env(rel)
	if err := e.Repair(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	if st := e.Status(); st.State != StateReady {
		t.Fatalf("after repair: %+v", st)
	}
}

// Una versión nueva del motor trae otro Node: el anterior sigue en uso
// mientras se descarga el nuevo, y se borra en el arranque siguiente.
func TestNewVersionRebuilds(t *testing.T) {
	h := newHarness(t)
	old := h.env(h.release("26.1.0"))
	old.Start(context.Background())
	old.Wait()
	oldDir := filepath.Join(h.dir, "versions", old.key)

	h.dist.hang = true
	e := h.env(h.release("26.2.0"))
	if st := e.Status(); st.State != StateMissing || !st.Usable || st.Version != "26.1.0" {
		t.Fatalf("new version before start: %+v", st)
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.Start(ctx)
	waitFor(t, func() bool { return e.Status().Downloaded > 0 })
	st := e.Status()
	if st.State != StatePreparing || st.Phase != PhaseDownload || st.Total != 1000000 || !st.Usable {
		t.Fatalf("while downloading: %+v", st)
	}
	if s := readShim(t, e, "node"); !strings.Contains(s, nodeExe(filepath.Join(oldDir, "node"))) {
		t.Fatalf("node shim while preparing: %q", s)
	}
	// El motor se cierra a mitad de descarga.
	cancel()
	e.Wait()
	if st := e.Status(); st.State != StateError || !strings.Contains(st.Error, "interrupted") || !st.Usable {
		t.Fatalf("interrupted: %+v", st)
	}

	h.dist.hang = false
	e = h.env(h.release("26.2.0"))
	e.Start(context.Background())
	e.Wait()
	if st := e.Status(); st.State != StateReady || st.Version != "26.2.0" {
		t.Fatalf("new version: %+v", st)
	}
	h.env(h.release("26.2.0"))
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("old version not removed: %v", err)
	}
}

func TestZipRejectsUnsafePaths(t *testing.T) {
	for _, name := range []string{"../evil", "/abs/evil", "a/../../evil"} {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		w, _ := z.Create(name)
		w.Write([]byte("x"))
		z.Close()
		dir := t.TempDir()
		archive := filepath.Join(dir, "a.zip")
		os.WriteFile(archive, buf.Bytes(), 0o644)
		dest := filepath.Join(dir, "out")
		os.Mkdir(dest, 0o755)
		if err := extractZip(archive, dest); err == nil || !strings.Contains(err.Error(), "unsafe path") {
			t.Errorf("%q: err = %v", name, err)
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 500; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met")
}
