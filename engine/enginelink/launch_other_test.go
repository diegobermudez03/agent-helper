//go:build !darwin

package enginelink

import "testing"

var launchers = []string{""}

func unloadJob(string) {}

func checkLaunched(*testing.T, string, Status) {}
