//go:build !windows

package workspace

// checkOSPath comprueba lo que es propio de cada sistema; fuera de Windows,
// nada.
func checkOSPath(string) error { return nil }

// longRel devuelve la ruta tal cual: solo Windows tiene nombres cortos.
func longRel(_ string, rel string) string { return rel }
