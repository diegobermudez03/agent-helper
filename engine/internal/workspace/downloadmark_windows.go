package workspace

import (
	"bufio"
	"io"
	"os"
	"strconv"
	"strings"
)

// hasDownloadMark indica si el archivo tiene la marca de internet de Windows
// (Mark of the Web): el flujo alternativo Zone.Identifier con ZoneId 3
// (internet) o 4 (sitios restringidos). Sin probar en Windows: TASK-043.
func hasDownloadMark(path string) bool {
	f, err := os.Open(path + ":Zone.Identifier")
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, 4<<10))
	for sc.Scan() {
		key, val, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "ZoneId") {
			continue
		}
		zone, err := strconv.Atoi(strings.TrimSpace(val))
		return err == nil && zone >= 3
	}
	return false
}
