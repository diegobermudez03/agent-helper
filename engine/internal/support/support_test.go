package support

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLine(t *testing.T) {
	r := Redactor{Home: []string{"/Users/maria.perez"}, User: "maria.perez", Secrets: []string{"s3cr3t-valor-del-conector", "1"}, Names: []string{"notas"}}
	cases := []struct{ in, want string }{
		{`run abc stopped: open /Users/maria.perez/Documents/Banco/extracto.pdf: permission denied`, `run abc stopped: open <path>: permission denied`},
		{`mcp notas: secret TOKEN: s3cr3t-valor-del-conector not found`, `mcp <connector>: secret TOKEN: <secret> not found`},
		{`ipc: read: connection reset (peer uid 501, err <nil>)`, `ipc: read: connection reset (peer uid 501, err <nil>)`},
		{`agentd-host: start pid 12 origin "chrome-extension://hnpd/"`, `agentd-host: start pid 12 origin "<text>"`},
		{`run 1: invalid reply: 'quiero que borres el informe de Ana'`, `run 1: invalid reply: '<text>'`},
		{`http: GET https://user:pw@api.example.com/v1/items?key=abc failed`, `http: GET https://api.example.com/… failed`},
		{`http: GET https://example.com failed`, `http: GET https://example.com failed`},
		{`send to maria@example.com failed`, `send to <email> failed`},
		{`auth failed: Authorization: Bearer abcdefghijklmnop`, `auth failed: Authorization: <secret> <secret>`},
		{`using key sk-proj-ABCDEFGHIJKLMNOPQRSTUV`, `using key <secret>`},
		{`token=xyz123 rejected`, `token=<secret> rejected`},
		{`C:\Users\maria\Desktop\nota.txt cannot be read`, `<path> cannot be read`},
		{`~/Desktop/x.txt missing; and/or 1/2 kept`, `<path> missing; and/or 1/2 kept`},
		// En Windows, la carpeta personal ya cambiada por "~" (TASK-043).
		{`launch failed: open ~\Escritorio\nomina.pdf: permission denied`, `launch failed: open <path>: permission denied`},
		{`account Maria.Perez locked`, `account <user> locked`},
		{`hash 0123456789abcdef0123456789abcdef0123456789 bad`, `hash <secret> bad`},
	}
	for _, c := range cases {
		if got := r.Line(c.in); got != c.want {
			t.Errorf("Line(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agentd.log")
	var b strings.Builder
	// Muchas líneas: solo vuelven las últimas de error.
	for i := range 50 {
		b.WriteString("agentd: 2026/12/03 10:00:00 run r" + string(rune('a'+i%26)) + " stopped: context deadline exceeded (timeout)\n")
	}
	b.WriteString("agentd: resuming run x (running)\n")
	b.WriteString(`agentd: run z stopped: write /Users/maria/Privado/notas.txt: "contenido secreto del archivo" denied` + "\n")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, err := Errors(path, Redactor{Home: []string{"/Users/maria"}, User: "maria"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != maxLines {
		t.Fatalf("got %d lines, want %d", len(lines), maxLines)
	}
	last := lines[len(lines)-1]
	if last != `agentd: run z stopped: write <path>: "<text>" denied` {
		t.Errorf("last line = %q", last)
	}
	for _, l := range lines {
		if strings.Contains(l, "resuming") || strings.Contains(l, "maria") || strings.Contains(l, "secreto del") {
			t.Errorf("line leaked: %q", l)
		}
	}
	if got, err := Errors(filepath.Join(dir, "none.log"), Redactor{}); err != nil || got != nil {
		t.Errorf("missing log = %v, %v", got, err)
	}
}
