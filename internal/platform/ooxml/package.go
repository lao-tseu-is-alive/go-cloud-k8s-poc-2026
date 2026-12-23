package ooxml

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Limits of an archive, so that a crafted one cannot exhaust the memory.
const (
	maxEntries   = 2000
	maxPartSize  = 32 << 20
	maxTotalSize = 128 << 20
)

const (
	// DocumentPart is the main part of a document, its body.
	DocumentPart = "word/document.xml"

	contentTypesPart = "[Content_Types].xml"
	// mainContentType is the type of the body of a DOCX: a template (DOTX) or a
	// document with macros (DOCM) declares another one.
	mainContentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
)

// ErrInvalid is returned for a file that is not a DOCX this package accepts;
// the message says why.
var ErrInvalid = errors.New("invalid Word document")

// Package is an open DOCX with the parts replaced so far.
type Package struct {
	zr      *zip.Reader
	parts   map[string][]byte
	changed map[string][]byte
}

// Open reads a DOCX held in memory. It refuses (ErrInvalid) anything else: an
// archive above the limits, with a duplicated entry, with macros, or without a body.
func Open(data []byte) (*Package, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: not a DOCX file", ErrInvalid)
	}
	if len(zr.File) > maxEntries {
		return nil, fmt.Errorf("%w: too many entries", ErrInvalid)
	}
	p := &Package{zr: zr, parts: make(map[string][]byte, len(zr.File)), changed: map[string][]byte{}}
	total := 0
	for _, f := range zr.File {
		if _, dup := p.parts[f.Name]; dup {
			return nil, fmt.Errorf("%w: duplicated entry %q", ErrInvalid, f.Name)
		}
		content, err := readEntry(f, min(maxPartSize, maxTotalSize-total))
		if err != nil {
			return nil, err
		}
		total += len(content)
		p.parts[f.Name] = content
	}
	if _, ok := p.parts[DocumentPart]; !ok || !bytes.Contains(p.parts[contentTypesPart], []byte(mainContentType)) {
		return nil, fmt.Errorf("%w: not a DOCX file (a template or a document with macros is not accepted)", ErrInvalid)
	}
	return p, nil
}

// readEntry decompresses an entry of at most limit bytes.
func readEntry(f *zip.File, limit int) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: entry %q: %w", ErrInvalid, f.Name, err)
	}
	defer func() { _ = rc.Close() }()
	content, err := io.ReadAll(io.LimitReader(rc, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("%w: entry %q: %w", ErrInvalid, f.Name, err)
	}
	if len(content) > limit {
		return nil, fmt.Errorf("%w: too large once decompressed", ErrInvalid)
	}
	return content, nil
}

// TextParts lists the parts holding text a reader sees: the body, the headers
// and the footers, in archive order.
func (p *Package) TextParts() []string {
	var names []string
	for _, f := range p.zr.File {
		if f.Name == DocumentPart || strings.HasSuffix(f.Name, ".xml") &&
			(strings.HasPrefix(f.Name, "word/header") || strings.HasPrefix(f.Name, "word/footer")) {
			names = append(names, f.Name)
		}
	}
	return names
}

// Outline scans the current content of a part; an unknown part is ErrInvalid.
func (p *Package) Outline(name string) (*Outline, error) {
	raw, ok := p.changed[name]
	if !ok {
		raw, ok = p.parts[name]
	}
	if !ok {
		return nil, fmt.Errorf("%w: no part %q", ErrInvalid, name)
	}
	o, err := Scan(raw)
	if err != nil {
		return nil, fmt.Errorf("part %q: %w", name, err)
	}
	return o, nil
}

// Edit applies splices, computed on the current outline of a part, to that part.
func (p *Package) Edit(name string, outline *Outline, splices []Splice) error {
	if len(splices) == 0 {
		return nil
	}
	content, err := Apply(outline.Raw, splices)
	if err != nil {
		return fmt.Errorf("part %q: %w", name, err)
	}
	p.changed[name] = content
	return nil
}

// Replace substitutes old by new everywhere in a part; a missing part is left
// alone. It serves settings and styles, never the text of the letter.
func (p *Package) Replace(name, old, new string) {
	raw, ok := p.parts[name]
	if changed, done := p.changed[name]; done {
		raw = changed
	}
	if ok && bytes.Contains(raw, []byte(old)) {
		p.changed[name] = bytes.ReplaceAll(raw, []byte(old), []byte(new))
	}
}

// Bytes writes the archive. An unchanged entry keeps its compressed bytes and
// its header.
func (p *Package) Bytes() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range p.zr.File {
		if err := p.writeEntry(zw, f); err != nil {
			return nil, fmt.Errorf("write DOCX entry %q: %w", f.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("write DOCX: %w", err)
	}
	return buf.Bytes(), nil
}

// writeEntry copies an entry, or writes its new content.
func (p *Package) writeEntry(zw *zip.Writer, f *zip.File) error {
	content, ok := p.changed[f.Name]
	if !ok {
		return zw.Copy(f)
	}
	w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method, Modified: f.Modified})
	if err != nil {
		return err
	}
	_, err = w.Write(content)
	return err
}

// harmlessExternal are the kinds of relationships to the outside a letter may
// hold: a link the reader clicks, and the template Word created it from.
var harmlessExternal = []string{"hyperlink", "attachedTemplate"}

// ExternalContent returns the kind of the first relationship that makes a
// reader fetch content from outside the file (a linked image or object, a
// sub-document), or "". A converter opening such a file would call an address
// chosen by whoever wrote it.
func (p *Package) ExternalContent() (string, error) {
	for name, raw := range p.parts {
		if !strings.HasSuffix(name, ".rels") {
			continue
		}
		kinds, err := externalKinds(raw)
		if err != nil {
			return "", fmt.Errorf("part %q: %w", name, err)
		}
		for _, kind := range kinds {
			if !slices.Contains(harmlessExternal, kind) {
				return kind, nil
			}
		}
	}
	return "", nil
}
