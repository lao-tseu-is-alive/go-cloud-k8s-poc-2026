package ooxml

import (
	"encoding/xml"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// frame is an open element.
type frame struct {
	name  string
	id    int
	start int
	index int // what the element is in the outline (paragraph, row...), or None
}

// openParagraph gathers the text of a paragraph being read.
type openParagraph struct {
	index int
	text  strings.Builder
	runes int
}

// scanner builds an Outline from the tokens of a part. Each stack holds the
// open elements of a kind, the innermost last.
type scanner struct {
	out      *Outline
	nextID   int
	stack    []frame
	paras    []*openParagraph
	rows     []int
	cells    []int
	tables   []int
	controls []int
	alt      int
	fallback int
	computed int // depth of the fields computed by Word
}

// elements are the handlers of the elements the outline is made of.
var elements map[string]struct {
	open  func(s *scanner, t xml.StartElement, f *frame, at Span)
	close func(s *scanner, f frame, at Span) error
}

func init() {
	type handler = struct {
		open  func(s *scanner, t xml.StartElement, f *frame, at Span)
		close func(s *scanner, f frame, at Span) error
	}
	text := handler{openText, closeText}
	image := handler{open: openImage}
	elements = map[string]handler{
		"mc:AlternateContent": {openAlternate, closeAlternate},
		"mc:Fallback":         {openFallback, closeFallback},
		"tbl":                 {openTable, closeTable},
		"tr":                  {openRow, closeRow},
		"trHeight":            {open: openRowHeight},
		"tc":                  {openCell, closeCell},
		"gridSpan":            {open: openGridSpan},
		"framePr":             {open: openFrame},
		"drawing":             image,
		"pict":                image,
		"object":              image,
		"fldSimple":           {openSimpleField, closeSimpleField},
		"fldChar":             {open: openFieldChar},
		"p":                   {openPara, closePara},
		"r":                   {openRun, closeRun},
		"rPr":                 {close: closeRunProps},
		"t":                   text,
		"tab":                 text,
		"br":                  text,
		"cr":                  text,
		"sdt":                 {openControl, closeControl},
		"tag":                 {open: openTag},
		"showingPlcHdr":       {open: openPlaceholder},
		"sdtContent":          {openControlContent, closeControlContent},
	}
}

// token handles one XML token.
func (s *scanner) token(tok xml.Token, at Span) error {
	switch t := tok.(type) {
	case xml.StartElement:
		return s.open(t, at)
	case xml.EndElement:
		return s.close(t, at)
	case xml.Directive:
		return fmt.Errorf("%w: document type declarations are not accepted", ErrInvalid)
	}
	return nil
}

func (s *scanner) open(t xml.StartElement, at Span) error {
	if len(s.stack) == 0 {
		if err := s.bindPrefix(t); err != nil {
			return err
		}
	}
	if len(s.stack) >= maxDepth {
		return fmt.Errorf("%w: elements nested too deeply", ErrInvalid)
	}
	s.nextID++
	f := frame{name: s.local(t.Name), id: s.nextID, start: at.Start, index: None}
	if h := elements[f.name]; h.open != nil {
		h.open(s, t, &f, at)
	}
	s.stack = append(s.stack, f)
	return nil
}

func (s *scanner) close(t xml.EndElement, at Span) error {
	n := len(s.stack)
	if n == 0 || s.stack[n-1].name != s.local(t.Name) {
		return fmt.Errorf("%w: unexpected end of %s", ErrInvalid, t.Name.Local)
	}
	f := s.stack[n-1]
	s.stack = s.stack[:n-1]
	if h := elements[f.name]; h.close != nil {
		return h.close(s, f, at)
	}
	return nil
}

// bindPrefix finds the prefix of the main namespace on the root element.
func (s *scanner) bindPrefix(root xml.StartElement) error {
	for _, a := range root.Attr {
		if a.Name.Space == "xmlns" && (a.Value == nsTransitional || a.Value == nsStrict) {
			s.out.Prefix = a.Name.Local
			return nil
		}
	}
	return fmt.Errorf("%w: not a WordprocessingML part", ErrInvalid)
}

// local names an element or attribute: without prefix in the main namespace.
func (s *scanner) local(n xml.Name) string {
	if n.Space == s.out.Prefix || n.Space == "" {
		return n.Local
	}
	return n.Space + ":" + n.Local
}

// attr returns the value of an attribute, or "".
func (s *scanner) attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if s.local(a.Name) == name {
			return a.Value
		}
	}
	return ""
}

// parent returns the innermost open element (the zero frame at the root).
func (s *scanner) parent() frame {
	if len(s.stack) == 0 {
		return frame{index: None}
	}
	return s.stack[len(s.stack)-1]
}

// top returns the last index of a stack, or None.
func top(stack []int) int {
	if len(stack) == 0 {
		return None
	}
	return stack[len(stack)-1]
}

// pop removes the last index of a stack.
func pop(stack *[]int) { *stack = (*stack)[:len(*stack)-1] }

// para returns the innermost open paragraph and its text, or nil.
func (s *scanner) para() (*Paragraph, *openParagraph) {
	if len(s.paras) == 0 {
		return nil, nil
	}
	open := s.paras[len(s.paras)-1]
	return &s.out.Paragraphs[open.index], open
}

func openAlternate(s *scanner, _ xml.StartElement, _ *frame, _ Span) { s.alt++ }

func closeAlternate(s *scanner, _ frame, _ Span) error { s.alt--; return nil }

func openFallback(s *scanner, _ xml.StartElement, _ *frame, _ Span) { s.fallback++ }

func closeFallback(s *scanner, _ frame, _ Span) error { s.fallback--; return nil }

func openTable(s *scanner, _ xml.StartElement, f *frame, at Span) {
	f.index = len(s.out.Tables)
	s.out.Tables = append(s.out.Tables, Table{Span: at, Cell: top(s.cells), Fallback: s.fallback > 0})
	s.tables = append(s.tables, f.index)
}

func closeTable(s *scanner, f frame, at Span) error {
	s.out.Tables[f.index].End = at.End
	pop(&s.tables)
	return nil
}

func openRow(s *scanner, _ xml.StartElement, f *frame, at Span) {
	table := top(s.tables)
	if table == None {
		return
	}
	f.index = len(s.out.Rows)
	s.out.Rows = append(s.out.Rows, Row{Span: at, Table: table})
	s.rows = append(s.rows, f.index)
}

func closeRow(s *scanner, f frame, at Span) error {
	if f.index != None {
		s.out.Rows[f.index].End = at.End
		pop(&s.rows)
	}
	return nil
}

func openRowHeight(s *scanner, t xml.StartElement, _ *frame, _ Span) {
	if i := top(s.rows); i != None && s.attr(t, "hRule") == "exact" {
		s.out.Rows[i].Exact = true
	}
}

func openCell(s *scanner, _ xml.StartElement, f *frame, at Span) {
	f.index = len(s.out.Cells)
	s.out.Cells = append(s.out.Cells, Cell{Span: at, Row: top(s.rows), Columns: 1})
	s.cells = append(s.cells, f.index)
}

func closeCell(s *scanner, f frame, at Span) error {
	s.out.Cells[f.index].End = at.End
	pop(&s.cells)
	return nil
}

func openGridSpan(s *scanner, t xml.StartElement, _ *frame, _ Span) {
	i := top(s.cells)
	if n, err := strconv.Atoi(s.attr(t, "val")); i != None && err == nil && n > 0 {
		s.out.Cells[i].Columns = n
	}
}

func openFrame(s *scanner, t xml.StartElement, _ *frame, _ Span) {
	if p, _ := s.para(); p != nil && s.attr(t, "hRule") == "exact" {
		p.Fixed = true
	}
}

func openImage(s *scanner, _ xml.StartElement, _ *frame, _ Span) {
	if p, _ := s.para(); p != nil {
		p.Images = true
	}
}

func openSimpleField(s *scanner, _ xml.StartElement, _ *frame, _ Span) { s.computed++ }

func closeSimpleField(s *scanner, _ frame, _ Span) error {
	s.computed = max(s.computed-1, 0)
	return nil
}

func openFieldChar(s *scanner, t xml.StartElement, _ *frame, _ Span) {
	switch s.attr(t, "fldCharType") {
	case "begin":
		s.computed++
	case "end":
		s.computed = max(s.computed-1, 0)
	}
}

func openPara(s *scanner, _ xml.StartElement, f *frame, at Span) {
	f.index = len(s.out.Paragraphs)
	row := top(s.rows)
	s.out.Paragraphs = append(s.out.Paragraphs, Paragraph{
		Span: at, Row: row, Cell: top(s.cells), Alternate: s.alt > 0, Fallback: s.fallback > 0,
		Fixed: slices.ContainsFunc(s.rows, func(i int) bool { return s.out.Rows[i].Exact }),
	})
	if row != None {
		s.out.Rows[row].Paragraphs++
	}
	s.paras = append(s.paras, &openParagraph{index: f.index})
}

func closePara(s *scanner, f frame, at Span) error {
	p, open := s.para()
	p.End, p.Text = at.End, open.text.String()
	s.paras = s.paras[:len(s.paras)-1]
	return nil
}

func openRun(s *scanner, _ xml.StartElement, f *frame, at Span) {
	if p, _ := s.para(); p != nil {
		f.index = len(p.Runs)
		p.Runs = append(p.Runs, Run{Span: at, Body: Span{at.End, at.End}, Parent: s.parent().id})
	}
}

func closeRun(s *scanner, f frame, at Span) error {
	if f.index != None {
		p, _ := s.para()
		p.Runs[f.index].End, p.Runs[f.index].Body.End = at.End, at.Start
	}
	return nil
}

// closeRunProps keeps the formatting of a run or of a paragraph mark.
func closeRunProps(s *scanner, f frame, at Span) error {
	p, _ := s.para()
	if p == nil {
		return nil
	}
	raw := string(s.out.Raw[f.start:at.End])
	switch parent := s.parent(); {
	case parent.name == "r" && parent.index != None:
		p.Runs[parent.index].Props, p.Runs[parent.index].Body.Start = raw, at.End
	case parent.name == "pPr":
		p.MarkProps = raw
	}
	return nil
}

// openText starts a segment; outside a run the element is not text (w:tab is
// also a tab stop of the paragraph properties).
func openText(s *scanner, t xml.StartElement, f *frame, at Span) {
	p, open := s.para()
	if parent := s.parent(); p == nil || parent.name != "r" || parent.index == None {
		return
	}
	f.index = len(p.Segments)
	p.Segments = append(p.Segments, Segment{
		Span: at, Content: Span{at.End, at.End}, Run: s.parent().index, From: open.runes, To: open.runes,
		Editable: f.name == "t" && s.computed == 0, Computed: s.computed > 0, Preserve: s.attr(t, "xml:space") == "preserve",
	})
}

func closeText(s *scanner, f frame, at Span) error {
	if f.index == None {
		return nil
	}
	p, open := s.para()
	seg := &p.Segments[f.index]
	seg.End = at.End
	text := "\n"
	switch f.name {
	case "tab":
		text = "\t"
	case "t":
		seg.Content.End = at.Start
		var err error
		if text, err = unescape(string(s.out.Raw[seg.Content.Start:seg.Content.End])); err != nil {
			return err
		}
	}
	open.text.WriteString(text)
	open.runes += utf8.RuneCountInString(text)
	seg.To = open.runes
	return nil
}

func openControl(s *scanner, _ xml.StartElement, f *frame, at Span) {
	c := Control{Span: at, Paragraph: None}
	if _, open := s.para(); open != nil {
		c.Paragraph, c.From = open.index, open.runes
	}
	f.index = len(s.out.Controls)
	s.out.Controls = append(s.out.Controls, c)
	s.controls = append(s.controls, f.index)
}

func closeControl(s *scanner, f frame, at Span) error {
	c := &s.out.Controls[f.index]
	c.End = at.End
	if _, open := s.para(); open != nil && c.Paragraph != None {
		c.To = open.runes
	}
	pop(&s.controls)
	return nil
}

func openTag(s *scanner, t xml.StartElement, _ *frame, _ Span) {
	if i := top(s.controls); i != None && s.parent().name == "sdtPr" {
		s.out.Controls[i].Tag = s.attr(t, "val")
	}
}

func openPlaceholder(s *scanner, _ xml.StartElement, _ *frame, _ Span) {
	if i := top(s.controls); i != None && s.parent().name == "sdtPr" {
		s.out.Controls[i].Placeholder = true
	}
}

func openControlContent(s *scanner, _ xml.StartElement, _ *frame, at Span) {
	if i := top(s.controls); i != None {
		s.out.Controls[i].Content = Span{at.End, at.End}
	}
}

func closeControlContent(s *scanner, _ frame, at Span) error {
	if i := top(s.controls); i != None {
		s.out.Controls[i].Content.End = at.Start
	}
	return nil
}
