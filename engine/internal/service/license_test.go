package service

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

// fakeClock es un reloj que la prueba adelanta a mano.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func licenseHarness(t *testing.T, mode string) (*harness, *fakeClock) {
	clk := &fakeClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	h := newHarnessWith(t, 0, func(c *Config) { c.License, c.Now = mode, clk.now })
	return h, clk
}

func (h *harness) license() api.LicenseStatus {
	h.t.Helper()
	var st api.LicenseStatus
	h.must(api.MethodLicenseStatus, struct{}{}, &st)
	return st
}

const extClient = "ext/0.1 via agentd-host/1 chrome-extension://abc/"

func TestTrialStartsWithExtensionHelloNotBefore(t *testing.T) {
	h, clk := licenseHarness(t, LicenseEnforce)
	// El saludo del propio arnés ("test") y el de una consola no empiezan nada.
	h.svc.LicenseHello("desktop/0.1.0")
	if st := h.license(); st.TrialStartedAt != 0 || st.State != api.LicenseTrial || st.DaysLeft != TrialDays {
		t.Fatalf("before the extension: %+v", st)
	}
	h.svc.LicenseHello(extClient)
	started := clk.now().UnixMilli()
	st := h.license()
	if st.TrialStartedAt != started || st.State != api.LicenseTrial || st.DaysLeft != 14 || !st.Enforced {
		t.Fatalf("after the extension hello: %+v", st)
	}
	// Un segundo saludo no reinicia la prueba.
	clk.add(3 * 24 * time.Hour)
	h.svc.LicenseHello(extClient)
	if st := h.license(); st.TrialStartedAt != started || st.DaysLeft != 11 {
		t.Fatalf("second hello: %+v", st)
	}
}

func TestTrialSurvivesEngineRestart(t *testing.T) {
	h, clk := licenseHarness(t, LicenseEnforce)
	h.svc.LicenseHello(extClient)
	started := h.license().TrialStartedAt
	h.stop()
	clk.add(5 * 24 * time.Hour)
	h.start(0)
	if st := h.license(); st.TrialStartedAt != started || st.DaysLeft != 9 {
		t.Fatalf("after restart: %+v", st)
	}
}

func TestTrialExpiresAndBlocksNewTasks(t *testing.T) {
	h, clk := licenseHarness(t, LicenseEnforce)
	h.svc.LicenseHello(extClient)
	_, chat := h.chat("script:patch")

	// Una tarea empezada durante la prueba queda esperando aprobación...
	r := h.startRun(chat.ID, "crea notas")
	d := h.waitState(r.ID, api.RunAwaitingApproval)
	act := awaitingAction(t, d)

	clk.add(14*24*time.Hour - time.Minute)
	if st := h.license(); st.State != api.LicenseTrial || st.DaysLeft != 1 {
		t.Fatalf("one minute before: %+v", st)
	}
	clk.add(time.Minute)
	st := h.license()
	if st.State != api.LicenseTrialExpired || st.DaysLeft != 0 {
		t.Fatalf("expired: %+v", st)
	}

	// ...una tarea nueva se rechaza con license_required...
	err := h.call(api.MethodRunsStart, api.StartRunParams{ChatID: chat.ID, Goal: "otra"}, nil)
	if code(err) != api.CodeLicenseRequired {
		t.Fatalf("runs.start after the trial: %v", err)
	}
	if err := h.call(api.MethodRunsStart, api.StartRunParams{Goal: "sin chat"}, nil); code(err) != api.CodeLicenseRequired {
		t.Fatalf("runs.start without chat: %v", err)
	}
	// ...y no deja un chat creado por ese mensaje.
	var chats api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &chats)
	if len(chats.Chats) != 1 {
		t.Fatalf("chats after the refused start: %d", len(chats.Chats))
	}

	// La tarea empezada antes sigue hasta terminar.
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: act.ID, Approve: true}, nil)
	h.waitState(r.ID, api.RunCompleted)

	// Lo permitido sigue respondiendo (ADR-0046, punto 6).
	h.must(api.MethodChatsGet, api.ChatParams{ChatID: chat.ID}, nil)
	h.must(api.MethodRunsList, api.RunsParams{ChatID: chat.ID}, nil)
	h.must(api.MethodSettingsGet, struct{}{}, nil)
	h.must(api.MethodSupportReport, struct{}{}, nil)
	h.must(api.MethodRunsUndoPreview, api.UndoParams{RunID: r.ID}, nil)
}

func TestLicenseOffRestrictsNothing(t *testing.T) {
	h, clk := licenseHarness(t, LicenseOff)
	h.svc.LicenseHello(extClient)
	if st := h.license(); st.Enforced || st.TrialStartedAt != 0 {
		t.Fatalf("off: %+v", st)
	}
	clk.add(365 * 24 * time.Hour)
	_, chat := h.chat("script:final")
	r := h.startRun(chat.ID, "hola")
	h.waitState(r.ID, api.RunCompleted)
}

func TestFirstTaskStartsTheTrialWhenNoExtensionSaidHello(t *testing.T) {
	h, clk := licenseHarness(t, LicenseEnforce)
	_, chat := h.chat("script:final")
	r := h.startRun(chat.ID, "hola") // nunca se rechaza la primera
	h.waitState(r.ID, api.RunCompleted)
	if st := h.license(); st.TrialStartedAt != clk.now().UnixMilli() {
		t.Fatalf("trial: %+v", st)
	}
}

func TestActiveLicenseNeverExpires(t *testing.T) {
	h, clk := licenseHarness(t, LicenseEnforce)
	h.svc.LicenseHello(extClient)
	if err := h.st.SetLicenseActivation(t.Context(), clk.now().UnixMilli(), "AB12"); err != nil {
		t.Fatal(err)
	}
	clk.add(400 * 24 * time.Hour)
	st := h.license()
	if st.State != api.LicenseActive || st.KeyTail != "AB12" {
		t.Fatalf("active: %+v", st)
	}
	_, chat := h.chat("script:final")
	h.waitState(h.startRun(chat.ID, "hola").ID, api.RunCompleted)
}

func TestSupportReportSaysLicenseNeverTheKey(t *testing.T) {
	h, _ := licenseHarness(t, LicenseEnforce)
	h.svc.LicenseHello(extClient)
	if err := h.st.SetLicenseActivation(t.Context(), 1, "WXYZ"); err != nil {
		t.Fatal(err)
	}
	var rep api.SupportReport
	h.must(api.MethodSupportReport, struct{}{}, &rep)
	if rep.License != api.LicenseActive {
		t.Fatalf("license in the report = %q", rep.License)
	}
	if strings.Contains(rep.License, "WXYZ") {
		t.Fatal("the report carries the key")
	}
}
