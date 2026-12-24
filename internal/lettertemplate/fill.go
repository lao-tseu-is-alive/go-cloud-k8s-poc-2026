package lettertemplate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml"
)

// Values are the data of a case, by field code.
type Values struct {
	// Texts are the values of the fields that are not columns.
	Texts map[string]string
	// Lists are the elements of each list, each by column code.
	Lists map[string][]map[string]string
	// Several are the fields taken from the first of several candidates (two
	// requesters...).
	Several []string
}

// NoticeKind says what the employee must check in a produced letter.
type NoticeKind int

const (
	// NoticeEmpty is an optional field, or a list, without value: its place is blank.
	NoticeEmpty NoticeKind = iota + 1
	// NoticeSeveral is a value taken from the first of several candidates.
	NoticeSeveral
)

// Notice is a point to check in a produced letter.
type Notice struct {
	// Kind is what to check.
	Kind NoticeKind
	// FieldCode is the field concerned.
	FieldCode string
}

// filler gathers the edits of one letter.
type filler struct {
	values  Values
	parts   []LetterPart
	edits   map[string][][]ooxml.Splice
	missing []string
	notices []Notice
}

// fill produces the letter of a case from the working copy of a template. The
// required fields without value are all named in one apperr.ErrInvalidState.
func fill(docx []byte, values Values) ([]byte, []Notice, error) {
	pkg, parts, err := openLetter(docx)
	if err != nil {
		return nil, nil, err
	}
	placements, err := findPlacements(parts)
	if err != nil {
		return nil, nil, err
	}
	repeats, err := findRepeats(parts, placements)
	if err != nil {
		return nil, nil, err
	}
	f := &filler{values: values, parts: parts, edits: map[string][][]ooxml.Splice{}}
	if err := f.fillTexts(placements); err != nil {
		return nil, nil, err
	}
	for _, r := range repeats {
		if err := f.fillRepeat(r, placements); err != nil {
			return nil, nil, err
		}
	}
	if len(f.missing) > 0 {
		// The SPA reads the field codes in parentheses (utils/letters.ts).
		return nil, nil, fmt.Errorf("%w: the case has no value for: %s", apperr.ErrInvalidState, strings.Join(f.missing, ", "))
	}
	out, err := f.write(pkg)
	return out, f.notices, err
}

// fillTexts fills the fields that are not columns.
func (f *filler) fillTexts(placements []Placement) error {
	for _, p := range placements {
		if listOf(p.FieldCode) != "" {
			continue
		}
		value := f.value(p.FieldCode, f.values.Texts[p.FieldCode], 0)
		if slices.Contains(f.values.Several, p.FieldCode) {
			f.notice(NoticeSeveral, p.FieldCode)
		}
		splices, err := outlineOf(f.parts, p.Part).ReplaceText(p.Range, value)
		if err != nil {
			return fmt.Errorf("fill %s: %w", p.FieldCode, err)
		}
		f.edits[p.Part] = append(f.edits[p.Part], splices)
	}
	return nil
}

// fillRepeat repeats the row of a list for each element and removes its
// example rows. An empty list keeps one blank row, to complete in Word.
func (f *filler) fillRepeat(r repeat, placements []Placement) error {
	outline := outlineOf(f.parts, r.model.part)
	elements := f.values.Lists[r.list]
	blank := len(elements) == 0
	if blank {
		f.notice(NoticeEmpty, r.list)
		elements = []map[string]string{{}}
	}
	items := make([][]ooxml.Splice, len(elements))
	for i, element := range elements {
		var edits [][]ooxml.Splice
		for _, p := range placements {
			if listOf(p.FieldCode) != r.list {
				continue
			}
			value := ""
			if !blank {
				value = f.value(p.FieldCode, element[p.FieldCode], i+1)
			}
			splices, err := outline.ReplaceText(p.Range, value)
			if err != nil {
				return fmt.Errorf("fill %s: %w", p.FieldCode, err)
			}
			edits = append(edits, splices)
		}
		items[i] = ooxml.Merge(edits...)
	}
	rows, err := outline.RepeatRow(r.model.row, items)
	if err != nil {
		return fmt.Errorf("repeat the row of %s: %w", r.list, err)
	}
	splices := []ooxml.Splice{rows}
	for _, sample := range r.samples {
		splices = append(splices, ooxml.Splice{Span: outline.Rows[sample].Span})
	}
	f.edits[r.model.part] = append(f.edits[r.model.part], splices)
	return nil
}

// value checks a value: a missing required one is noted in missing, a missing
// optional one in the notices. line numbers the element of a list, from 1.
func (f *filler) value(code, value string, line int) string {
	value = cleanText(value)
	if value != "" {
		return value
	}
	field, _ := findField(code)
	if !field.Required {
		f.notice(NoticeEmpty, code)
		return ""
	}
	name := fmt.Sprintf("%s (%s)", field.Label, code)
	if line > 0 {
		name = fmt.Sprintf("%s, line %d (%s)", field.Label, line, code)
	}
	if !slices.Contains(f.missing, name) {
		f.missing = append(f.missing, name)
	}
	return ""
}

// notice adds a point to check, once.
func (f *filler) notice(kind NoticeKind, code string) {
	if n := (Notice{kind, code}); !slices.Contains(f.notices, n) {
		f.notices = append(f.notices, n)
	}
}

// write applies the edits and removes the content controls of the fields: the
// letter is an ordinary document.
func (f *filler) write(pkg *ooxml.Package) ([]byte, error) {
	for _, part := range f.parts {
		if err := pkg.Edit(part.Name, part.Outline, ooxml.Merge(f.edits[part.Name]...)); err != nil {
			return nil, err
		}
	}
	filled, err := outlines(pkg)
	if err != nil {
		return nil, fmt.Errorf("read the filled letter back: %w", err)
	}
	if err := unwrap(pkg, filled); err != nil {
		return nil, err
	}
	return pkg.Bytes()
}

// cleanText keeps what a document can hold: one kind of line break, no control
// character, no space around.
func cleanText(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.ToValidUTF8(s, ""))
	if !ooxml.ValidText(s) {
		s = strings.Map(func(r rune) rune {
			if ooxml.ValidText(string(r)) {
				return r
			}
			return -1
		}, s)
	}
	return strings.TrimSpace(s)
}
