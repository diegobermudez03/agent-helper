package testrun

import (
	"strings"
	"testing"
)

func TestFilterEnv(t *testing.T) {
	got := FilterEnv([]string{"PATH=/bin", "GOPATH=/g", "GOOGLE_APPLICATION_CREDENTIALS=/k.json", "CGO_ENABLED=0", "SSH_AUTH_SOCK=/s", "=x", "NOEQ"})
	want := []string{"PATH=/bin", "GOPATH=/g", "CGO_ENABLED=0"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v", got)
	}
}
