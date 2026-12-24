package demodata

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"unicode/utf8"

	v1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
)

// letterText is the Word letter of the demo template (DEMO_SCRIPT §4.9,
// GLD-120), written like a letter already sent to somebody. In a line,
// {requester.name|Camille Exemple} is the invented value « Camille Exemple »
// the field requester.name replaces.
type letterText struct {
	// Name is the name of the template.
	Name string
	// Description helps the employees choose it.
	Description string
	// Sender are the lines of the letterhead, the first one in bold.
	Sender []string
	// Recipient are the lines of the address.
	Recipient []string
	// Subject are the date, the subject and the reference.
	Subject []string
	// Opening are the paragraphs before the table.
	Opening []string
	// Columns are the headings of the table.
	Columns []string
	// Rows are its rows: the first holds the fields and is repeated, the
	// others are examples left by the letter it was made from.
	Rows [][]string
	// Closing are the paragraphs after the table.
	Closing []string
	// Signature are the last lines.
	Signature []string
}

// letterSpan is a field on a line, at positions counting characters.
type letterSpan struct {
	field    string
	from, to int
}

// letterLine splits a line of a letterText into its text and its fields.
func letterLine(line string) (text string, spans []letterSpan) {
	var b strings.Builder
	for {
		before, rest, found := strings.Cut(line, "{")
		b.WriteString(before)
		if !found {
			return b.String(), spans
		}
		mark, after, _ := strings.Cut(rest, "}")
		field, sample, _ := strings.Cut(mark, "|")
		from := utf8.RuneCountInString(b.String())
		b.WriteString(sample)
		spans = append(spans, letterSpan{field, from, from + utf8.RuneCountInString(sample)})
		line = after
	}
}

// lines are the lines of the letter in the order of the document.
func (l letterText) lines() []string {
	var out []string
	for _, block := range [][]string{l.Sender, l.Recipient, l.Subject, l.Opening, l.Columns} {
		out = append(out, block...)
	}
	for _, row := range l.Rows {
		out = append(out, row...)
	}
	return append(append(out, l.Closing...), l.Signature...)
}

// letterPlacements finds the fields of the letter in its outline, as an
// employee selecting each value would.
func letterPlacements(outline *v1.LetterOutline, letter letterText) ([]*v1.LetterPlacement, error) {
	lines := letter.lines()
	var out []*v1.LetterPlacement
	for _, part := range outline.GetParts() {
		if part.GetKind() != v1.LetterPartKind_LETTER_PART_KIND_BODY {
			continue
		}
		for _, p := range outlineParagraphs(part.GetBlocks()) {
			if len(lines) == 0 {
				break
			}
			text, spans := letterLine(lines[0])
			if paragraphText(p) != text {
				continue // an empty paragraph of the layout
			}
			lines = lines[1:]
			for _, s := range spans {
				out = append(out, &v1.LetterPlacement{
					FieldCode: s.field, Part: part.GetName(), Paragraph: p.GetIndex(), From: int32(s.from), To: int32(s.to),
				})
			}
		}
	}
	if len(lines) > 0 {
		return nil, fmt.Errorf("the outline of the letter lacks the line %q", lines[0])
	}
	return out, nil
}

// outlineParagraphs lists the paragraphs of blocks, those of the tables included.
func outlineParagraphs(blocks []*v1.LetterBlock) []*v1.LetterParagraph {
	var out []*v1.LetterParagraph
	for _, b := range blocks {
		if p := b.GetParagraph(); p != nil {
			out = append(out, p)
		}
		for _, row := range b.GetTable().GetRows() {
			for _, cell := range row.GetCells() {
				out = append(out, outlineParagraphs(cell.GetBlocks())...)
			}
		}
	}
	return out
}

func paragraphText(p *v1.LetterParagraph) string {
	var b strings.Builder
	for _, t := range p.GetTexts() {
		b.WriteString(t.GetText())
	}
	return b.String()
}

// letterTemplate is the template « Annonce d'un contrôle d'arbres » Hugo made
// from a Word letter, as he would on the screen: upload, fields, save.
func (r *run) letterTemplate() {
	t := r.t.Ongoing.Letter
	r.daysAgo(20, "14:10")
	docx, err := renderLetter(t, r.t.Footer)
	if err != nil && r.err == nil {
		r.err = fmt.Errorf("write the demo letter: %w", err)
	}
	blob := r.uploadAs(userHugo, "letter.docx", docx)
	outline := call(r, userHugo, "read the letter", r.c.letters.OutlineLetter, &v1.OutlineLetterRequest{ContentBlobId: blob}).GetOutline()
	if r.err != nil {
		return
	}
	placements, err := letterPlacements(outline, t)
	if err != nil {
		r.err = err
		return
	}
	call(r, userHugo, "create the letter template", r.c.letters.CreateLetterTemplate, &v1.CreateLetterTemplateRequest{
		Name: t.Name, Description: t.Description, CaseTypeCode: caseTreeFelling, DocumentTypeCode: docOutgoingLetter,
		ContentBlobId: blob, Placements: placements, Reason: r.t.Reason,
	})
	r.count["letter templates"]++
}

// wordNS is the namespace of the Word markup.
const wordNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`

// letterParts are the fixed files of the letter, by name.
var letterParts = []struct{ name, content string }{
	{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
		`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
		`<Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/></Types>`},
	{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
	{"word/_rels/document.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/></Relationships>`},
	{"word/styles.xml", `<w:styles ` + wordNS + `><w:docDefaults><w:rPrDefault><w:rPr>` +
		`<w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:cs="Arial"/><w:sz w:val="21"/></w:rPr></w:rPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style></w:styles>`},
}

// letterColumnWidths are the widths of the table's columns, in twentieths of a point.
var letterColumnWidths = []int{700, 3900, 4470}

// renderLetter returns the letter as a Word document (DOCX) holding the
// invented values, without any field.
func renderLetter(letter letterText, footer string) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	write := func(name, content string) error {
		w, err := zw.Create(name)
		if err == nil {
			_, err = w.Write([]byte(xml.Header + content))
		}
		return err
	}
	for _, part := range letterParts {
		if err := write(part.name, part.content); err != nil {
			return nil, err
		}
	}
	foot := `<w:ftr ` + wordNS + `>` + letterParagraph(footer, `<w:jc w:val="center"/>`, `<w:color w:val="666666"/><w:sz w:val="16"/>`) + `</w:ftr>`
	if err := write("word/footer1.xml", foot); err != nil {
		return nil, err
	}
	if err := write("word/document.xml", letterBody(letter)); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// letterBody is the main part of the letter.
func letterBody(letter letterText) string {
	const (
		bold    = `<w:b/>`
		right   = `<w:ind w:left="5100"/>`
		spaced  = `<w:spacing w:after="200" w:line="276" w:lineRule="auto"/>`
		sectPr  = `<w:sectPr><w:footerReference xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" w:type="default" r:id="rId2"/>` + `<w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="1418" w:bottom="1134" w:left="1418" w:header="709" w:footer="567" w:gutter="0"/></w:sectPr>`
		nothing = `<w:p/>`
	)
	var b strings.Builder
	block := func(lines []string, paragraph string) {
		for _, line := range lines {
			b.WriteString(letterParagraph(line, paragraph, ""))
		}
	}
	b.WriteString(`<w:document ` + wordNS + `><w:body>`)
	b.WriteString(letterParagraph(letter.Sender[0], "", bold))
	block(letter.Sender[1:], "")
	b.WriteString(nothing + nothing)
	block(letter.Recipient, right)
	b.WriteString(nothing + nothing)
	b.WriteString(letterParagraph(letter.Subject[0], right, ""))
	b.WriteString(nothing)
	b.WriteString(letterParagraph(letter.Subject[1], "", bold))
	block(letter.Subject[2:], "")
	b.WriteString(nothing)
	block(letter.Opening, spaced)
	b.WriteString(letterTable(letter))
	b.WriteString(nothing)
	block(letter.Closing, spaced)
	b.WriteString(nothing)
	block(letter.Signature, right)
	b.WriteString(sectPr + `</w:body></w:document>`)
	return b.String()
}

// letterTable is the table of the letter, its headings in bold.
func letterTable(letter letterText) string {
	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="9070" w:type="dxa"/><w:tblBorders>`)
	for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		fmt.Fprintf(&b, `<w:%s w:val="single" w:sz="4" w:space="0" w:color="999999"/>`, side)
	}
	b.WriteString(`</w:tblBorders><w:tblLayout w:type="fixed"/></w:tblPr><w:tblGrid>`)
	for _, width := range letterColumnWidths {
		fmt.Fprintf(&b, `<w:gridCol w:w="%d"/>`, width)
	}
	b.WriteString(`</w:tblGrid>`)
	row := func(cells []string, run string) {
		b.WriteString(`<w:tr>`)
		for i, cell := range cells {
			fmt.Fprintf(&b, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/></w:tcPr>%s</w:tc>`,
				letterColumnWidths[i], letterParagraph(cell, `<w:spacing w:before="60" w:after="60"/>`, run))
		}
		b.WriteString(`</w:tr>`)
	}
	row(letter.Columns, `<w:b/>`)
	for _, cells := range letter.Rows {
		row(cells, "")
	}
	b.WriteString(`</w:tbl>`)
	return b.String()
}

// letterParagraph is a paragraph holding the text of line, with the properties given.
func letterParagraph(line, paragraph, run string) string {
	text, _ := letterLine(line)
	var escaped bytes.Buffer
	_ = xml.EscapeText(&escaped, []byte(text)) // a bytes.Buffer never fails
	return `<w:p><w:pPr>` + paragraph + `</w:pPr><w:r><w:rPr>` + run + `</w:rPr><w:t xml:space="preserve">` + escaped.String() + `</w:t></w:r></w:p>`
}
