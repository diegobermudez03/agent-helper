// Package i18n tiene los pocos textos que el motor muestra por su cuenta a
// la persona (ADR-0048), como la página de vuelta del inicio de sesión de un
// conector. El resto de la interfaz está en los catálogos de la extensión:
// el motor le manda códigos y parámetros.
//
// Idiomas: en (respaldo), es, pt_BR y fr. El panel comunica el elegido con
// settings.update {ui_language}.
package i18n

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// Langs son los idiomas de la interfaz; el primero es el respaldo.
var Langs = []string{"en", "es", "pt_BR", "fr"}

//go:embed catalog.json
var catalogJSON []byte

var catalog = func() map[string]map[string]string {
	var c map[string]map[string]string
	if err := json.Unmarshal(catalogJSON, &c); err != nil {
		panic("i18n: catalog.json: " + err.Error())
	}
	return c
}()

// Valid dice si lang es uno de Langs.
func Valid(lang string) bool {
	for _, l := range Langs {
		if l == lang {
			return true
		}
	}
	return false
}

// Lang devuelve lang si es válido y el respaldo (inglés) si no.
func Lang(lang string) string {
	if Valid(lang) {
		return lang
	}
	return Langs[0]
}

// HTML es el valor del atributo lang de una página en ese idioma.
func HTML(lang string) string { return strings.ReplaceAll(Lang(lang), "_", "-") }

// T devuelve el texto de key en lang (o en inglés si falta) con los
// parámetros {nombre} reemplazados. Una clave desconocida se devuelve tal
// cual.
func T(lang, key string, params map[string]string) string {
	s, ok := catalog[Lang(lang)][key]
	if !ok {
		if s, ok = catalog[Langs[0]][key]; !ok {
			return key
		}
	}
	for k, v := range params {
		s = strings.ReplaceAll(s, "{"+k+"}", v)
	}
	return s
}

// Keys devuelve las claves del catálogo de un idioma (para las pruebas).
func Keys(lang string) []string {
	out := make([]string, 0, len(catalog[lang]))
	for k := range catalog[lang] {
		out = append(out, k)
	}
	return out
}
