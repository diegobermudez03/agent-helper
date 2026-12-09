//go:build windows

package run

import "github.com/diegobermudez03/agent-helper/engine/internal/command"

// testShell es la shell del sistema: en Windows, PowerShell (ADR-0052).
var testShell = command.UserShell(nil)
