package ooxml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

const (
	nsTransitional = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	nsStrict       = "http://purl.oclc.org/ooxml/wordprocessingml/main"

	// maxDepth bounds the nesting of elements.
	maxDepth = 256
)

// None is the index of an absent row, cell, table or paragraph.
const None = -1

// Span is a half-open byte range in a part.
type Span struct {
	// Start is the first byte.
	Start int
	// End is the byte after the last one.
	End int
}

// Segment is an element that gives characters to a paragraph: a text, or a tab
// or a break, which count as one character.
type Segment struct {
	// Span is the whole element.
	Span
	// Content is the character data between the tags of a text.
	Content Span
	// Editable is true for a text outside a field computed by Word.
	Editable bool
	// Computed is true inside a field such as the page number, which Word overwrites.
	Computed bool
	// Preserve is true when the element keeps its leading and trailing spaces.
	Preserve bool
	// Run is the index of the enclosing run in Paragraph.Runs.
	Run int
	// From is the position of its first character in Paragraph.Text.
	From int
	// To is the position after its last character.
	To int
}

// Run is a piece of a paragraph with one formatting (w:r).
type Run struct {
	// Span is the whole element.
	Span
	// Props is the raw formatting (w:rPr); empty when it has none.
	Props string
	// Body is what follows the formatting.
	Body Span
	// Parent identifies the enclosing element, equal for siblings.
	Parent int
}

// Paragraph is a w:p element.
type Paragraph struct {
	// Span is the whole element.
	Span
	// Text joins the characters of the segments.
	Text string
	// Segments are the elements holding the text, in order.
	Segments []Segment
	// Runs are the runs, in order.
	Runs []Run
	// Row is the innermost enclosing row in Outline.Rows, or None.
	Row int
	// Cell is the innermost enclosing cell in Outline.Cells, or None.
	Cell int
	// Alternate is true inside alternate content (a floating text box), written
	// twice in the file: it cannot be edited.
	Alternate bool
	// Fallback is true in the copy of alternate content meant for old readers.
	Fallback bool
	// Images is true when the paragraph holds a picture or a drawing.
	Images bool
	// Fixed is true in an area of fixed height, which clips a longer text.
	Fixed bool
	// MarkProps is the raw formatting of the paragraph mark; empty when it has none.
	MarkProps string
}

// Row is a table row (w:tr).
type Row struct {
	// Span is the whole element.
	Span
	// Table is the enclosing table in Outline.Tables.
	Table int
	// Exact is true for a row of fixed height.
	Exact bool
	// Paragraphs counts the paragraphs of the row's cells, those of its text
	// boxes included, those of a nested table left out.
	Paragraphs int
}

// Cell is a table cell (w:tc).
type Cell struct {
	// Span is the whole element.
	Span
	// Row is the enclosing row in Outline.Rows.
	Row int
	// Columns is the number of columns the cell spans.
	Columns int
}

// Table is a w:tbl element.
type Table struct {
	// Span is the whole element.
	Span
	// Cell is the cell holding a nested table, or None.
	Cell int
	// Fallback is true in the copy of alternate content meant for old readers.
	Fallback bool
}

// Control is a content control of Word (w:sdt).
type Control struct {
	// Span is the whole element.
	Span
	// Tag is the machine name of the control.
	Tag string
	// Content is what the control holds.
	Content Span
	// Placeholder is true when Word shows its prompt: the control is empty.
	Placeholder bool
	// Paragraph is the enclosing paragraph, or None around whole blocks.
	Paragraph int
	// From is the position of its first character in the paragraph.
	From int
	// To is the position after its last character.
	To int
}

// Outline is a WordprocessingML part with the byte positions of its elements.
type Outline struct {
	// Raw is the scanned part.
	Raw []byte
	// Prefix is the prefix of the main namespace, usually "w".
	Prefix string
	// Paragraphs are the paragraphs in document order, those of the tables included.
	Paragraphs []Paragraph
	// Tables are the tables in document order.
	Tables []Table
	// Rows are the rows of every table, in document order.
	Rows []Row
	// Cells are the cells of every row, in document order.
	Cells []Cell
	// Controls are the content controls in document order.
	Controls []Control
}

// EnclosingRows returns a row and the rows its table is nested in, innermost
// first; nothing for None.
func (o *Outline) EnclosingRows(row int) []int {
	var out []int
	for row != None {
		out = append(out, row)
		cell := o.Tables[o.Rows[row].Table].Cell
		if cell == None {
			break
		}
		row = o.Cells[cell].Row
	}
	return out
}

// Scan outlines a part; malformed XML and a document type declaration are ErrInvalid.
func Scan(raw []byte) (*Outline, error) {
	s := &scanner{out: &Outline{Raw: raw}}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		start := int(dec.InputOffset())
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		if err := s.token(tok, Span{start, int(dec.InputOffset())}); err != nil {
			return nil, err
		}
	}
	if len(s.stack) != 0 || s.out.Prefix == "" {
		return nil, fmt.Errorf("%w: incomplete XML", ErrInvalid)
	}
	return s.out, nil
}

// SampleRows lists the rows following model in its table that look like it
// (as many paragraphs): examples a repeated row replaces.
func (o *Outline) SampleRows(model int) []int {
	var out []int
	for i := model + 1; i < len(o.Rows); i++ {
		row := o.Rows[i]
		if row.Start >= o.Tables[o.Rows[model].Table].End {
			break
		}
		if row.Table != o.Rows[model].Table {
			continue // a row of a table nested in the row before
		}
		if row.Paragraphs != o.Rows[model].Paragraphs {
			break
		}
		out = append(out, i)
	}
	return out
}

// Paragraph returns the paragraph at index, or false when there is none.
func (o *Outline) Paragraph(index int) (*Paragraph, bool) {
	if index < 0 || index >= len(o.Paragraphs) {
		return nil, false
	}
	return &o.Paragraphs[index], true
}

// rawOffset converts a position inside a segment into a byte offset of the
// part; a character reference counts as one character.
func (o *Outline) rawOffset(seg Segment, runes int) int {
	pos := seg.Content.Start
	for ; runes > 0 && pos < seg.Content.End; runes-- {
		if o.Raw[pos] == '&' {
			pos += bytes.IndexByte(o.Raw[pos:], ';') + 1
			continue
		}
		_, size := utf8.DecodeRune(o.Raw[pos:])
		pos += size
	}
	return pos
}
