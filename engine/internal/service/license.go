package service

import (
	"context"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// Licencia (TASK-076, ADR-0046): prueba gratuita de 14 días local y estado.
// El motor es la fuente de verdad; la extensión solo lo muestra. Sin red.

// TrialDays es la duración de la prueba gratuita.
const TrialDays = 14

// DefaultLicenseMode es lo que aplica un motor sin --license: las versiones
// publicadas lo fijan en "enforce" al compilar (-ldflags, TASK-080); las de
// desarrollo y los motores de prueba, "off".
var DefaultLicenseMode = "off"

const (
	LicenseEnforce = "enforce"
	LicenseOff     = "off"
)

// Direcciones públicas que TASK-077 fija con los identificadores de Polar.
var (
	CheckoutURL = ""
	RecoveryURL = ""
)

func (s *Service) licenseEnforced() bool { return s.cfg.License == LicenseEnforce }

func (s *Service) now() time.Time {
	if s.cfg.Now != nil {
		return s.cfg.Now()
	}
	return time.Now()
}

// LicenseHello atiende el saludo de un cliente: el primero que llega de la
// extensión por el host (su nombre lleva el origen chrome-extension://) empieza
// la prueba. La consola de desarrollo, las pruebas y el instalador no.
func (s *Service) LicenseHello(client string) {
	if !s.licenseEnforced() || !isExtensionClient(client) {
		return
	}
	if _, err := s.cfg.Store.StartLicenseTrial(context.Background(), s.now().UnixMilli()); err != nil {
		s.cfg.Logf("license: start trial: %v", err)
	}
}

func isExtensionClient(client string) bool {
	const marker = "chrome-extension://"
	for i := 0; i+len(marker) <= len(client); i++ {
		if client[i:i+len(marker)] == marker {
			return true
		}
	}
	return false
}

func (s *Service) licenseStatus(ctx context.Context, _ struct{}) (api.LicenseStatus, error) {
	st := api.LicenseStatus{Enforced: s.licenseEnforced(), TrialDays: TrialDays, CheckoutURL: CheckoutURL, RecoveryURL: RecoveryURL}
	activated, tail, err := s.cfg.Store.LicenseActivation(ctx)
	if err != nil {
		return st, err
	}
	started, err := s.cfg.Store.LicenseTrialStarted(ctx)
	if err != nil {
		return st, err
	}
	st.TrialStartedAt, st.ActivatedAt, st.KeyTail = started, activated, tail
	switch {
	case activated > 0:
		st.State = api.LicenseActive
	case started == 0:
		// La prueba aún no empezó: quedan todos los días.
		st.State, st.DaysLeft = api.LicenseTrial, TrialDays
	default:
		end := time.UnixMilli(started).Add(TrialDays * 24 * time.Hour)
		left := end.Sub(s.now())
		if left <= 0 {
			st.State = api.LicenseTrialExpired
		} else {
			st.State = api.LicenseTrial
			st.DaysLeft = int((left + 24*time.Hour - 1) / (24 * time.Hour)) // días que tocan, redondeado hacia arriba
		}
	}
	return st, nil
}

// checkLicenseToStart rechaza una tarea nueva con la prueba vencida y sin
// licencia. Si la prueba aún no había empezado (un cliente que no saludó
// como la extensión), empieza aquí: nunca se rechaza la primera tarea.
func (s *Service) checkLicenseToStart(ctx context.Context) error {
	if !s.licenseEnforced() {
		return nil
	}
	if _, err := s.cfg.Store.StartLicenseTrial(ctx, s.now().UnixMilli()); err != nil {
		return err
	}
	st, err := s.licenseStatus(ctx, struct{}{})
	if err != nil {
		return err
	}
	if st.State == api.LicenseTrialExpired {
		return &ipc.Error{Code: api.CodeLicenseRequired, Reason: api.CodeLicenseRequired,
			Message: "the free trial is over: unlock Agent Helper with a license to start new tasks"}
	}
	return nil
}

// licenseSummary es una palabra para el informe de soporte: nunca la clave.
func (s *Service) licenseSummary(ctx context.Context) string {
	st, err := s.licenseStatus(ctx, struct{}{})
	if err != nil {
		return "unknown"
	}
	if !st.Enforced {
		return st.State + " (not enforced)"
	}
	return st.State
}
