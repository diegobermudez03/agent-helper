package command

import (
	"os"
	"strconv"
	"strings"
)

// procStartTime es la hora de inicio de un proceso (en tics desde el
// arranque), para reconocerlo aunque su pid se reutilice.
func procStartTime(pid int) (int64, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, false
	}
	// El nombre va entre paréntesis y puede traer espacios: los campos
	// empiezan después del último ")".
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return 0, false
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 20 {
		return 0, false
	}
	v, err := strconv.ParseInt(f[19], 10, 64) // campo 22: starttime
	return v, err == nil
}
