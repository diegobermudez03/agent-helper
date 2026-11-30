package testrun

import (
	"slices"
	"strings"
)

// envAllowed son las variables que heredan las pruebas. Todo lo demás
// (tokens, claves de nube, credenciales) se descarta: la salida de las
// pruebas vuelve al modelo y el modelo puede ser un servicio externo.
var envAllowed = []string{
	"PATH", "HOME", "USER", "LOGNAME", "SHELL", "TMPDIR", "TMP", "TEMP", "LANG", "TZ",
	"SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "PROGRAMDATA",
	"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "SDKROOT", "DEVELOPER_DIR",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy",
	"CC", "CXX", "PKG_CONFIG_PATH",
	// Go. Lista explícita: un prefijo "GO" dejaría pasar GOOGLE_API_KEY.
	"GOROOT", "GOPATH", "GOBIN", "GOCACHE", "GOMODCACHE", "GOENV", "GOFLAGS", "GOPROXY",
	"GONOPROXY", "GOPRIVATE", "GONOSUMDB", "GOSUMDB", "GOINSECURE", "GOTOOLCHAIN", "GOEXPERIMENT",
	"GODEBUG", "GOWORK", "GOTMPDIR", "GOVCS", "GOTELEMETRY", "GOTELEMETRYDIR", "GOCOVERDIR",
	"GOMAXPROCS", "GOGC", "GOMEMLIMIT", "GOTRACEBACK", "GOOS", "GOARCH", "GOAMD64", "GOARM64",
}

// envAllowedPrefixes cubren familias sin secretos conocidos.
var envAllowedPrefixes = []string{"LC_", "CGO_"}

// FilterEnv devuelve solo las variables permitidas, en el mismo orden.
func FilterEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, ok := strings.Cut(kv, "=")
		if !ok || name == "" {
			continue
		}
		if slices.Contains(envAllowed, name) || hasAnyPrefix(name, envAllowedPrefixes) {
			out = append(out, kv)
		}
	}
	return out
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
