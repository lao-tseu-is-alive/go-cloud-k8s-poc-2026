package ooxml

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrRange is returned for a position or a selection that cannot be edited;
// the message says why.
var ErrRange = errors.New("this place cannot be edited")

// Splice replaces a byte range with new content.
type Splice struct {
	// Span is the replaced range; empty, it is an insertion point.
	Span
	// New is the content put in its place.
	New string
}

// Range designates text of an outline: a paragraph and positions in its text.
type Range struct {
	// Paragraph is an index in Outline.Paragraphs.
	Paragraph int
	// From is the position of the first character.
	From int
	// To is the position after the last one; equal to From, an insertion point.
	To int
}

// Empty reports whether the range is an insertion point.
func (r Range) Empty() bool { return r.From == r.To }

// Apply returns raw with the splices applied; insertions at one position are
// written in the order given, overlapping splices are an error.
func Apply(raw []byte, splices []Splice) ([]byte, error) {
	sorted := slices.Clone(splices)
	slices.SortStableFunc(sorted, func(a, b Splice) int { return cmp.Compare(a.Start, b.Start) })
	var out bytes.Buffer
	pos := 0
	for _, s := range sorted {
		if s.Start < pos || s.End < s.Start || s.End > len(raw) {
			return nil, fmt.Errorf("overlapping edits at byte %d", s.Start)
		}
		out.Write(raw[pos:s.Start])
		out.WriteString(s.New)
		pos = s.End
	}
	out.Write(raw[pos:])
	return out.Bytes(), nil
}

// Merge joins the splices of several edits of one part: the attribute two
// edits of the same text both need is written once.
func Merge(groups ...[]Splice) []Splice {
	seen := map[Splice]bool{}
	return slices.DeleteFunc(slices.Concat(groups...), func(s Splice) bool {
		if s.New != preserveAttr {
			return false
		}
		dup := seen[s]
		seen[s] = true
		return dup
	})
}

// covered returns the texts a selection touches, after checking it can be edited.
func (o *Outline) covered(r Range) (*Paragraph, []Segment, error) {
	para, err := o.editable(r)
	if err != nil {
		return nil, nil, err
	}
	var segs []Segment
	for _, s := range para.Segments {
		if s.From >= r.To || s.To <= r.From || s.From == s.To {
			continue
		}
		if s.Computed {
			return nil, nil, fmt.Errorf("%w: the selection touches a field computed by Word", ErrRange)
		}
		if !s.Editable {
			return nil, nil, fmt.Errorf("%w: the selection crosses a tab or a line break", ErrRange)
		}
		segs = append(segs, s)
	}
	if r.Empty() || len(segs) == 0 {
		return nil, nil, fmt.Errorf("%w: empty selection", ErrRange)
	}
	return para, segs, nil
}

// editable returns the paragraph of a range inside its text.
func (o *Outline) editable(r Range) (*Paragraph, error) {
	para, ok := o.Paragraph(r.Paragraph)
	if !ok {
		return nil, fmt.Errorf("%w: no paragraph %d", ErrRange, r.Paragraph)
	}
	if para.Alternate {
		return nil, fmt.Errorf("%w: it is in a floating text box", ErrRange)
	}
	length := 0
	if n := len(para.Segments); n > 0 {
		length = para.Segments[n-1].To
	}
	if r.From < 0 || r.To < r.From || r.To > length {
		return nil, fmt.Errorf("%w: it is outside the text of paragraph %d", ErrRange, r.Paragraph)
	}
	return para, nil
}

// ReplaceText puts value in place of a selection, with the formatting of the
// first replaced character.
func (o *Outline) ReplaceText(r Range, value string) ([]Splice, error) {
	_, segs, err := o.covered(r)
	if err != nil {
		return nil, err
	}
	var out []Splice
	for i, s := range segs {
		text := ""
		if i == 0 {
			text = o.encode(value)
		}
		// The edit may leave a space at an end of the text: keep it significant.
		if !s.Preserve {
			out = append(out, preserve(s))
		}
		from := o.rawOffset(s, max(r.From-s.From, 0))
		to := o.rawOffset(s, min(r.To, s.To)-s.From)
		out = append(out, Splice{Span{from, to}, text})
	}
	return Merge(out), nil
}

const preserveAttr = ` xml:space="preserve"`

// preserve keeps the leading and trailing spaces of a non-empty text.
func preserve(s Segment) Splice {
	at := s.Content.Start - 1 // before the ">" of the start tag
	return Splice{Span{at, at}, preserveAttr}
}

// uniqueAttributes are the identifiers Word expects to be unique in a part.
var uniqueAttributes = []string{"paraId", "textId"}

// RepeatRow replaces a model row by one copy per item, each with its own edits
// of the model row; every copy but the first drops the identifiers Word expects
// to be unique.
func (o *Outline) RepeatRow(row int, items [][]Splice) (Splice, error) {
	model := o.Rows[row]
	raw := o.Raw[model.Start:model.End]
	var rows strings.Builder
	for i, item := range items {
		local := make([]Splice, len(item))
		for j, s := range item {
			if s.Start < model.Start || s.End > model.End {
				return Splice{}, errors.New("an edit is outside the repeated row")
			}
			local[j] = Splice{Span{s.Start - model.Start, s.End - model.Start}, s.New}
		}
		copied, err := Apply(raw, local)
		if err != nil {
			return Splice{}, err
		}
		if i > 0 {
			copied = dropUniqueIDs(copied)
		}
		rows.Write(copied)
	}
	return Splice{model.Span, rows.String()}, nil
}
