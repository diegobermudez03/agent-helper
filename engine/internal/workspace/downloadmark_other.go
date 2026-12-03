//go:build !darwin && !windows

package workspace

// hasDownloadMark: Linux no marca lo descargado de forma estándar.
func hasDownloadMark(string) bool { return false }
