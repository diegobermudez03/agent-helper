package doctext

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strings"
)

// ooxml es un paquete de Office Open XML (DOCX, XLSX): un zip con partes XML
// enlazadas por relaciones.
type ooxml struct {
	z     *zip.Reader
	kind  Kind
	parts map[string]*zip.File
}

func openOOXML(kind Kind, data []byte) (*ooxml, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errorf(CodeDamaged, "not a valid %s file (%v); it may be damaged or an older format", kind.Label(), err)
	}
	o := &ooxml{z: z, kind: kind, parts: map[string]*zip.File{}}
	for _, f := range z.File {
		o.parts[strings.TrimPrefix(f.Name, "/")] = f
	}
	if _, ok := o.parts["EncryptionInfo"]; ok {
		return nil, errorf(CodeEncrypted, "the %s file is protected with a password; ask the user for a copy without protection", kind.Label())
	}
	return o, nil
}

// has indica si existe la parte.
func (o *ooxml) has(name string) bool { _, ok := o.parts[name]; return ok }

// open abre una parte con el tope MaxPartBytes de datos descomprimidos.
func (o *ooxml) open(name string) (io.ReadCloser, error) {
	f, ok := o.parts[name]
	if !ok {
		return nil, errorf(CodeDamaged, "the %s file has no %s; it may be damaged", o.kind.Label(), name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, errorf(CodeDamaged, "could not open %s inside the %s file (%v)", name, o.kind.Label(), err)
	}
	return &limitedPart{r: io.LimitReader(rc, MaxPartBytes+1), c: rc, name: name, kind: o.kind}, nil
}

type limitedPart struct {
	r    io.Reader
	c    io.Closer
	n    int64
	name string
	kind Kind
}

var errPartTooLarge = errors.New("part too large")

func (p *limitedPart) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.n += int64(n)
	if p.n > MaxPartBytes {
		return n, errPartTooLarge
	}
	return n, err
}

func (p *limitedPart) Close() error { return p.c.Close() }

// decoder crea un lector XML tolerante sobre una parte.
func (o *ooxml) decoder(name string) (*xml.Decoder, io.Closer, error) {
	rc, err := o.open(name)
	if err != nil {
		return nil, nil, err
	}
	d := xml.NewDecoder(rc)
	d.Strict = false
	return d, rc, nil
}

// xmlErr traduce un error al recorrer una parte.
func (o *ooxml) xmlErr(name string, err error) error {
	if errors.Is(err, errPartTooLarge) {
		return errorf(CodeTooLarge, "%s inside the %s file is larger than %d bytes uncompressed", name, o.kind.Label(), MaxPartBytes)
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return errorf(CodeDamaged, "could not read %s inside the %s file (%v); it may be damaged", name, o.kind.Label(), err)
}

// relationship es una entrada de un archivo .rels.
type relationship struct {
	ID         string `xml:"Id,attr"`
	Type       string `xml:"Type,attr"`
	Target     string `xml:"Target,attr"`
	TargetMode string `xml:"TargetMode,attr"`
}

// rels lee las relaciones de una parte ("" = las del paquete) y devuelve sus
// destinos ya resueltos como nombres de parte.
func (o *ooxml) rels(part string) ([]relationship, error) {
	dir, file := path.Split(part)
	name := dir + "_rels/" + file + ".rels"
	if !o.has(name) {
		return nil, nil
	}
	d, c, err := o.decoder(name)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var doc struct {
		Rels []relationship `xml:"Relationship"`
	}
	if err := d.Decode(&doc); err != nil {
		return nil, o.xmlErr(name, err)
	}
	for i := range doc.Rels {
		t := doc.Rels[i].Target
		if doc.Rels[i].TargetMode == "External" {
			continue
		}
		if strings.HasPrefix(t, "/") {
			t = strings.TrimPrefix(t, "/")
		} else {
			t = path.Join(dir, t)
		}
		doc.Rels[i].Target = t
	}
	return doc.Rels, nil
}

// mainPart busca la parte principal (officeDocument) del paquete, o fallback.
func (o *ooxml) mainPart(fallback string) string {
	rels, _ := o.rels("")
	for _, r := range rels {
		if strings.HasSuffix(r.Type, "/officeDocument") && o.has(r.Target) {
			return r.Target
		}
	}
	return fallback
}

// relTarget busca en rels el destino de un tipo de relación.
func relTarget(rels []relationship, typeSuffix string) string {
	for _, r := range rels {
		if strings.HasSuffix(r.Type, typeSuffix) {
			return r.Target
		}
	}
	return ""
}

func attr(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}
