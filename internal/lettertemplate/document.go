package lettertemplate

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml"
)

// firstControlID starts the numbers of the content controls the server adds,
// away from the small ones a letter may already use.
const firstControlID = 710_000

// maxPlacements bounds the fields placed in one letter.
const maxPlacements = 300

// Placement is a field put on a piece of the letter: on a selection it
// replaces it, on an insertion point it adds to the text.
type Placement struct {
	// FieldCode is a code of the catalogue, never a list itself.
	FieldCode string
	// Part is the part of the letter: the body, a header or a footer.
	Part string
	// Range is where in that part.
	Range ooxml.Range
}

// Letter is a letter being prepared: its content without field, and the fields
// it came with when it was already a template.
type Letter struct {
	// Parts are the body, the headers and the footers.
	Parts []LetterPart
	// Placements are the fields found, at positions valid in Parts.
	Placements []Placement
}

// LetterPart is a part of a letter with its outline.
type LetterPart struct {
	// Name is the name used by Placement.Part.
	Name string
	// Outline is its content.
	Outline *ooxml.Outline
}

// invalid makes an unusable letter or place the caller's error; anything else
// is returned unchanged.
func invalid(err error) error {
	if errors.Is(err, ooxml.ErrInvalid) || errors.Is(err, ooxml.ErrRange) {
		return fmt.Errorf("%w: %w", apperr.ErrInvalidInput, err)
	}
	return err
}

// openLetter opens a letter and outlines its parts; one that would make a
// converter fetch content from outside is refused.
func openLetter(docx []byte) (*ooxml.Package, []LetterPart, error) {
	pkg, err := ooxml.Open(docx)
	if err != nil {
		return nil, nil, invalid(err)
	}
	kind, err := pkg.ExternalContent()
	if err != nil {
		return nil, nil, invalid(err)
	}
	if kind != "" {
		return nil, nil, fmt.Errorf("%w: the letter links to content outside the file (%s): embed it in the letter", apperr.ErrInvalidInput, kind)
	}
	parts, err := outlines(pkg)
	return pkg, parts, err
}

// outlines scans the text parts of a letter.
func outlines(pkg *ooxml.Package) ([]LetterPart, error) {
	var parts []LetterPart
	for _, name := range pkg.TextParts() {
		outline, err := pkg.Outline(name)
		if err != nil {
			return nil, invalid(err)
		}
		parts = append(parts, LetterPart{name, outline})
	}
	return parts, nil
}

// readLetter reads a letter, or a template edited in Word: the content
// controls of the catalogue's fields become placements and are removed, which
// moves no text.
func readLetter(docx []byte) (*ooxml.Package, *Letter, error) {
	pkg, parts, err := openLetter(docx)
	if err != nil {
		return nil, nil, err
	}
	placements, err := findPlacements(parts)
	if err != nil {
		return nil, nil, err
	}
	if len(placements) > 0 {
		if err := unwrap(pkg, parts); err != nil {
			return nil, nil, err
		}
		if parts, err = outlines(pkg); err != nil {
			return nil, nil, err
		}
	}
	return pkg, &Letter{Parts: parts, Placements: placements}, nil
}

// findPlacements locates the controls of the catalogue's fields.
func findPlacements(parts []LetterPart) ([]Placement, error) {
	var out []Placement
	for _, part := range parts {
		for _, c := range part.Outline.Controls {
			if !isField(c.Tag) {
				continue // a control of the letter itself
			}
			if c.Paragraph == ooxml.None || c.From == c.To || c.Placeholder {
				return nil, fmt.Errorf("%w: the field %s was emptied, or moved out of a paragraph, in Word", apperr.ErrInvalidInput, c.Tag)
			}
			out = append(out, Placement{c.Tag, part.Name, ooxml.Range{Paragraph: c.Paragraph, From: c.From, To: c.To}})
		}
	}
	return out, nil
}

// unwrap removes the controls of the catalogue's fields.
func unwrap(pkg *ooxml.Package, parts []LetterPart) error {
	for _, part := range parts {
		if err := pkg.Edit(part.Name, part.Outline, part.Outline.UnwrapControls(isField)); err != nil {
			return err
		}
	}
	return nil
}

// prepare puts the placements in a letter without field and returns the
// working copy of the template.
func prepare(pkg *ooxml.Package, letter *Letter, placements []Placement) ([]byte, error) {
	if len(placements) == 0 || len(placements) > maxPlacements {
		return nil, fmt.Errorf("%w: a template needs 1 to %d fields", apperr.ErrInvalidInput, maxPlacements)
	}
	sorted := slices.SortedStableFunc(slices.Values(placements), comparePlacements)
	if err := checkPlacements(letter.Parts, sorted); err != nil {
		return nil, err
	}
	id := firstControlID
	for _, part := range letter.Parts {
		var edits [][]ooxml.Splice
		for _, p := range sorted {
			if p.Part != part.Name {
				continue
			}
			splices, err := place(part.Outline, p, id)
			if err != nil {
				return nil, fmt.Errorf("field %s: %w", p.FieldCode, invalid(err))
			}
			edits = append(edits, splices)
			id++
		}
		if err := pkg.Edit(part.Name, part.Outline, ooxml.Merge(edits...)); err != nil {
			return nil, err
		}
	}
	docx, err := pkg.Bytes()
	if err != nil {
		return nil, err
	}
	return docx, checkPrepared(docx, len(placements))
}

// comparePlacements sorts in document order: controls side by side then close
// before the next opens, an insertion coming before a selection.
func comparePlacements(a, b Placement) int {
	return cmp.Or(cmp.Compare(a.Part, b.Part), cmp.Compare(a.Range.Paragraph, b.Range.Paragraph),
		cmp.Compare(a.Range.From, b.Range.From), cmp.Compare(a.Range.To, b.Range.To))
}

// place adds the control of a placement. On an insertion point the control
// shows the field's name: an empty one would be lost in Word.
func place(o *ooxml.Outline, p Placement, id int) ([]ooxml.Splice, error) {
	field, _ := findField(p.FieldCode)
	spec := ooxml.ControlSpec{Tag: field.Code, Title: field.Label, ID: id}
	if p.Range.Empty() {
		return o.InsertControl(p.Range, spec, "["+field.Label+"]")
	}
	return o.WrapControl(p.Range, spec)
}

// checkPrepared reads the working copy back: every field must be found again.
func checkPrepared(docx []byte, want int) error {
	_, parts, err := openLetter(docx)
	if err != nil {
		return fmt.Errorf("read the prepared template back: %w", err)
	}
	found, err := findPlacements(parts)
	if err != nil {
		return err
	}
	if len(found) != want {
		return fmt.Errorf("prepared template: %d fields found, %d placed", len(found), want)
	}
	return nil
}

// checkPlacements checks the fields, that none overlap and that the columns of
// each list are on one row of a table.
func checkPlacements(parts []LetterPart, sorted []Placement) error {
	for i, p := range sorted {
		if !isField(p.FieldCode) {
			return fmt.Errorf("%w: %q is not a field that can be placed", apperr.ErrInvalidInput, p.FieldCode)
		}
		if outlineOf(parts, p.Part) == nil {
			return fmt.Errorf("%w: the letter has no part %q", apperr.ErrInvalidInput, p.Part)
		}
		if i > 0 && overlap(sorted[i-1], p) {
			return fmt.Errorf("%w: the fields %s and %s overlap", apperr.ErrInvalidInput, sorted[i-1].FieldCode, p.FieldCode)
		}
	}
	_, err := findRepeats(parts, sorted)
	return err
}

// overlap reports whether b, sorted after a, starts inside it.
func overlap(a, b Placement) bool {
	return a.Part == b.Part && a.Range.Paragraph == b.Range.Paragraph && b.Range.From < a.Range.To
}

// outlineOf returns the outline of a part, or nil.
func outlineOf(parts []LetterPart, name string) *ooxml.Outline {
	for _, part := range parts {
		if part.Name == name {
			return part.Outline
		}
	}
	return nil
}

// rowRef names a table row of a letter.
type rowRef struct {
	part string
	row  int
}

// repeat is the table row repeated for the elements of a list.
type repeat struct {
	list    string
	model   rowRef
	samples []int // the example rows below, removed from the letter
}

// rowOf returns the row a placement is on.
func rowOf(parts []LetterPart, p Placement) (rowRef, error) {
	para, ok := outlineOf(parts, p.Part).Paragraph(p.Range.Paragraph)
	if !ok {
		return rowRef{}, fmt.Errorf("%w: the field %s is outside the letter", apperr.ErrInvalidInput, p.FieldCode)
	}
	return rowRef{p.Part, para.Row}, nil
}

// findRepeats finds the row repeated for each list and its example rows, and
// checks that every field is on a row that can hold it.
func findRepeats(parts []LetterPart, placements []Placement) ([]repeat, error) {
	var repeats []repeat
	for _, p := range placements {
		list := listOf(p.FieldCode)
		if list == "" {
			continue
		}
		here, err := rowOf(parts, p)
		if err != nil {
			return nil, err
		}
		if here.row == ooxml.None {
			return nil, fmt.Errorf("%w: the field %s must be placed on a table row", apperr.ErrInvalidInput, p.FieldCode)
		}
		known := slices.IndexFunc(repeats, func(r repeat) bool { return r.list == list || r.model == here })
		if known < 0 {
			repeats = append(repeats, repeat{list, here, outlineOf(parts, p.Part).SampleRows(here.row)})
			continue
		}
		if r := repeats[known]; r.list != list || r.model != here {
			return nil, fmt.Errorf("%w: the fields of %s must be on one row of their own", apperr.ErrInvalidInput, list)
		}
	}
	return repeats, checkRows(parts, placements, repeats)
}

// checkRows refuses a field on an example row, which is removed, a field that is
// not a column on a repeated row, and any field in a table nested in either.
func checkRows(parts []LetterPart, placements []Placement, repeats []repeat) error {
	for _, p := range placements {
		here, err := rowOf(parts, p)
		if err != nil {
			return err
		}
		around := outlineOf(parts, p.Part).EnclosingRows(here.row)
		for _, r := range repeats {
			if here.part != r.model.part {
				continue
			}
			if err := checkRow(p, here, around, r); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkRow is checkRows for one field and one repeat of the same part; around
// are the rows holding the field, innermost first.
func checkRow(p Placement, here rowRef, around []int, r repeat) error {
	switch {
	case slices.ContainsFunc(around, func(row int) bool { return slices.Contains(r.samples, row) }):
		return fmt.Errorf("%w: the field %s is on an example row of %s, which is removed", apperr.ErrInvalidInput, p.FieldCode, r.list)
	case here != r.model && slices.Contains(around, r.model.row):
		return fmt.Errorf("%w: the field %s cannot be in a table inside the row repeated for %s", apperr.ErrInvalidInput, p.FieldCode, r.list)
	case here == r.model && listOf(p.FieldCode) != r.list:
		return fmt.Errorf("%w: the field %s cannot be on the row repeated for %s", apperr.ErrInvalidInput, p.FieldCode, r.list)
	}
	return nil
}

// placedCodes lists the codes used, once each, in catalogue order.
func placedCodes(placements []Placement) []string {
	var codes []string
	for _, f := range catalogue {
		if slices.ContainsFunc(placements, func(p Placement) bool { return p.FieldCode == f.Code }) {
			codes = append(codes, f.Code)
		}
	}
	return codes
}
