//go:build !darwin && !linux && !windows

package main

import (
	"context"

	"github.com/diegobermudez03/agent-helper/engine/internal/nmhost"
)

func systemFilesPicker(context.Context, string) ([]string, error) {
	return nil, nmhost.ErrPickUnsupported
}

func systemFolderPicker(context.Context, string) (string, error) {
	return "", nmhost.ErrPickUnsupported
}
