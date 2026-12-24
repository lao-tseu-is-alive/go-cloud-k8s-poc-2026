package ooxml

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

const testNamespace = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml"`

// testBody covers the shapes an edit meets: styled runs, empty paragraphs, a
// computed field, references, a tab, a link and a table with a nested one.
const testBody = `<w:document ` + testNamespace + `><w:body>` +
	`<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>gras</w:t></w:r><w:r><w:t>maigre</w:t></w:r></w:p>` + // 0
	`<w:p w:rsidR="1"/>` + // 1
	`<w:p><w:pPr><w:rPr><w:i/></w:rPr></w:pPr></w:p>` + // 2
	`<w:p><w:r><w:t>Page </w:t></w:r><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText>PAGE</w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>1</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>` + // 3
	`<w:p><w:r><w:t>A &amp; B&#233;</w:t><w:tab/><w:t/><w:t>fin</w:t></w:r></w:p>` + // 4
	`<w:p><w:r><w:t>voir </w:t></w:r><w:hyperlink><w:r><w:t>le lien</w:t></w:r></w:hyperlink></w:p>` + // 5
	`<w:tbl>` +
	`<w:tr><w:tc><w:p><w:r><w:t>Titre</w:t></w:r></w:p><w:p/></w:tc></w:tr>` + // 6 7
	`<w:tr w14:paraId="1"><w:tc><w:p w14:paraId="2"><w:r><w:t>un</w:t></w:r></w:p><w:tbl><w:tr><w:tc><w:p/></w:tc></w:tr></w:tbl></w:tc></w:tr>` + // 8 9
	`<w:tr><w:trPr><w:trHeight w:hRule="exact"/></w:trPr><w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr><w:p><w:r><w:t>deux</w:t></w:r></w:p></w:tc></w:tr>` + // 10
	`<w:tr><w:tc><w:p/><w:p/></w:tc></w:tr>` + // 11 12
	`</w:tbl></w:body></w:document>`

func scanTest(t *testing.T, raw string) *Outline {
	t.Helper()
	o, err := Scan([]byte(raw))
	if err != nil {
		t.Fatalf("scan: %v\n%s", err, raw)
	}
	return o
}

// applied applies splices and scans the result.
func applied(t *testing.T, o *Outline, splices []Splice, err error) *Outline {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	out, err := Apply(o.Raw, splices)
	if err != nil {
		t.Fatal(err)
	}
	return scanTest(t, string(out))
}

func TestScan(t *testing.T) {
	o := scanTest(t, testBody)
	if len(o.Paragraphs) != 13 || len(o.Rows) != 5 || len(o.Tables) != 2 {
		t.Fatalf("%d paragraphs, %d rows, %d tables", len(o.Paragraphs), len(o.Rows), len(o.Tables))
	}
	if got := o.Paragraphs[4].Text; got != "A & Bé\tfin" {
		t.Errorf("text with references: %q", got)
	}
	if p := o.Paragraphs[10]; !p.Fixed || o.Cells[p.Cell].Columns != 2 {
		t.Errorf("a row of exact height, a cell of two columns: %+v", p)
	}
	if got := o.SampleRows(1); len(got) != 1 || got[0] != 3 {
		t.Errorf("the rows like the model, a nested table skipped, up to a different one: %v", got)
	}
	if o.Tables[1].Cell == None || o.Tables[0].Cell != None {
		t.Errorf("nested table: %+v", o.Tables)
	}
}

func TestScanRefuses(t *testing.T) {
	deep := strings.Repeat("<w:x>", maxDepth+1) + strings.Repeat("</w:x>", maxDepth+1)
	for name, raw := range map[string]string{
		"a document type":    `<!DOCTYPE x [<!ENTITY a "b">]><w:document ` + testNamespace + `/>`,
		"another vocabulary": `<html/>`,
		"unclosed":           `<w:document ` + testNamespace + `><w:body>`,
		"too deep":           `<w:document ` + testNamespace + `>` + deep + `</w:document>`,
		"unknown reference":  `<w:document ` + testNamespace + `><w:p><w:r><w:t>&x;</w:t></w:r></w:p></w:document>`,
		"empty":              ``,
	} {
		if _, err := Scan([]byte(raw)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReplaceText(t *testing.T) {
	o := scanTest(t, testBody)
	for _, tt := range []struct {
		name  string
		r     Range
		value string
		want  string
	}{
		{"across two runs", Range{0, 2, 6}, "X", "grXigre"},
		{"around references", Range{4, 2, 6}, "<&>", "A <&>\tfin"},
		{"with a line break", Range{0, 0, 10}, "a\nb", "a\nb"},
		{"by nothing", Range{5, 0, 5}, "", "le lien"},
	} {
		splices, err := o.ReplaceText(tt.r, tt.value)
		if got := applied(t, o, splices, err).Paragraphs[tt.r.Paragraph].Text; got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
	for name, r := range map[string]Range{
		"a computed field": {3, 0, 6}, "a tab": {4, 4, 9}, "nothing": {0, 1, 1}, "past the end": {0, 0, 99}, "no paragraph": {99, 0, 1}, "backwards": {0, 3, 1},
	} {
		if _, err := o.ReplaceText(r, "x"); !errors.Is(err, ErrRange) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestControls(t *testing.T) {
	o := scanTest(t, testBody)
	spec := ControlSpec{Tag: "f", Title: `L'"été" <1>`, ID: 7}
	for _, r := range []Range{{0, 0, 10}, {0, 0, 4}, {0, 1, 3}, {0, 3, 7}, {4, 0, 1}, {4, 7, 10}} {
		splices, err := o.WrapControl(r, spec)
		wrapped := applied(t, o, splices, err)
		if got := wrapped.Paragraphs[r.Paragraph].Text; got != o.Paragraphs[r.Paragraph].Text {
			t.Errorf("wrapping %v changes the text: %q", r, got)
		}
		if c := wrapped.Controls; len(c) != 1 || c[0].Tag != "f" || c[0].Paragraph != r.Paragraph || c[0].From != r.From || c[0].To != r.To {
			t.Errorf("wrapping %v: %+v", r, c)
		}
		bare := applied(t, wrapped, wrapped.UnwrapControls(func(tag string) bool { return tag == "f" }), nil)
		if len(bare.Controls) != 0 || bare.Paragraphs[r.Paragraph].Text != o.Paragraphs[r.Paragraph].Text {
			t.Errorf("unwrapping %v: %+v", r, bare.Controls)
		}
	}
	if _, err := o.WrapControl(Range{5, 2, 8}, spec); !errors.Is(err, ErrRange) {
		t.Errorf("a selection crossing a link: %v", err)
	}
	if _, err := o.WrapControl(Range{0, 0, 1}, ControlSpec{Tag: strings.Repeat("x", MaxTagLength+1)}); err == nil {
		t.Error("a tag too long for Word")
	}
}

func TestInsertControl(t *testing.T) {
	o := scanTest(t, testBody)
	for _, tt := range []struct {
		name      string
		paragraph int
		at        int
		text      string
		props     string // formatting expected right before the value
	}{
		{"start", 0, 0, "X grasmaigre", `<w:rPr><w:b/></w:rPr>`},
		{"middle", 0, 2, "gr X asmaigre", `<w:rPr><w:b/></w:rPr>`},
		{"between styles", 0, 4, "gras X maigre", `<w:rPr><w:b/></w:rPr>`},
		{"end", 0, 10, "grasmaigre X", `<w:r>`},
		{"paragraph of one tag", 1, 0, "X", `<w:r>`},
		{"empty paragraph with a style", 2, 0, "X", `<w:rPr><w:i/></w:rPr>`},
	} {
		splices, err := o.InsertControl(Range{tt.paragraph, tt.at, tt.at}, ControlSpec{Tag: "f", ID: 1}, "X")
		out := applied(t, o, splices, err)
		if got := out.Paragraphs[tt.paragraph].Text; got != tt.text {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.text)
		}
		if !strings.Contains(string(out.Raw), tt.props+`<w:t xml:space="preserve">X</w:t>`) {
			t.Errorf("%s: wrong formatting: %s", tt.name, out.Raw)
		}
		if c := out.Controls; len(c) != 1 || c[0].To-c[0].From != 1 {
			t.Errorf("%s: %+v", tt.name, c)
		}
	}
	if _, err := o.InsertControl(Range{3, 6, 6}, ControlSpec{Tag: "f"}, "X"); !errors.Is(err, ErrRange) {
		t.Errorf("inside a computed field: %v", err)
	}
}

func TestSpacesAround(t *testing.T) {
	for _, tt := range []struct {
		before, after string // the text on each side of the insertion
		want          string
	}{
		{"Conclusions", "", "Conclusions X"},
		{"Le ", ", à midi", "Le X, à midi"},
		{"Lausanne,", "le soir", "Lausanne, X le soir"},
		{"d’", " ici", "d’X ici"},
		{"(", ")", "(X)"},
		{"CH-", "", "CH-X"},
		{"", "(suite)", "X (suite)"},
		{"", "", "X"},
	} {
		left, right := spacesAround([]rune(tt.before+tt.after), utf8.RuneCountInString(tt.before))
		if got := tt.before + left + "X" + right + tt.after; got != tt.want {
			t.Errorf("%q, want %q", got, tt.want)
		}
	}
}

func TestRepeatRow(t *testing.T) {
	o := scanTest(t, testBody)
	var items [][]Splice
	for _, v := range []string{"A", "B", "C"} {
		s, err := o.ReplaceText(Range{8, 0, 2}, v)
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, s)
	}
	rows, err := o.RepeatRow(1, items)
	out := applied(t, o, []Splice{rows}, err)
	var texts []string
	for _, p := range out.Paragraphs {
		if p.Text != "" && p.Row != None {
			texts = append(texts, p.Text)
		}
	}
	if got := strings.Join(texts, " "); got != "Titre A B C deux" {
		t.Errorf("rows: %q", got)
	}
	if n := bytes.Count(out.Raw, []byte("w14:paraId")); n != 2 {
		t.Errorf("the copies keep no unique identifier: %d", n)
	}
	outside, _ := o.ReplaceText(Range{10, 0, 1}, "x")
	if _, err := o.RepeatRow(1, [][]Splice{outside}); err == nil {
		t.Error("an edit outside the repeated row")
	}
}

func readFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("ooxmltest/felling-note.docx")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// entries returns the content of each entry of an archive.
func entries(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, _ := io.ReadAll(rc)
		_ = rc.Close()
		out[f.Name] = string(content)
	}
	return out
}

// TestPackageKeepsTheRest edits one part of a letter saved by Word: every
// other part is byte for byte the same, and so is that part but the edit.
func TestPackageKeepsTheRest(t *testing.T) {
	raw := readFixture(t)
	pkg, err := Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	o, err := pkg.Outline(DocumentPart)
	if err != nil {
		t.Fatal(err)
	}
	splices, err := o.ReplaceText(Range{27, 0, 7}, "Chêne")
	if err != nil {
		t.Fatal(err)
	}
	if err := pkg.Edit(DocumentPart, o, splices); err != nil {
		t.Fatal(err)
	}
	out, err := pkg.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	before, after := entries(t, raw), entries(t, out)
	for name, content := range before {
		if name == DocumentPart {
			content = strings.Replace(content, "Tilleul à", "Chêne à", 1)
			after[name] = strings.Replace(after[name], ` xml:space="preserve">Chêne à`, `>Chêne à`, 1)
		}
		if after[name] != content {
			t.Errorf("%s changed", name)
		}
	}
	if len(before) != len(after) {
		t.Errorf("%d entries, %d before", len(after), len(before))
	}
}

// archive writes a DOCX of the given parts, a valid content type added.
func archive(t *testing.T, parts ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, p := range parts {
		w, err := zw.Create(p[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, p[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOpenRefuses(t *testing.T) {
	types, body := [2]string{contentTypesPart, mainContentType}, [2]string{DocumentPart, testBody}
	macros := [2]string{contentTypesPart, "application/vnd.ms-word.document.macroEnabled.main+xml"}
	for name, raw := range map[string][]byte{
		"a text file":       []byte("bonjour"),
		"no body":           archive(t, types),
		"macros":            archive(t, macros, body),
		"a duplicate":       archive(t, types, body, body),
		"a compressed bomb": archive(t, types, body, [2]string{"word/media/x", strings.Repeat("0", maxPartSize+1)}),
	} {
		if _, err := Open(raw); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Open(archive(t, types, body)); err != nil {
		t.Errorf("a minimal document: %v", err)
	}
}

func TestExternalContent(t *testing.T) {
	rels := func(kind string) [2]string {
		return [2]string{"word/_rels/document.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` +
			kind + `" Target="http://192.0.2.1/x" TargetMode="External"/></Relationships>`}
	}
	for kind, want := range map[string]string{"hyperlink": "", "attachedTemplate": "", "image": "image", "oleObject": "oleObject"} {
		pkg, err := Open(archive(t, [2]string{contentTypesPart, mainContentType}, [2]string{DocumentPart, testBody}, rels(kind)))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := pkg.ExternalContent(); err != nil || got != want {
			t.Errorf("%s: %q %v", kind, got, err)
		}
	}
}
