package run

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/httpreq"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

func (h *harness) exists(name string) bool {
	_, err := os.Lstat(filepath.Join(h.root, name))
	return err == nil
}

// delete_path y move_path esperan aprobación en Preguntar con su efecto
// guardado; aprobados, ocurren y el modelo recibe el resultado; rechazados,
// no ocurren.
func TestDeleteAndMoveNeedApproval(t *testing.T) {
	h := newHarness(t)
	h.write("old.txt", "viejo\n")
	h.write("keep.txt", "quedo\n")
	h.model.inner = &model.Scripted{Replies: []string{
		turn(tc("delete_path", obj{"path": "old.txt"}), tc("move_path", obj{"from": "keep.txt", "to": "docs/keep.txt"})),
		final("done"),
	}}
	run := h.start(Limits{})
	h.want(run, store.RunAwaitingApproval, ReasonApproval)
	if !h.exists("old.txt") {
		t.Fatal("deleted before approval")
	}
	aw, _ := h.r.Awaiting(context.Background(), run.ID)
	var plan workspace.DeletePlan
	if len(aw) != 2 || aw[0].Tool != "delete_path" || aw[1].Tool != "move_path" || json.Unmarshal([]byte(aw[0].Proposal), &plan) != nil || plan.Path != "old.txt" || plan.Kind != workspace.EntryFile {
		t.Fatalf("awaiting %+v plan %+v", aw, plan)
	}
	if _, err := ProposalOf(aw[0]); err == nil {
		t.Fatal("a delete plan decoded as a patch proposal")
	}
	if err := h.r.Decide(context.Background(), run.ID, aw[0].ID, true, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Decide(context.Background(), run.ID, aw[1].ID, false, ""); err != nil {
		t.Fatal(err)
	}
	h.want(h.resume(run.ID), store.RunCompleted, "")
	if h.exists("old.txt") {
		t.Fatal("delete did not run")
	}
	if !h.exists("keep.txt") || h.exists("docs") {
		t.Fatal("a rejected move happened")
	}
	res := lastResults(h.model.last())
	if len(res) != 2 || res[0].Status != protocol.ResultOK || !strings.Contains(res[0].Output, "Deleted file old.txt") ||
		res[1].Status != protocol.ResultDenied || res[1].Error != actionRejected {
		t.Fatalf("results %+v", res)
	}
}

// Un plan que ya no vale (algo cambió) se rechaza sin tocar nada y el modelo
// recibe por qué.
func TestDeleteConflictReachesModel(t *testing.T) {
	h := newHarness(t, call("delete_path", obj{"path": "a.txt"}), final("x"))
	h.write("a.txt", "uno\n")
	run := h.start(Limits{})
	h.want(run, store.RunAwaitingApproval, ReasonApproval)
	h.write("a.txt", "cambiado por otra persona\n")
	h.approveAll(run.ID, true)
	h.want(h.resume(run.ID), store.RunCompleted, "")
	if h.read("a.txt") != "cambiado por otra persona\n" {
		t.Fatal("deleted a changed file")
	}
	res := lastResults(h.model.last())
	if len(res) != 1 || res[0].Status != protocol.ResultError || !strings.Contains(res[0].Error, "changed after the action was proposed") {
		t.Fatalf("results %+v", res)
	}
}

// Una propuesta inválida (secreto, fuera de la raíz) no llega al usuario: el
// modelo recibe el rechazo de inmediato.
func TestEffectRefusedWithoutAsking(t *testing.T) {
	h := newHarness(t, turn(tc("delete_path", obj{"path": ".env"}), tc("move_path", obj{"from": "x.txt", "to": "../fuera.txt"}),
		tc("http_request", obj{"method": "GET", "url": "file:///etc/passwd"})), final("x"))
	h.write(".env", "K=V\n")
	h.write("x.txt", "x\n")
	h.want(h.start(Limits{}), store.RunCompleted, "")
	res := lastResults(h.model.last())
	if len(res) != 3 || res[0].Status != protocol.ResultDenied || res[1].Status != protocol.ResultDenied || res[2].Status != protocol.ResultError {
		t.Fatalf("results %+v", res)
	}
	if !h.exists(".env") || !h.exists("x.txt") {
		t.Fatal("something changed")
	}
}

// Aceptar cambios aprueba borrar y mover, no la red; Sin preguntar aprueba
// todo.
func TestEffectPermissionModes(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		b, _ := io.ReadAll(r.Body)
		io.WriteString(w, "recibido "+string(b))
	}))
	defer srv.Close()
	script := func(h *harness) {
		h.write("old.txt", "x\n")
		h.model.inner = &model.Scripted{Replies: []string{
			turn(tc("delete_path", obj{"path": "old.txt"}), tc("http_request", obj{"method": "POST", "url": srv.URL + "/hook", "body": "hola"})),
			final("done"),
		}}
	}

	t.Run("accept_edits", func(t *testing.T) {
		hits.Store(0)
		h := newHarness(t)
		h.setMode(store.PermissionAcceptEdits)
		script(h)
		run := h.start(Limits{})
		h.want(run, store.RunAwaitingApproval, ReasonApproval)
		acts := h.actions(run.ID)
		if h.exists("old.txt") || !acts[0].AutoApproved || acts[1].State != store.ActionAwaitingApproval || hits.Load() != 0 {
			t.Fatalf("actions %+v hits %d", acts, hits.Load())
		}
		var plan httpreq.Plan
		if json.Unmarshal([]byte(acts[1].Proposal), &plan) != nil || plan.Method != "POST" || plan.Body != "hola" {
			t.Fatalf("plan %+v", plan)
		}
		h.approveAll(run.ID, true)
		h.want(h.resume(run.ID), store.RunCompleted, "")
		res := lastResults(h.model.last())
		if hits.Load() != 1 || !strings.Contains(res[1].Output, "recibido hola") {
			t.Fatalf("hits %d results %+v", hits.Load(), res)
		}
	})

	t.Run("no_ask", func(t *testing.T) {
		hits.Store(0)
		h := newHarness(t)
		h.setMode(store.PermissionNoAsk)
		script(h)
		h.want(h.start(Limits{}), store.RunCompleted, "")
		if h.exists("old.txt") || hits.Load() != 1 {
			t.Fatalf("hits %d", hits.Load())
		}
	})
}

func (h *harness) crashedStart(point string) store.Run {
	h.t.Helper()
	ctx := context.Background()
	h.crashAt(point, 1)
	created, err := h.r.Create(ctx, StartRequest{Provider: "script:test", Workdir: h.root, Goal: "g"})
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.r.Resume(ctx, created.ID); err == nil || !strings.Contains(err.Error(), "simulated crash") {
		h.t.Fatalf("err %v", err)
	}
	h.restart()
	got, err := h.st.GetRun(context.Background(), created.ID)
	if err != nil {
		h.t.Fatal(err)
	}
	return got
}

// Cortes a mitad de un borrado: antes de borrar, al reanudar se borra una
// vez; después de borrar, al reanudar se confirma sin repetir.
func TestEffectCrash(t *testing.T) {
	t.Run("before", func(t *testing.T) {
		h := newHarness(t, call("delete_path", obj{"path": "a.txt"}), final("x"))
		h.write("a.txt", "a\n")
		h.setMode(store.PermissionNoAsk)
		run := h.crashedStart("effect_started")
		if !h.exists("a.txt") {
			t.Fatal("deleted before the crash point")
		}
		h.want(h.resume(run.ID), store.RunCompleted, "")
		res := lastResults(h.model.last())
		if h.exists("a.txt") || !strings.Contains(res[0].Output, "Deleted file a.txt") {
			t.Fatalf("results %+v", res)
		}
	})
	t.Run("after", func(t *testing.T) {
		h := newHarness(t, call("move_path", obj{"from": "a.txt", "to": "b.txt"}), final("x"))
		h.write("a.txt", "a\n")
		h.setMode(store.PermissionNoAsk)
		run := h.crashedStart("effect_executed")
		h.want(h.resume(run.ID), store.RunCompleted, "")
		res := lastResults(h.model.last())
		if h.exists("a.txt") || h.read("b.txt") != "a\n" || res[0].Status != protocol.ResultOK || res[0].Output != effectConfirmed {
			t.Fatalf("results %+v", res)
		}
	})
	// Una petición que cambia algo no se repite sola: queda para el usuario.
	t.Run("post", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
		defer srv.Close()
		h := newHarness(t, call("http_request", obj{"method": "POST", "url": srv.URL}), final("x"))
		h.setMode(store.PermissionNoAsk)
		run := h.crashedStart("effect_executed")
		h.want(h.resume(run.ID), store.RunIndeterminate, ReasonUnknown)
		if hits.Load() != 1 {
			t.Fatalf("hits %d", hits.Load())
		}
	})
	// Un GET sí se repite.
	t.Run("get", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); io.WriteString(w, "ok") }))
		defer srv.Close()
		h := newHarness(t, call("http_request", obj{"method": "GET", "url": srv.URL}), final("x"))
		h.setMode(store.PermissionNoAsk)
		run := h.crashedStart("effect_executed")
		h.want(h.resume(run.ID), store.RunCompleted, "")
		res := lastResults(h.model.last())
		if hits.Load() != 2 || !strings.Contains(res[0].Output, "HTTP 200 OK") {
			t.Fatalf("hits %d results %+v", hits.Load(), res)
		}
	})
}
