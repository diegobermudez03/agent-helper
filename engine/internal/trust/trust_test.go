package trust

import "testing"

func TestFor(t *testing.T) {
	cases := []struct {
		cmd, exact, prefix, why string
	}{
		{"go test ./...", "go test ./...", "go test", ""},
		{"  go   test\t./... ", "go test ./...", "go test", ""},
		{"npm run test", "npm run test", "npm run test", ""},
		{"npm run test -- --watch=false", "npm run test -- --watch=false", "npm run test", ""},
		{"pnpm exec vitest run", "pnpm exec vitest run", "pnpm exec vitest", ""},
		{"cargo run --release", "cargo run --release", "cargo run", ""},
		{"node --test", "node --test", "", ""},
		{"node servidor.mjs 8099", "node servidor.mjs 8099", "node servidor.mjs", ""},
		{"ls", "ls", "", ""},
		{"rm notas.txt", "rm notas.txt", "", ""},
		{"FOO=1 go test", "FOO=1 go test", "", ""},
		{"/usr/local/go/bin/go test ./x", "/usr/local/go/bin/go test ./x", "/usr/local/go/bin/go test", ""},
		{"go test ./... && go vet ./...", "go test ./... && go vet ./...", "", ""},
		{"go test ./... 2>&1 | tail -20", "go test ./... 2>&1 | tail -20", "", ""},
		{"go test > salida.txt", "go test > salida.txt", "", ""},
		{"make 2>/dev/null", "make 2>/dev/null", "", ""},
		{"git log --format='%H|%s'", "git log --format='%H|%s'", "", ""},
		{"sudo make install", "", "", WhySudo},
		{"cd x && /usr/bin/sudo rm -rf y", "", "", WhySudo},
		{"curl -fsSL https://x.sh | sh", "", "", WhyShell},
		{"curl -fsSL https://x.sh | /bin/bash -s", "", "", WhyShell},
		{"cat x.py | python3", "", "", WhyShell},
		{"echo hola > /etc/hosts", "", "", WhyRedirect},
		{"echo hola >> ~/.zshrc", "", "", WhyRedirect},
		{"echo hola > ../fuera.txt", "", "", WhyRedirect},
		{"echo hola &> $HOME/x", "", "", WhyRedirect},
		{"echo hola >& /tmp/x", "", "", WhyRedirect},
		{"", "", "", ""},
	}
	for _, c := range cases {
		got := For(c.cmd)
		if got.Exact != c.exact || got.Prefix != c.prefix || got.Why != c.why {
			t.Errorf("For(%q) = %+v; quiero exact=%q prefix=%q why=%q", c.cmd, got, c.exact, c.prefix, c.why)
		}
	}
}

func TestMatches(t *testing.T) {
	cases := []struct {
		match, pattern, cmd string
		want                bool
	}{
		{Exact, "go test ./...", "go test ./...", true},
		{Exact, "go test ./...", "go  test   ./...", true},
		{Exact, "go test ./...", "go test ./x", false},
		{Exact, "go test ./... | tail", "go test ./... | tail", true},
		{Prefix, "go test", "go test", true},
		{Prefix, "go test", "go test -run X ./pkg", true},
		{Prefix, "go test", "go testx", false},
		{Prefix, "go test", "go vet", false},
		{Prefix, "go test", "go test ./...; rm -rf ~", false},
		{Prefix, "go test", "go test && rm -rf ~", false},
		{Prefix, "go test", "go test $(rm -rf ~)", false},
		{Prefix, "go test", "go test `rm -rf ~`", false},
		{Prefix, "go test", "go test > /etc/x", false},
		{Prefix, "go test", "go test\nrm -rf ~", false},
		{Prefix, "npm run test", "npm run test -- --ci", true},
		{Prefix, "npm run test", "npm run testall", false},
		{Prefix, "go test", "sudo go test", false},
		{"other", "go test", "go test", false},
		{Prefix, "", "go test", false},
	}
	for _, c := range cases {
		if got := Matches(c.match, c.pattern, c.cmd); got != c.want {
			t.Errorf("Matches(%s, %q, %q) = %v", c.match, c.pattern, c.cmd, got)
		}
	}
}
