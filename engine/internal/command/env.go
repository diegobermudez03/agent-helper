package command

import (
	"runtime"
	"strings"
)

// Los comandos heredan el entorno del usuario (PATH, HOME, locale, proxies,
// SSH_AUTH_SOCK…) menos las variables con forma de secreto: lo que imprima
// un comando vuelve a la IA, que puede ser un servicio externo (ADR-0021).
// Es una protección de esfuerzo razonable, no una garantía: un comando
// puede leer los secretos de los archivos del usuario.

// secretParts son fragmentos que, en cualquier parte del nombre (sin
// distinguir mayúsculas), marcan un secreto.
var secretParts = []string{
	"TOKEN", "SECRET", "PASSWORD", "PASSWD", "PASSPHRASE", "CREDENTIAL",
	"APIKEY", "API_KEY", "ACCESS_KEY", "PRIVATE_KEY", "AUTH_KEY", "SESSION_KEY",
	"COOKIE", "_PAT", "DATABASE_URL", "_DSN",
}

// secretPrefixes son familias de credenciales de nubes y servicios.
var secretPrefixes = []string{"AWS_", "AZURE_", "GOOGLE_APPLICATION_", "GCLOUD_", "VAULT_"}

// secretSuffixes cierran nombres como OPENAI_KEY o NPM_PASS.
var secretSuffixes = []string{"_KEY", "_PASS", "_PWD"}

// IsSecretName dice si una variable de entorno tiene forma de secreto.
func IsSecretName(name string) bool {
	n := strings.ToUpper(name)
	for _, p := range secretParts {
		if strings.Contains(n, p) {
			return true
		}
	}
	for _, p := range secretPrefixes {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	for _, s := range secretSuffixes {
		if strings.HasSuffix(n, s) {
			return true
		}
	}
	return false
}

// FilterEnv quita del entorno las variables con forma de secreto y las
// entradas mal formadas, conservando el orden.
func FilterEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, ok := strings.Cut(kv, "=")
		if !ok || name == "" || IsSecretName(name) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// setEnv reemplaza o añade name=value.
func setEnv(env []string, name, value string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if n, _, _ := strings.Cut(kv, "="); !envNameEqual(n, name) {
			out = append(out, kv)
		}
	}
	return append(out, name+"="+value)
}

// envNameEqual compara nombres de variables de entorno. Windows no
// distingue mayúsculas: "Path" y "PATH" son la misma variable.
func envNameEqual(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
