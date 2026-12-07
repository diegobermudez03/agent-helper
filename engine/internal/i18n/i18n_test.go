package i18n

import (
	"regexp"
	"sort"
	"testing"
)

// Cada idioma tiene las mismas claves que el inglés, con los mismos
// parámetros.
func TestCatalogComplete(t *testing.T) {
	param := regexp.MustCompile(`\{\w+\}`)
	en := Keys("en")
	sort.Strings(en)
	for _, lang := range Langs[1:] {
		if got := len(Keys(lang)); got != len(en) {
			t.Errorf("%s: %d keys, en has %d", lang, got, len(en))
		}
		for _, k := range en {
			s, ok := catalog[lang][k]
			if !ok {
				t.Errorf("%s: missing %s", lang, k)
				continue
			}
			a, b := param.FindAllString(catalog["en"][k], -1), param.FindAllString(s, -1)
			sort.Strings(a)
			sort.Strings(b)
			if len(a) != len(b) || (len(a) > 0 && a[0] != b[0]) {
				t.Errorf("%s %s: params %v, en has %v", lang, k, b, a)
			}
		}
	}
}

func TestT(t *testing.T) {
	if got := T("es", "oauth_ok_title", map[string]string{"name": "GitHub"}); got != "Listo: GitHub está conectado" {
		t.Errorf("es: %q", got)
	}
	if got := T("", "oauth_ok_title", map[string]string{"name": "GitHub"}); got != "Done: GitHub is connected" {
		t.Errorf("fallback: %q", got)
	}
	if got := T("de", "oauth_invalid_title", nil); got != "Invalid link" {
		t.Errorf("unknown lang: %q", got)
	}
	if got := T("fr", "nope", nil); got != "nope" {
		t.Errorf("unknown key: %q", got)
	}
	if HTML("pt_BR") != "pt-BR" || HTML("xx") != "en" {
		t.Error("HTML lang")
	}
}
