// Package version expone la versión del motor. Se puede fijar al compilar:
//
//	go build -ldflags "-X github.com/diegobermudez03/agent-helper/engine/internal/version.Engine=0.2.0" ./cmd/agentd
package version

// Engine es la versión del binario del motor.
var Engine = "0.1.0-dev"
