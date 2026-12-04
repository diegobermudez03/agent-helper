//go:build !windows

package nodeenv

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Los guiones de bin/ se ejecutan de verdad, con el node simulado y el
// archivo .tar del sistema (macOS): node reenvía los argumentos tal cual,
// npx pasa por el node del entorno, y sin Node avisan y salen con 1.
func TestShimsRunWithTar(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the .tar archive is only downloaded on macOS")
	}
	h := newHarness(t)
	h.dir = filepath.Join(h.dir, "with space's")
	version := "26.3.0"
	b := nodeTarGz(t, version)
	h.dist.files["/v"+version+"/node-v"+version+"-darwin-arm64.tar.xz"] = b
	rel := &Release{Version: version, Files: map[string]string{"darwin-arm64.tar.xz": sum(b)}}
	h.dist.status = 500
	e := New(Config{Dir: h.dir, BaseURL: h.srv.URL, Release: rel, GOOS: "darwin", GOARCH: "arm64", Logf: t.Logf})
	e.Start(context.Background())
	e.Wait()
	npx := filepath.Join(e.PathDirs()[0], "npx")
	out, err := exec.Command(npx, "-y", "x").CombinedOutput()
	if code := exitCode(err); code != 1 || !strings.Contains(string(out), "HTTP 500") {
		t.Fatalf("npx without Node: code %d, %q", code, out)
	}

	h.dist.status = 0
	if err := e.Repair(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	if st := e.Status(); st.State != StateReady || st.Version != version {
		t.Fatalf("status = %+v", st)
	}
	out, err = exec.Command(filepath.Join(e.PathDirs()[0], "node"), "a b", "c").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "fakenode a b c" {
		t.Fatalf("node: %v %q", err, out)
	}
	out, err = exec.Command(npx, "-y", "@scope/pkg").CombinedOutput()
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(out)), "fakenode ") || !strings.HasSuffix(strings.TrimSpace(string(out)), "npx-cli.js -y @scope/pkg") {
		t.Fatalf("npx: %v %q", err, out)
	}
}

// nodeTarGz arma un .tar.gz con la forma de nodejs.org para macOS, con un
// enlace simbólico como los de bin/npm del archivo real.
func nodeTarGz(t *testing.T, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	top := "node-v" + version + "-darwin-arm64/"
	add := func(h *tar.Header, body string) {
		h.Name = top + h.Name
		h.Size = int64(len(body))
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	add(&tar.Header{Name: "bin/", Typeflag: tar.TypeDir, Mode: 0o755}, "")
	add(&tar.Header{Name: "bin/node", Mode: 0o755}, "#!/bin/sh\nif [ \"$1\" = -e ]; then printf '%s' '"+version+"'; exit 0; fi\necho fakenode \"$@\"\n")
	add(&tar.Header{Name: "lib/node_modules/npm/bin/npm-cli.js", Mode: 0o644}, "// npm")
	add(&tar.Header{Name: "lib/node_modules/npm/bin/npx-cli.js", Mode: 0o644}, "// npx")
	add(&tar.Header{Name: "bin/npx", Typeflag: tar.TypeSymlink, Linkname: "../lib/node_modules/npm/bin/npx-cli.js", Mode: 0o755}, "")
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func exitCode(err error) int {
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	if err != nil {
		return -1
	}
	return 0
}
