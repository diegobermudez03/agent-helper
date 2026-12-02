package command

import (
	"strings"
	"testing"
)

func TestFilterEnv(t *testing.T) {
	in := []string{
		"PATH=/bin", "HOME=/h", "LANG=es_CO.UTF-8", "SSH_AUTH_SOCK=/s", "GOPATH=/g", "KEYBOARD=x",
		"GITHUB_TOKEN=t", "npm_token=t", "OPENAI_API_KEY=k", "ANTHROPIC_KEY=k", "MY_SECRET_THING=s",
		"DB_PASSWORD=p", "AWS_PROFILE=p", "GOOGLE_APPLICATION_CREDENTIALS=/k.json", "DATABASE_URL=postgres://u:p@h",
		"GITLAB_PAT=x", "SENTRY_DSN=x", "SMTP_PASS=x", "=x", "NOEQ",
	}
	got := FilterEnv(in)
	want := []string{"PATH=/bin", "HOME=/h", "LANG=es_CO.UTF-8", "SSH_AUTH_SOCK=/s", "GOPATH=/g", "KEYBOARD=x"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v", got)
	}
}

func TestSetEnv(t *testing.T) {
	got := setEnv([]string{"A=1", "B=2", "A=3"}, "A", "9")
	if strings.Join(got, ",") != "B=2,A=9" {
		t.Fatalf("got %v", got)
	}
}
