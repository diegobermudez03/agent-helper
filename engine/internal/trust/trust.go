// Package trust decide qué comandos de terminal admiten una regla de
// confianza y cuándo un comando coincide con una (TASK-053, ADR-0021).
//
// Una regla es el comando exacto o su prefijo de programa y subcomando
// ("go test", "npm run test"), en una carpeta. Nunca un comodín libre. Los
// comandos se comparan tras normalizar los espacios; la shell no se
// interpreta: ante la duda, el comando no admite regla o no coincide.
package trust

import (
	"path"
	"regexp"
	"strings"
)

// Tipos de regla.
const (
	Exact  = "exact"  // el comando tal cual
	Prefix = "prefix" // el programa y su subcomando, con cualquier argumento
)

// Motivos por los que un comando no admite regla.
const (
	WhySudo     = "sudo"     // pide privilegios (sudo, doas, su)
	WhyShell    = "shell"    // pasa texto a una shell por una tubería
	WhyRedirect = "redirect" // escribe con > fuera de la carpeta
)

// Options dice qué reglas admite un comando.
type Options struct {
	// Exact es el comando normalizado; vacío si no admite regla.
	Exact string
	// Prefix es el programa y su subcomando; vacío si solo admite la exacta.
	Prefix string
	// Why es por qué no admite regla (WhySudo…); vacío si admite.
	Why string
}

// Normalize deja el comando en una línea con un espacio entre palabras.
func Normalize(cmd string) string {
	return strings.Join(strings.Fields(cmd), " ")
}

// For dice qué reglas admite cmd.
func For(cmd string) Options {
	norm := Normalize(cmd)
	if norm == "" {
		return Options{}
	}
	if why := refuse(cmd); why != "" {
		return Options{Why: why}
	}
	return Options{Exact: norm, Prefix: prefixOf(cmd)}
}

// Matches dice si cmd coincide con la regla (match, pattern). La carpeta se
// compara aparte.
func Matches(match, pattern, cmd string) bool {
	o := For(cmd)
	if o.Exact == "" || pattern == "" {
		return false
	}
	switch match {
	case Exact:
		return o.Exact == pattern
	case Prefix:
		// Solo comandos simples: sin ;, &&, |, redirecciones, $(…) ni
		// comillas invertidas, para que "go test ./...; rm -rf ~" no pase
		// por "go test".
		return plain(cmd) && (o.Exact == pattern || strings.HasPrefix(o.Exact, pattern+" "))
	}
	return false
}

// specials son los caracteres con los que la shell encadena, redirige o
// sustituye. Un comando que los lleve no tiene prefijo ni coincide con uno.
const specials = ";&|<>`$()\\\n\r"

func plain(cmd string) bool { return !strings.ContainsAny(cmd, specials) }

// wordLike es un subcomando: letras, números y . _ : @ + - (sin empezar por
// "-" ni llevar "/").
var wordLike = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:@+-]*$`)

// noPrefix son programas cuyo "subcomando" sería un archivo o otro programa:
// un prefijo con ellos permitiría casi cualquier cosa. Solo admiten la regla
// exacta.
var noPrefix = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "fish": true, "csh": true, "tcsh": true,
	"sudo": true, "doas": true, "su": true, "env": true, "nohup": true, "time": true, "command": true,
	"builtin": true, "exec": true, "eval": true, "source": true, "xargs": true, "nice": true, "timeout": true,
	"watch": true, "rm": true, "rmdir": true, "mv": true, "cp": true, "dd": true, "chmod": true, "chown": true,
	"chgrp": true, "ln": true, "kill": true, "pkill": true, "killall": true, "curl": true, "wget": true,
	"ssh": true, "scp": true, "sftp": true, "rsync": true, "find": true, "open": true, "osascript": true,
	"launchctl": true, "security": true, "defaults": true, "diskutil": true, "shutdown": true, "reboot": true,
	"cmd": true, "powershell": true, "pwsh": true,
}

// prefixOf es el programa y su subcomando ("go test", "npm run test"), o ""
// si el comando no tiene uno claro.
func prefixOf(cmd string) string {
	if !plain(cmd) {
		return ""
	}
	w := strings.Fields(cmd)
	if len(w) < 2 || strings.Contains(w[0], "=") || noPrefix[strings.ToLower(path.Base(w[0]))] || !wordLike.MatchString(w[1]) {
		return ""
	}
	n := 2
	if (w[1] == "run" || w[1] == "exec") && len(w) > 2 && wordLike.MatchString(w[2]) {
		n = 3 // npm run test, pnpm exec vitest
	}
	return strings.Join(w[:n], " ")
}

// shells son los programas que no pueden recibir texto por una tubería en un
// comando con regla.
var shells = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "fish": true, "csh": true, "tcsh": true,
	"sudo": true, "eval": true, "source": true, "python": true, "python3": true, "node": true, "perl": true,
	"ruby": true, "osascript": true, "pwsh": true, "powershell": true,
}

var privileged = map[string]bool{"sudo": true, "doas": true, "su": true, "pkexec": true, "runas": true}

// refuse dice por qué un comando no admite ninguna regla.
func refuse(cmd string) string {
	toks := lex(cmd)
	for i, t := range toks {
		if !t.op {
			if privileged[strings.ToLower(path.Base(t.s))] {
				return WhySudo
			}
			continue
		}
		next := ""
		if i+1 < len(toks) && !toks[i+1].op {
			next = toks[i+1].s
		}
		switch t.s {
		case "|", "|&":
			if shells[strings.ToLower(path.Base(next))] {
				return WhyShell
			}
		case ">", ">>", ">|", "&>", "&>>":
			if !insideTarget(next) {
				return WhyRedirect
			}
		case ">&":
			if next != "" && strings.Trim(next, "0123456789-") != "" && !insideTarget(next) {
				return WhyRedirect
			}
		}
	}
	return ""
}

// insideTarget dice si el destino de una redirección queda en la carpeta del
// comando: una ruta relativa sin "..", "~" ni variables, o /dev/null.
func insideTarget(t string) bool {
	t = strings.Trim(t, `"'`)
	if t == "/dev/null" {
		return true
	}
	if t == "" || strings.HasPrefix(t, "/") || strings.HasPrefix(t, "~") || strings.ContainsAny(t, "$`\\") {
		return false
	}
	for _, part := range strings.Split(t, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

type token struct {
	s  string
	op bool
}

// ops son los operadores que reconoce lex, de más largo a más corto.
var ops = []string{"&>>", "&&", "&>", "||", "|&", ">>", ">&", ">|", "<<", "|", "&", ";", "(", ")", "<", ">"}

// lex parte el comando en palabras y operadores sin interpretar comillas: un
// operador entre comillas cuenta igual (más reglas rechazadas, nunca menos).
func lex(cmd string) []token {
	var out []token
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			out = append(out, token{s: word.String()})
			word.Reset()
		}
	}
outer:
	for i := 0; i < len(cmd); {
		c := cmd[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			flush()
			i++
			continue
		}
		for _, op := range ops {
			if strings.HasPrefix(cmd[i:], op) {
				flush()
				out = append(out, token{s: op, op: true})
				i += len(op)
				continue outer
			}
		}
		word.WriteByte(c)
		i++
	}
	flush()
	return out
}
