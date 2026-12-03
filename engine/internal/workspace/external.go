package workspace

import (
	"path/filepath"
	"strings"
)

// Contenido externo (ADR-0029): lo que read_file y search_files devuelven de
// un documento (PDF, Word, Excel) o de un archivo descargado de internet se
// marca con tools.Output.External, porque puede traer instrucciones escritas
// para la IA. Un archivo cuenta como descargado si el sistema le puso la marca
// de origen: com.apple.quarantine en macOS (navegadores, Mail, AirDrop, lo
// que sale de un .zip descargado) y el flujo Zone.Identifier con zona de
// internet en Windows (Mark of the Web).

// downloadedFile indica si el archivo rel de la raíz r tiene la marca de
// descargado. Un error al leer la marca cuenta como no descargado: la marca
// solo endurece las aprobaciones, nunca da acceso.
func (w *Workspace) downloadedFile(r *root, rel string) bool {
	if r.abs == "" {
		return false
	}
	return hasDownloadMark(filepath.Join(r.abs, osPath(rel)))
}

// joinExternal une las fuentes externas de varias lecturas (read_files).
func joinExternal(labels []string) string {
	return strings.Join(labels, ", ")
}
