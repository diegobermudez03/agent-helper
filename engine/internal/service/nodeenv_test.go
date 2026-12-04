//go:build !windows

package service

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/nodeenv"
	"github.com/diegobermudez03/agent-helper/engine/internal/pyenv"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// fakeNodeDist sirve un Node simulado (.zip con la forma de nodejs.org para
// macOS; se pide como el de Windows, que se abre en Go) cuyo node responde
// "bundled-node". offline responde 503 como un proxy sin salida.
type fakeNodeDist struct {
	zip     []byte
	offline atomic.Bool
}

func newFakeNodeDist(t *testing.T) (*fakeNodeDist, *httptest.Server, *nodeenv.Release) {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name, body string, mode uint32) {
		h := &zip.FileHeader{Name: "node-v26.0.0-test/" + name, Method: zip.Deflate}
		h.SetMode(0o644)
		if mode != 0 {
			h.SetMode(0o755)
		}
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	add("bin/node", "#!/bin/sh\nif [ \"$1\" = -e ]; then printf 26.0.0; exit 0; fi\necho bundled-node \"$@\"\n", 1)
	add("lib/node_modules/npm/bin/npm-cli.js", "", 0)
	add("lib/node_modules/npm/bin/npx-cli.js", "", 0)
	z.Close()
	d := &fakeNodeDist{zip: buf.Bytes()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d.offline.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write(d.zip)
	}))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(d.zip)
	return d, srv, &nodeenv.Release{Version: "26.0.0", Files: map[string]string{"win-x64.zip": hex.EncodeToString(sum[:])}}
}

func (h *harness) nodeStatus() api.NodeEnv {
	h.t.Helper()
	var st api.EnvStatus
	h.must(api.MethodEnvStatus, struct{}{}, &st)
	return st.Node
}

func (h *harness) waitNode(want string) api.NodeEnv {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		st := h.nodeStatus()
		if st.State == want {
			return st
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("node env state %q, want %q: %+v", st.State, want, st)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TASK-047: el motor prepara el Node incluido después del Python; si falla,
// el estado, el informe y node lo dicen, y env.repair {component: node} lo
// arregla. run_command ve node, npm y npx del entorno primero en el PATH,
// con la caché de npm en la carpeta del motor, y los servidores MCP también.
func TestBundledNodeOverAPI(t *testing.T) {
	var kit *fakeKit
	dist, srv, rel := newFakeNodeDist(t)
	dist.offline.Store(true)
	h := newHarnessWith(t, 0, func(c *Config) {
		kit = newFakeKit(t, c.DataDir)
		c.PyEnv = pyenv.New(pyenv.Config{UV: kit.uv, Dir: filepath.Join(c.DataDir, "pyenv"), Run: kit.run, Logf: t.Logf})
		c.NodeEnv = nodeenv.New(nodeenv.Config{Dir: filepath.Join(c.DataDir, "nodeenv"), BaseURL: srv.URL, Release: rel,
			GOOS: "windows", GOARCH: "amd64", Logf: t.Logf})
	})
	st := h.waitNode("error")
	if !strings.Contains(st.Error, "HTTP 503") || st.Usable {
		t.Fatalf("offline status = %+v", st)
	}
	if py := h.envStatus(); py.State != "ready" {
		t.Fatalf("python must be ready before node starts: %+v", py)
	}
	var rep api.SupportReport
	h.must(api.MethodSupportReport, struct{}{}, &rep)
	if rep.Node.State != "error" || !strings.Contains(rep.Node.Error, "HTTP 503") {
		t.Fatalf("support report node = %+v", rep.Node)
	}

	writeFile(t, filepath.Join(h.base, "scripts", "node.json"), `[
		{"type":"tool_calls","calls":[{"tool":"run_command","args":{"command":"node -v > node.txt 2>&1; npx -y @scope/server >> node.txt 2>&1; echo \"cache=$npm_config_cache\" >> node.txt; python3 -V >> node.txt"}}]},
		{"type":"final","text":"Listo."}
	]`)
	p, c := h.chat("script:node")
	mode := api.PermissionNoAsk
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, PermissionMode: &mode}, nil)
	h.waitState(h.startRun(c.ID, "sin node").ID, api.RunCompleted)
	out := readText(t, filepath.Join(h.project, "node.txt"))
	if !strings.Contains(out, "agent-helper: the bundled Node.js is not available: failed while downloading Node.js (HTTP 503)") {
		t.Fatalf("node offline:\n%s", out)
	}

	if err := h.call(api.MethodEnvRepair, api.EnvRepairRequest{Component: "ruby"}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("repair unknown component: %v", err)
	}
	dist.offline.Store(false)
	var rs api.EnvStatus
	h.must(api.MethodEnvRepair, api.EnvRepairRequest{Component: api.EnvNode}, &rs)
	if rs.Node.State != "preparing" && rs.Node.State != "ready" {
		t.Fatalf("repair = %+v", rs.Node)
	}
	if st := h.waitNode("ready"); !st.Usable || st.Version != "26.0.0" || st.Error != "" {
		t.Fatalf("ready status = %+v", st)
	}
	h.waitState(h.startRun(c.ID, "con node").ID, api.RunCompleted)
	out = readText(t, filepath.Join(h.project, "node.txt"))
	if !strings.HasPrefix(out, "bundled-node -v\nbundled-node ") || !strings.Contains(out, "npx-cli.js -y @scope/server\n") ||
		!strings.Contains(out, "cache="+filepath.Join(h.base, "nodeenv", "npm-cache")+"\n") || !strings.Contains(out, "bundled -V") {
		t.Fatalf("node ready:\n%s", out)
	}

	spec := h.svc.mcpSpec(store.MCPServer{ID: "m1", Name: "everything", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-everything"}}, nil)
	if len(spec.PathFirst) != 3 || spec.PathFirst[1] != filepath.Join(h.base, "nodeenv", "bin") {
		t.Fatalf("mcp path first = %v", spec.PathFirst)
	}
	if env := strings.Join(spec.Env, "\n"); !strings.Contains(env, "npm_config_yes=true") || !strings.Contains(env, "UV_TOOL_DIR=") {
		t.Fatalf("mcp env = %s", env)
	}
}

// Sin Node en la instalación: env.status lo dice y env.repair lo rechaza.
func TestNoBundledNode(t *testing.T) {
	h := newHarness(t, 0)
	if st := h.nodeStatus(); st.State != "unavailable" || st.Usable {
		t.Fatalf("status = %+v", st)
	}
	if err := h.call(api.MethodEnvRepair, api.EnvRepairRequest{Component: api.EnvNode}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("repair: %v", err)
	}
}
