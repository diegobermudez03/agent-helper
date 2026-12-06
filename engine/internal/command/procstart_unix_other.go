//go:build unix && !darwin && !linux

package command

func procStartTime(int) (int64, bool) { return 0, false }
