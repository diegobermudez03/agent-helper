// Package version expone la versión del motor. Se puede fijar al compilar:
//
//	go build -ldflags "-X github.com/diegobermudez03/agent-helper/engine/internal/version.Engine=0.2.0" ./cmd/agentd
package version

// Engine es la versión del binario del motor.
var Engine = "0.1.0-dev"

// Extension es la versión de la extensión que acompaña a este motor en su
// instalación (scripts/register-host.ps1), fijada al compilar con
// -X …/version.Extension=0.13.0. Vacía: sin dato, la extensión no avisa.
var Extension = ""
