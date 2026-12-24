package ooxml

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxTagLength is Word's limit for the tag of a content control.
const MaxTagLength = 64

// ControlSpec describes a content control to add. Word refuses to delete it
// (locked), but its text can be edited.
type ControlSpec struct {
	// Tag is the machine name, at most MaxTagLength characters.
	Tag string
	// Title is the name Word shows on the control.
	Title string
	// ID is the number of the control, unique in the document.
	ID int
}

var (
	uniqueIDPattern = regexp.MustCompile(` w14:(?:` + strings.Join(uniqueAttributes, "|") + `)="[^"]*"`)
	revisionPattern = regexp.MustCompile(`<(?:\w+:)?(?:ins|del|moveFrom|moveTo|rPrChange)[ />]`)
)

// dropUniqueIDs removes the identifiers Word expects to be unique.
func dropUniqueIDs(raw []byte) []byte { return uniqueIDPattern.ReplaceAll(raw, nil) }

// markup returns the opening and closing of a control.
func (o *Outline) markup(c ControlSpec) (opening, closing string, err error) {
	if c.Tag == "" || utf8.RuneCountInString(c.Tag) > MaxTagLength {
		return "", "", fmt.Errorf("the tag %q of a content control must hold 1 to %d characters", c.Tag, MaxTagLength)
	}
	w := o.Prefix
	opening = fmt.Sprintf(`<%[1]s:sdt><%[1]s:sdtPr><%[1]s:alias %[1]s:val="%[2]s"/><%[1]s:tag %[1]s:val="%[3]s"/><%[1]s:id %[1]s:val="%[4]d"/><%[1]s:lock %[1]s:val="sdtLocked"/></%[1]s:sdtPr><%[1]s:sdtContent>`,
		w, attrEscaper.Replace(c.Title), attrEscaper.Replace(c.Tag), c.ID)
	return opening, fmt.Sprintf(`</%[1]s:sdtContent></%[1]s:sdt>`, w), nil
}

// WrapControl puts a selection in a content control, cutting the runs that
// the selection only partly covers.
func (o *Outline) WrapControl(r Range, c ControlSpec) ([]Splice, error) {
	opening, closing, err := o.markup(c)
	if err != nil {
		return nil, err
	}
	para, segs, err := o.covered(r)
	if err != nil {
		return nil, err
	}
	first, last := segs[0], segs[len(segs)-1]
	firstRun, lastRun := para.Runs[first.Run], para.Runs[last.Run]
	if firstRun.Parent != lastRun.Parent {
		return nil, fmt.Errorf("%w: the selection crosses a link or a tracked change", ErrRange)
	}
	before := []Splice{o.splitBefore(first, firstRun, opening)}
	if r.From > first.From {
		before = o.splitText(first, firstRun, r.From-first.From, opening)
	}
	after := []Splice{o.splitAfter(last, lastRun, closing)}
	if r.To < last.To {
		after = o.splitText(last, lastRun, r.To-last.From, closing)
	}
	return Merge(before, after), nil
}

// InsertControl adds a content control holding text at an insertion point,
// with the formatting of the character before it (after it at the start of a
// paragraph). Against a word or some punctuation (spacesAround), a space is added between it and the control.
func (o *Outline) InsertControl(r Range, c ControlSpec, text string) ([]Splice, error) {
	opening, closing, err := o.markup(c)
	if err != nil {
		return nil, err
	}
	para, err := o.editable(r)
	if err != nil {
		return nil, err
	}
	before, after := spacesAround([]rune(para.Text), r.From)
	control := func(props string) string {
		run := func(text string) string {
			if text == "" {
				return ""
			}
			return fmt.Sprintf(`<%[1]s:r>%[2]s<%[1]s:t xml:space="preserve">%[3]s</%[1]s:t></%[1]s:r>`, o.Prefix, props, o.encode(text))
		}
		return run(before) + opening + run(text) + closing + run(after)
	}
	if len(para.Segments) == 0 {
		return []Splice{o.insertInEmpty(para, control(para.markRunProps()))}, nil
	}
	s := para.Segments[slices.IndexFunc(para.Segments, func(s Segment) bool { return r.From <= s.To })]
	if s.Computed {
		return nil, fmt.Errorf("%w: it touches a field computed by Word", ErrRange)
	}
	run := para.Runs[s.Run]
	switch r.From {
	case s.From:
		return []Splice{o.splitBefore(s, run, control(run.Props))}, nil
	case s.To:
		return []Splice{o.splitAfter(s, run, control(run.Props))}, nil
	default:
		return o.splitText(s, run, r.From-s.From, control(run.Props)), nil
	}
}

// spacesAround returns the space to add before and after a text inserted at a
// position: before it, after a word or a closing punctuation mark; after it,
// before a word or an opening bracket or quote; none otherwise (a space, an
// apostrophe, a hyphen).
func spacesAround(text []rune, at int) (before, after string) {
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	if at > 0 && (isWord(text[at-1]) || strings.ContainsRune(".,;:!?)]»”", text[at-1])) {
		before = " "
	}
	if at < len(text) && (isWord(text[at]) || strings.ContainsRune("([«“", text[at])) {
		after = " "
	}
	return before, after
}

// markRunProps is the formatting of the paragraph mark, given to a first run,
// unless it records a tracked change, which means something else on a run.
func (p *Paragraph) markRunProps() string {
	if revisionPattern.MatchString(p.MarkProps) {
		return ""
	}
	return p.MarkProps
}

// insertInEmpty adds content at the end of a paragraph without text.
func (o *Outline) insertInEmpty(para *Paragraph, content string) Splice {
	raw := o.Raw[para.Start:para.End]
	if at := bytes.LastIndex(raw, []byte("</"+o.Prefix+":p")); at >= 0 {
		return Splice{Span{para.Start + at, para.Start + at}, content}
	}
	// A paragraph written as one empty tag.
	return Splice{Span{para.End - 2, para.End}, fmt.Sprintf(">%s</%s:p>", content, o.Prefix)}
}

// splitText cuts a run inside a text and puts markup between the two halves.
func (o *Outline) splitText(s Segment, r Run, runes int, markup string) []Splice {
	at := o.rawOffset(s, runes)
	cut := fmt.Sprintf(`</%[1]s:t></%[1]s:r>%[2]s<%[1]s:r>%[3]s<%[1]s:t xml:space="preserve">`, o.Prefix, markup, r.Props)
	out := []Splice{{Span{at, at}, cut}}
	if !s.Preserve {
		out = append(out, preserve(s))
	}
	return out
}

// splitBefore puts markup before a segment, cutting its run when it is not first.
func (o *Outline) splitBefore(s Segment, r Run, markup string) Splice {
	if s.Start == r.Body.Start {
		return Splice{Span{r.Start, r.Start}, markup}
	}
	return Splice{Span{s.Start, s.Start}, o.cutRun(r, markup)}
}

// splitAfter puts markup after a segment, cutting its run when it is not last.
func (o *Outline) splitAfter(s Segment, r Run, markup string) Splice {
	if s.End == r.Body.End {
		return Splice{Span{r.End, r.End}, markup}
	}
	return Splice{Span{s.End, s.End}, o.cutRun(r, markup)}
}

// cutRun closes a run, writes markup and opens a run of the same formatting.
func (o *Outline) cutRun(r Run, markup string) string {
	return fmt.Sprintf(`</%[1]s:r>%[2]s<%[1]s:r>%[3]s`, o.Prefix, markup, r.Props)
}

// UnwrapControls removes the controls whose tag is known, keeping their
// content: no text moves.
func (o *Outline) UnwrapControls(known func(tag string) bool) []Splice {
	var out []Splice
	for _, c := range o.Controls {
		if known(c.Tag) && c.Content != (Span{}) {
			out = append(out, Splice{Span: Span{c.Start, c.Content.Start}}, Splice{Span: Span{c.Content.End, c.End}})
		}
	}
	return out
}
