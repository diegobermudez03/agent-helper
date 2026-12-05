package enginelink

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
)

// En macOS el motor se lanza como trabajo de launchd, no como hijo del
// cliente (ADR-0032). Un proceso que desciende de Chrome hereda su marca de
// cuarentena: todo archivo que escriba (el motor, sus comandos, uv) lleva
// com.apple.quarantine, y macOS mata con SIGKILL un binario firmado ad hoc
// que la tenga (el Python que descarga uv, lo que compile la IA). Un trabajo
// de launchd no desciende del cliente y escribe sin marca, como una terminal.

// LabelPrefix empieza la etiqueta de launchd de cada motor; la sigue un
// resumen de su directorio, así que cada directorio tiene su trabajo.
const LabelPrefix = "dev.agenthelper.agentd."

// PlistName es el archivo del trabajo dentro del directorio del motor.
const PlistName = "agentd.plist"

const launchctl = "/bin/launchctl"

func start(bin, dir, launcher string) (*launch, error) {
	switch launcher {
	case "direct":
		return launchDirect(bin, dir)
	case "", "launchd":
	default:
		return nil, fmt.Errorf("unknown launcher %q (want launchd or direct)", launcher)
	}
	if _, err := os.Stat(bin); err != nil {
		return nil, fmt.Errorf("start %s: %w", bin, err)
	}
	logPath, err := prepareDir(dir)
	if err != nil {
		return nil, err
	}
	j, err := newJob(bin, dir, logPath)
	if err == nil {
		err = j.ensure()
	}
	if err != nil {
		// Sin sesión gráfica (ssh) launchd no acepta trabajos de usuario: se
		// lanza como antes, con la marca de cuarentena si el cliente la tiene.
		l, derr := launchDirect(bin, dir)
		if derr != nil {
			return nil, derr
		}
		l.via = "direct (launchd: " + err.Error() + ")"
		return l, nil
	}
	return &launch{job: j, via: "launchd", logPath: logPath}, nil
}

// JobLabel es la etiqueta de launchd del motor de dir.
func JobLabel(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	sum := sha256.Sum256([]byte(dir))
	return LabelPrefix + hex.EncodeToString(sum[:8])
}

// UnloadJob descarga el trabajo de launchd del motor de dir, si está
// cargado. Lo usan las pruebas al terminar: matar el proceso no basta, y el
// trabajo de una carpeta temporal quedaría registrado.
func UnloadJob(dir string) {
	_ = exec.Command(launchctl, "bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+JobLabel(dir)).Run()
}

type job struct {
	label, domain, plist string
	body                 []byte
	// started dice si este cliente cargó el trabajo alguna vez.
	started  bool
	lastPoll time.Time
}

func newJob(bin, dir, logPath string) (*job, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	var env []string
	for _, kv := range command.FilterEnv(os.Environ()) {
		// Lo que launchd o Chrome ponen para su propio proceso no es del motor.
		if strings.HasPrefix(kv, "XPC_") || strings.HasPrefix(kv, "__CF") {
			continue
		}
		env = append(env, kv)
	}
	return &job{
		label:  JobLabel(abs),
		domain: "gui/" + strconv.Itoa(os.Getuid()),
		plist:  filepath.Join(abs, PlistName),
		body:   plist(JobLabel(abs), []string{bin, "serve", "--dir", abs}, env, logPath),
	}, nil
}

// plist escribe el trabajo: sin KeepAlive (si el motor sale, sale; el
// siguiente cliente lo vuelve a cargar) y sin matar el grupo de procesos al
// salir, como el setsid del lanzamiento directo.
func plist(label string, args, env []string, logPath string) []byte {
	var b bytes.Buffer
	str := func(s string) {
		b.WriteString("<string>")
		xml.EscapeText(&b, []byte(s))
		b.WriteString("</string>")
	}
	key := func(k string) { b.WriteString("<key>" + k + "</key>") }
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
`)
	key("Label")
	str(label)
	b.WriteString("\n")
	key("ProgramArguments")
	b.WriteString("<array>")
	for _, a := range args {
		str(a)
	}
	b.WriteString("</array>\n")
	key("EnvironmentVariables")
	b.WriteString("<dict>")
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		b.WriteString("<key>")
		xml.EscapeText(&b, []byte(k))
		b.WriteString("</key>")
		str(v)
	}
	b.WriteString("</dict>\n")
	key("StandardOutPath")
	str(logPath)
	key("StandardErrorPath")
	str(logPath)
	b.WriteString("\n")
	key("RunAtLoad")
	b.WriteString("<true/>")
	key("KeepAlive")
	b.WriteString("<false/>")
	key("AbandonProcessGroup")
	b.WriteString("<true/>\n</dict></plist>\n")
	return b.Bytes()
}

type jobEntry struct {
	pid    int // 0 si no corre
	status int // último código de salida (negativo: señal)
}

// listJobs lee "launchctl list": PID, último estado y etiqueta por línea.
func listJobs() (map[string]jobEntry, error) {
	out, err := exec.Command(launchctl, "list").Output()
	if err != nil {
		return nil, fmt.Errorf("launchctl list: %w", err)
	}
	return parseList(string(out)), nil
}

func parseList(out string) map[string]jobEntry {
	m := map[string]jobEntry{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || !strings.HasPrefix(f[2], LabelPrefix) {
			continue
		}
		var e jobEntry
		if f[0] != "-" {
			e.pid, _ = strconv.Atoi(f[0])
		}
		e.status, _ = strconv.Atoi(f[1])
		m[f[2]] = e
	}
	return m
}

func (j *job) bootout(label string) {
	_ = exec.Command(launchctl, "bootout", j.domain+"/"+label).Run()
}

// ensure deja el trabajo corriendo: si ya corre no hace nada; si quedó
// cargado tras salir, lo descarga y lo vuelve a cargar con el plist de ahora.
func (j *job) ensure() error {
	jobs, err := listJobs()
	if err != nil {
		return err
	}
	// Los trabajos de otros directorios que ya salieron (pruebas, carpetas
	// borradas) se descargan: el siguiente cliente de ese directorio los
	// vuelve a cargar.
	for label, e := range jobs {
		if label != j.label && e.pid == 0 {
			j.bootout(label)
		}
	}
	if e, ok := jobs[j.label]; ok {
		if e.pid > 0 {
			return nil
		}
		j.bootout(j.label)
	}
	if err := os.WriteFile(j.plist, j.body, 0o600); err != nil {
		return err
	}
	out, err := exec.Command(launchctl, "bootstrap", j.domain, j.plist).CombinedOutput()
	if err != nil {
		// Otro cliente lo cargó a la vez: launchd no carga dos con la misma
		// etiqueta, así que se espera a ese.
		if jobs, lerr := listJobs(); lerr == nil {
			if _, ok := jobs[j.label]; ok {
				return nil
			}
		}
		return fmt.Errorf("launchctl bootstrap: %v: %s", err, strings.TrimSpace(string(out)))
	}
	j.started = true
	return nil
}

// launched dice si el motor que respondió con pid es el trabajo que cargó
// este cliente.
func (j *job) launched(pid int) bool {
	if !j.started {
		return false
	}
	jobs, err := listJobs()
	return err == nil && jobs[j.label].pid == pid
}

// poll vigila el trabajo mientras el motor no responde: si salió con un
// error, lo informa; si salió porque otro motor tenía el directorio (o el
// anterior se estaba cerrando), lo vuelve a cargar.
func (j *job) poll() error {
	if time.Since(j.lastPoll) < 250*time.Millisecond {
		return nil
	}
	j.lastPoll = time.Now()
	jobs, err := listJobs()
	if err != nil {
		return nil
	}
	e, ok := jobs[j.label]
	if ok && e.pid > 0 {
		return nil
	}
	if ok && j.started && e.status != 0 && e.status != exitRunning {
		return errors.New("agentd exited before answering (exit status " + strconv.Itoa(e.status) + ")")
	}
	return j.ensure()
}
