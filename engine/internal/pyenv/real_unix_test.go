//go:build !windows

package pyenv

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tmpdir"
)

// Prueba real (TASK-031): con el uv de verdad, descarga Python y las
// bibliotecas (~70 MB, red) en una carpeta temporal, con una carpeta personal
// vacía y un PATH sin Python ni Node, y usa el entorno como lo haría la IA:
// edita una celda de un .xlsx, crea un .docx con título y tabla, y un gráfico.
// Solo corre con AGENTD_TEST_REAL_UV=<ruta de uv> (p. ej. la que deja
// scripts/register-host.sh en ~/Library/Application Support/agent-helper-dev/bin/uv).
// Con AGENTD_TEST_KEEP=<carpeta> copia ahí los documentos para abrirlos en
// Numbers/Pages o Excel/Word.
//
//	AGENTD_TEST_REAL_UV=... go test -run RealUV -v -timeout 30m ./internal/pyenv/
func TestRealUV(t *testing.T) {
	uv := os.Getenv("AGENTD_TEST_REAL_UV")
	if uv == "" {
		t.Skip("set AGENTD_TEST_REAL_UV to the uv binary to run it")
	}
	base, err := tmpdir.Make("pyenv-real")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	home := filepath.Join(base, "home")
	work := filepath.Join(base, "work")
	for _, d := range []string{home, work} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"HOME=" + home, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8", "TMPDIR=" + base}
	e := New(Config{UV: uv, Dir: filepath.Join(base, "pyenv"), Env: env, Logf: t.Logf})
	start := time.Now()
	e.Start(context.Background())
	e.Wait()
	st := e.Status()
	if st.State != StateReady {
		t.Fatalf("not ready: %+v", st)
	}
	t.Logf("Python %s ready in %s", st.Version, time.Since(start).Round(time.Second))
	if out, err := exec.Command("du", "-sh", filepath.Join(base, "pyenv")).Output(); err == nil {
		t.Logf("disk: %s", strings.TrimSpace(string(out)))
	}

	// Lo que escribiría la IA, con el python3 de bin/ primero en el PATH.
	script := `
import openpyxl, docx, pandas, matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
wb = openpyxl.Workbook(); ws = wb.active; ws.title = "Gastos"
ws.append(["Concepto", "Valor"]); ws.append(["Arriendo", 900]); ws.append(["Mercado", 300])
wb.save("gastos.xlsx")
wb = openpyxl.load_workbook("gastos.xlsx"); wb["Gastos"]["B3"] = 350; wb.save("gastos.xlsx")
df = pandas.read_excel("gastos.xlsx")
assert df["Valor"].tolist() == [900, 350], df
d = docx.Document(); d.add_heading("Resumen de gastos", level=1)
t = d.add_table(rows=1, cols=2); t.style = "Table Grid"
t.rows[0].cells[0].text, t.rows[0].cells[1].text = "Concepto", "Valor"
for c, v in df.itertuples(index=False):
    r = t.add_row().cells; r[0].text, r[1].text = c, str(v)
d.save("resumen.docx")
assert [p.text for p in docx.Document("resumen.docx").paragraphs][0] == "Resumen de gastos"
plt.bar(df["Concepto"], df["Valor"]); plt.savefig("gastos.png")
print("ok", df["Valor"].sum())
`
	cmd := exec.Command("/bin/sh", "-c", `python3 -c "$SCRIPT" && uvx --version && which python3`)
	cmd.Dir = work
	cmd.Env = append(append([]string{}, env...), e.Vars()...)
	cmd.Env = append(cmd.Env, "SCRIPT="+script, "PATH="+e.BinDir()+":/usr/bin:/bin:/usr/sbin:/sbin")
	out, err := cmd.CombinedOutput()
	t.Logf("output:\n%s", out)
	if err != nil || !strings.Contains(string(out), "ok 1250") || !strings.Contains(string(out), filepath.Join(e.BinDir(), "python3")) {
		t.Fatalf("script failed: %v", err)
	}
	// textutil (macOS) también abre el .docx: es un Word válido.
	if p, err := exec.LookPath("textutil"); err == nil {
		txt, err := exec.Command(p, "-convert", "txt", "-stdout", filepath.Join(work, "resumen.docx")).Output()
		if err != nil || !strings.Contains(string(txt), "Resumen de gastos") || !strings.Contains(string(txt), "Mercado") {
			t.Fatalf("textutil: %v %q", err, txt)
		}
	}
	if keep := os.Getenv("AGENTD_TEST_KEEP"); keep != "" {
		for _, f := range []string{"gastos.xlsx", "resumen.docx", "gastos.png"} {
			b, err := os.ReadFile(filepath.Join(work, f))
			if err == nil {
				err = os.WriteFile(filepath.Join(keep, f), b, 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("documents copied to %s", keep)
	}
}
