package lettertemplate

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
)

// FieldToProto converts a field of the catalogue.
func FieldToProto(f Field) *goelandv1.LetterField {
	return &goelandv1.LetterField{Code: f.Code, Label: f.Label, IsList: f.List, IsRequired: f.Required, Sample: f.Sample}
}

// VersionToProto converts a version (nil for nil).
func VersionToProto(v *Version) *goelandv1.LetterTemplateVersion {
	if v == nil {
		return nil
	}
	return &goelandv1.LetterTemplateVersion{
		Id: v.ID.String(), VersionNo: v.VersionNo, FieldCodes: v.FieldCodes, Comment: v.Comment,
		CreatedAt: rpckit.TimestampOrNil(v.CreatedAt), CreatedBy: v.CreatedBy,
	}
}

// TemplateToProto converts a template (nil for nil).
func TemplateToProto(t *Template) *goelandv1.LetterTemplate {
	if t == nil {
		return nil
	}
	return &goelandv1.LetterTemplate{
		Id: t.ID.String(), Name: t.Name, Description: t.Description, CaseTypeCode: t.CaseTypeCode, CaseTypeLabel: t.CaseTypeLabel,
		DocumentTypeCode: t.DocumentTypeCode, IsActive: t.IsActive, CurrentVersion: VersionToProto(t.Current),
		CreatedAt: rpckit.TimestampOrNil(t.CreatedAt), CreatedBy: t.CreatedBy,
	}
}

// PlacementsFromProto converts placements.
func PlacementsFromProto(in []*goelandv1.LetterPlacement) []Placement {
	out := make([]Placement, len(in))
	for i, p := range in {
		out[i] = Placement{p.FieldCode, p.Part, ooxml.Range{Paragraph: int(p.Paragraph), From: int(p.From), To: int(p.To)}}
	}
	return out
}

// noticeKinds are the wire values of the notices.
var noticeKinds = map[NoticeKind]goelandv1.LetterNoticeKind{
	NoticeEmpty:   goelandv1.LetterNoticeKind_LETTER_NOTICE_KIND_EMPTY,
	NoticeSeveral: goelandv1.LetterNoticeKind_LETTER_NOTICE_KIND_SEVERAL,
}

// NoticesToProto converts notices.
func NoticesToProto(in []Notice) []*goelandv1.LetterNotice {
	out := make([]*goelandv1.LetterNotice, len(in))
	for i, n := range in {
		out[i] = &goelandv1.LetterNotice{Kind: noticeKinds[n.Kind], FieldCode: n.FieldCode}
	}
	return out
}

// OutlineToProto converts a letter: headers first, then the body and the
// footers, as on a page; a header or footer without text is left out.
func OutlineToProto(l *Letter) *goelandv1.LetterOutline {
	out := &goelandv1.LetterOutline{}
	for _, part := range l.Parts {
		kind := partKind(part.Name)
		if kind != goelandv1.LetterPartKind_LETTER_PART_KIND_BODY && !hasText(part.Outline) {
			continue
		}
		out.Parts = append(out.Parts, &goelandv1.LetterPart{Name: part.Name, Kind: kind, Blocks: newBlockTree(part.Outline).blocks(ooxml.None)})
	}
	slices.SortStableFunc(out.Parts, func(a, b *goelandv1.LetterPart) int { return cmp.Compare(pageOrder[a.Kind], pageOrder[b.Kind]) })
	for _, p := range l.Placements {
		out.Placements = append(out.Placements, &goelandv1.LetterPlacement{
			FieldCode: p.FieldCode, Part: p.Part, Paragraph: int32(p.Range.Paragraph), From: int32(p.Range.From), To: int32(p.Range.To),
		})
	}
	return out
}

// pageOrder is the order of the parts on a page.
var pageOrder = map[goelandv1.LetterPartKind]int{
	goelandv1.LetterPartKind_LETTER_PART_KIND_HEADER: 0,
	goelandv1.LetterPartKind_LETTER_PART_KIND_BODY:   1,
	goelandv1.LetterPartKind_LETTER_PART_KIND_FOOTER: 2,
}

// partKind tells where a part shows from its name.
func partKind(name string) goelandv1.LetterPartKind {
	switch {
	case strings.HasPrefix(name, "word/header"):
		return goelandv1.LetterPartKind_LETTER_PART_KIND_HEADER
	case strings.HasPrefix(name, "word/footer"):
		return goelandv1.LetterPartKind_LETTER_PART_KIND_FOOTER
	default:
		return goelandv1.LetterPartKind_LETTER_PART_KIND_BODY
	}
}

// hasText reports whether a part holds any visible text.
func hasText(o *ooxml.Outline) bool {
	return slices.ContainsFunc(o.Paragraphs, func(p ooxml.Paragraph) bool { return strings.TrimSpace(p.Text) != "" })
}

// blockTree indexes what each cell, row and table directly holds.
type blockTree struct {
	outline *ooxml.Outline
	paras   map[int][]int // by cell, ooxml.None outside a table
	tables  map[int][]int // by cell
	rows    map[int][]int // by table
	cells   map[int][]int // by row
}

func newBlockTree(o *ooxml.Outline) *blockTree {
	t := &blockTree{outline: o, paras: map[int][]int{}, tables: map[int][]int{}, rows: map[int][]int{}, cells: map[int][]int{}}
	for i, p := range o.Paragraphs {
		if !p.Fallback { // the copy for old readers repeats the text
			t.paras[p.Cell] = append(t.paras[p.Cell], i)
		}
	}
	for i, table := range o.Tables {
		if !table.Fallback {
			t.tables[table.Cell] = append(t.tables[table.Cell], i)
		}
	}
	for i, row := range o.Rows {
		t.rows[row.Table] = append(t.rows[row.Table], i)
	}
	for i, cell := range o.Cells {
		t.cells[cell.Row] = append(t.cells[cell.Row], i)
	}
	return t
}

// blocks lists the paragraphs and tables directly in a cell, in order.
func (t *blockTree) blocks(cell int) []*goelandv1.LetterBlock {
	var out []*goelandv1.LetterBlock
	tables := t.tables[cell]
	addTablesBefore := func(position int) {
		for len(tables) > 0 && t.outline.Tables[tables[0]].Start < position {
			out = append(out, &goelandv1.LetterBlock{Block: &goelandv1.LetterBlock_Table{Table: t.table(tables[0])}})
			tables = tables[1:]
		}
	}
	for _, i := range t.paras[cell] {
		addTablesBefore(t.outline.Paragraphs[i].Start)
		out = append(out, &goelandv1.LetterBlock{Block: &goelandv1.LetterBlock_Paragraph{Paragraph: paragraphToProto(&t.outline.Paragraphs[i], i)}})
	}
	addTablesBefore(len(t.outline.Raw))
	return out
}

// table converts a table and what its cells hold.
func (t *blockTree) table(index int) *goelandv1.LetterTable {
	out := &goelandv1.LetterTable{}
	for _, i := range t.rows[index] {
		row := &goelandv1.LetterRow{Index: int32(i)}
		for _, sample := range t.outline.SampleRows(i) {
			row.SampleRows = append(row.SampleRows, int32(sample))
		}
		for _, cell := range t.cells[i] {
			row.Cells = append(row.Cells, &goelandv1.LetterCell{Columns: int32(t.outline.Cells[cell].Columns), Blocks: t.blocks(cell)})
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

var (
	boldPattern   = regexp.MustCompile(`<\w+:b(?: \w+:val="(?:1|true|on)")?\s*/>`)
	italicPattern = regexp.MustCompile(`<\w+:i(?: \w+:val="(?:1|true|on)")?\s*/>`)
)

// paragraphToProto converts a paragraph and its pieces of text.
func paragraphToProto(p *ooxml.Paragraph, index int) *goelandv1.LetterParagraph {
	out := &goelandv1.LetterParagraph{Index: int32(index), IsFixedHeight: p.Fixed, HasImage: p.Images}
	if p.Alternate {
		out.Lock = goelandv1.LetterLock_LETTER_LOCK_FLOATING
	}
	runes := []rune(p.Text)
	for _, s := range p.Segments {
		if s.From == s.To {
			continue
		}
		run := p.Runs[s.Run]
		text := &goelandv1.LetterText{
			Text: string(runes[s.From:s.To]), From: int32(s.From), To: int32(s.To), Group: int32(run.Parent),
			Bold: boldPattern.MatchString(run.Props), Italic: italicPattern.MatchString(run.Props),
		}
		switch {
		case s.Computed:
			text.Lock = goelandv1.LetterLock_LETTER_LOCK_COMPUTED
		case !s.Editable:
			text.Lock = goelandv1.LetterLock_LETTER_LOCK_BREAK
		}
		out.Texts = append(out.Texts, text)
	}
	return out
}
