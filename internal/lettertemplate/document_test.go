package lettertemplate

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml/ooxmltest"
)

const headerPart = "word/header2.xml"

// at places a field on the first occurrence of text in a paragraph.
func at(t *testing.T, letter *Letter, code, part string, paragraph int, text string) Placement {
	t.Helper()
	p, ok := outlineOf(letter.Parts, part).Paragraph(paragraph)
	before, _, found := strings.Cut(p.Text, text)
	if !ok || !found {
		t.Fatalf("no %q in paragraph %d of %s", text, paragraph, part)
	}
	from := utf8.RuneCountInString(before)
	return Placement{code, part, ooxml.Range{Paragraph: paragraph, From: from, To: from + utf8.RuneCountInString(text)}}
}

// fellingPlacements put fields in a sentence, in cells, in the header, at an
// insertion point and on the row of the trees.
func fellingPlacements(t *testing.T, letter *Letter) []Placement {
	body := ooxml.DocumentPart
	return []Placement{
		at(t, letter, fieldCaseReference, body, 2, "900001"),
		at(t, letter, fieldCaseTitle, body, 3, outlineOf(letter.Parts, body).Paragraphs[3].Text),
		at(t, letter, prefixOwner+partName, body, 11, "Commune de Goéland-sur-Lac"),
		at(t, letter, prefixOwner+partName, body, 17, "la Municipalité"),
		at(t, letter, fieldThingNames, headerPart, 7, "ARBRES"),
		{prefixRequester + partComplement, body, ooxml.Range{Paragraph: 14, From: 12, To: 12}},
		at(t, letter, listTrees+columnReference, body, 26, "900101"),
		at(t, letter, listTrees+columnName, body, 27, "Tilleul à petites feuilles"),
	}
}

func prepareFixture(t *testing.T) []byte {
	t.Helper()
	pkg, letter, err := readLetter(ooxmltest.FellingNote())
	if err != nil {
		t.Fatal(err)
	}
	docx, err := prepare(pkg, letter, fellingPlacements(t, letter))
	if err != nil {
		t.Fatal(err)
	}
	return docx
}

// texts returns the text of every paragraph of a part of a letter.
func texts(t *testing.T, docx []byte, part string) []string {
	t.Helper()
	_, parts, err := openLetter(docx)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range outlineOf(parts, part).Paragraphs {
		out = append(out, p.Text)
	}
	return out
}

func fellingValues() Values {
	tree := func(ref, name string) map[string]string {
		return map[string]string{listTrees + columnReference: ref, listTrees + columnName: name}
	}
	return Values{
		Texts: map[string]string{
			fieldCaseReference: "2030-7", fieldCaseTitle: "Abattage <urgent> & remplacement", prefixOwner + partName: "Hoirie Exemple",
			fieldThingNames: "Parc Inventé", prefixRequester + partComplement: "p.a. Agence",
		},
		Lists:   map[string][]map[string]string{listTrees: {tree("T1", "Chêne"), tree("T2", "Érable")}},
		Several: []string{prefixOwner + partName},
	}
}

func TestFill(t *testing.T) {
	out, notices, err := fill(prepareFixture(t), fellingValues())
	if err != nil {
		t.Fatal(err)
	}
	body := texts(t, out, ooxml.DocumentPart)
	for i, want := range map[int]string{
		2: "IdAff 2030-7", 3: "Abattage <urgent> & remplacement", 11: "Hoirie Exemple", 14: "Observations p.a. Agence",
		17: "En vertu des lois et règlements cantonaux et communaux en vigueur, nous proposons à Hoirie Exemple de\u00a0: ",
		26: "T1", 27: "Chêne", 28: "110", 33: "T2", 34: "Érable", 35: "110",
		42: "Validation service effectuée le 11.03.2030 par Dominique Fictif",
	} {
		if body[i] != want {
			t.Errorf("paragraph %d: %q, want %q", i, body[i], want)
		}
	}
	if joined := strings.Join(body, "|"); strings.Contains(joined, "Bouleau verruqueux") || strings.Contains(joined, "Hêtre commun") {
		t.Error("the example rows are removed")
	}
	if got := texts(t, out, headerPart)[7]; !strings.HasPrefix(got, "Parc Inventé\n") {
		t.Errorf("header: %q", got)
	}
	if want := []Notice{{NoticeSeveral, prefixOwner + partName}}; !slices.Equal(notices, want) {
		t.Errorf("notices: %v", notices)
	}
	_, parts, _ := openLetter(out)
	if found, _ := findPlacements(parts); len(found) != 0 {
		t.Errorf("a produced letter keeps no field: %v", found)
	}
}

func TestFillMissing(t *testing.T) {
	values := fellingValues()
	delete(values.Texts, fieldCaseReference)
	values.Texts[prefixOwner+partName] = "  "
	values.Lists[listTrees][1][listTrees+columnName] = ""
	_, _, err := fill(prepareFixture(t), values)
	if !errors.Is(err, apperr.ErrInvalidState) {
		t.Fatalf("missing values: %v", err)
	}
	for _, name := range []string{fieldCaseReference, prefixOwner + partName, "line 2 (trees[].name)"} {
		if strings.Count(err.Error(), name) != 1 {
			t.Errorf("the refusal names %s once: %v", name, err)
		}
	}

	values = fellingValues()
	values.Texts[prefixRequester+partComplement], values.Lists[listTrees] = "", nil
	out, notices, err := fill(prepareFixture(t), values)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(notices, Notice{NoticeEmpty, listTrees}) || !slices.Contains(notices, Notice{NoticeEmpty, prefixRequester + partComplement}) {
		t.Errorf("blank places are reported: %v", notices)
	}
	if body := texts(t, out, ooxml.DocumentPart); body[27] != "" || body[28] != "110" || !strings.HasPrefix(body[35], "Validation service") {
		t.Errorf("an empty list keeps one row to complete: %q", body[26:36])
	}
}

// TestReadLetterFindsFields reads a template back, as after an edit in Word:
// same fields, same places, no control left in the letter.
func TestReadLetterFindsFields(t *testing.T) {
	_, source, _ := readLetter(ooxmltest.FellingNote())
	docx := prepareFixture(t)
	pkg, letter, err := readLetter(docx)
	if err != nil {
		t.Fatal(err)
	}
	want := fellingPlacements(t, source)
	if len(letter.Placements) != len(want) {
		t.Fatalf("%d fields found, %d placed", len(letter.Placements), len(want))
	}
	for _, p := range want {
		if !p.Range.Empty() && !slices.Contains(letter.Placements, p) {
			t.Errorf("%v not found", p)
		}
	}
	again, err := prepare(pkg, letter, letter.Placements)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(texts(t, again, ooxml.DocumentPart), texts(t, docx, ooxml.DocumentPart)) {
		t.Error("preparing it again changes the letter")
	}
}

func TestPrepareRefuses(t *testing.T) {
	body := ooxml.DocumentPart
	name := func(t *testing.T, l *Letter) Placement { return at(t, l, listTrees+columnName, body, 27, "Tilleul") }
	for want, build := range map[string]func(*testing.T, *Letter) []Placement{
		"1 to 300 fields": func(*testing.T, *Letter) []Placement { return nil },
		"not a field": func(t *testing.T, l *Letter) []Placement {
			return []Placement{at(t, l, "case.unknown", body, 2, "900001")}
		},
		"overlap": func(t *testing.T, l *Letter) []Placement {
			return []Placement{at(t, l, fieldCaseReference, body, 2, "900001"), at(t, l, fieldCaseTitle, body, 2, "00")}
		},
		"no part": func(*testing.T, *Letter) []Placement {
			return []Placement{{fieldDate, "word/x.xml", ooxml.Range{To: 1}}}
		},
		"must be placed on": func(t *testing.T, l *Letter) []Placement {
			return []Placement{at(t, l, listTrees+columnName, body, 14, "Obs")}
		},
		"one row of their": func(t *testing.T, l *Letter) []Placement {
			return []Placement{name(t, l), at(t, l, listTrees+columnReference, body, 33, "900102")}
		},
		"is on an example": func(t *testing.T, l *Letter) []Placement {
			return []Placement{name(t, l), at(t, l, fieldCaseTitle, body, 34, "Bouleau")}
		},
		"row repeated for": func(t *testing.T, l *Letter) []Placement {
			return []Placement{name(t, l), at(t, l, fieldCaseTitle, body, 26, "900101")}
		},
		"outside the text of": func(*testing.T, *Letter) []Placement {
			return []Placement{{fieldDate, body, ooxml.Range{Paragraph: 2, From: 4, To: 400}}}
		},
		"tab or a line break": func(t *testing.T, l *Letter) []Placement {
			return []Placement{at(t, l, fieldDate, headerPart, 7, "ARBRES\nReq")}
		},
	} {
		pkg, letter, err := readLetter(ooxmltest.FellingNote())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := prepare(pkg, letter, build(t, letter)); !errors.Is(err, apperr.ErrInvalidInput) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

// TestNestedTables covers a table inside a repeated row or an example row,
// which holds no field, and one in a text box, which is outlined once.
func TestNestedTables(t *testing.T) {
	para := func(text string) string { return "<w:p><w:r><w:t>" + text + "</w:t></w:r></w:p>" }
	table := func(rows ...string) string { return "<w:tbl>" + strings.Join(rows, "") + "</w:tbl>" }
	row := func(content string) string { return "<w:tr><w:tc>" + content + "</w:tc></w:tr>" }
	box := `<w:p><w:r><mc:AlternateContent><mc:Choice>` + table(row(para("boîte"))) + `</mc:Choice><mc:Fallback>` + table(row(para("boîte"))) + `</mc:Fallback></mc:AlternateContent></w:r></w:p>`
	outline, err := ooxml.Scan([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><w:body>` +
		table(row(para("Tilleul")+table(row(para("dedans")))+para("")), row(para("Bouleau")+table(row(para("dedans")))+para(""))) + box + `</w:body></w:document>`))
	if err != nil {
		t.Fatal(err)
	}
	parts := []LetterPart{{Name: ooxml.DocumentPart, Outline: outline}}
	field := func(code string, paragraph int) Placement {
		return Placement{code, ooxml.DocumentPart, ooxml.Range{Paragraph: paragraph, From: 0, To: 3}}
	}
	model := field(listTrees+columnName, 0)
	for name, tt := range map[string]struct {
		placements []Placement
		want       string
	}{
		"in the repeated row":            {[]Placement{model, field(fieldDate, 1)}, "in a table inside the row"},
		"in an example row":              {[]Placement{model, field(fieldDate, 4)}, "is on an example row"},
		"a nested row, nothing repeated": {[]Placement{field(fieldDate, 1)}, ""},
		"a nested row repeated":          {[]Placement{field(listTrees+columnName, 1)}, ""},
	} {
		_, err := findRepeats(parts, tt.placements)
		if (err == nil) != (tt.want == "") || err != nil && !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	tables := 0
	for _, b := range OutlineToProto(&Letter{Parts: parts}).Parts[0].Blocks {
		if b.GetTable() != nil {
			tables++
		}
	}
	if tables != 2 {
		t.Errorf("%d tables outlined, want the letter's and the one of the text box", tables)
	}
}

func TestCatalogue(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range Catalogue() {
		if f.Code == "" || f.Label == "" || seen[f.Code] || len(f.Code) > ooxml.MaxTagLength {
			t.Errorf("field %+v is unnamed, duplicated or too long for Word", f)
		}
		if f.List != strings.HasSuffix(f.Code, listMark) || !f.List && f.Sample == "" {
			t.Errorf("field %+v: wrong kind or no sample", f)
		}
		if list := f.ListCode(); list != "" && !seen[list] {
			t.Errorf("column %s comes before its list", f.Code)
		}
		seen[f.Code] = true
	}
}

func TestOutlineToProto(t *testing.T) {
	_, letter, err := readLetter(prepareFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	out := OutlineToProto(letter)
	if out.Parts[0].Kind != goelandv1.LetterPartKind_LETTER_PART_KIND_HEADER || out.Parts[1].Kind != goelandv1.LetterPartKind_LETTER_PART_KIND_BODY {
		t.Errorf("headers come first, those without text are left out: %v", out.Parts)
	}
	var rows []*goelandv1.LetterRow
	paragraphs := 0
	for _, b := range out.Parts[1].Blocks {
		if b.GetParagraph() != nil {
			paragraphs++
		}
		rows = append(rows, b.GetTable().GetRows()...)
	}
	if paragraphs == 0 || len(rows) != 14 {
		t.Fatalf("%d paragraphs outside tables, %d rows", paragraphs, len(rows))
	}
	if trees := rows[9]; !slices.Equal(trees.SampleRows, []int32{10, 11, 12}) || trees.Cells[1].Blocks[0].GetParagraph().Texts[0].Text != "Tilleul à petites feuilles" {
		t.Errorf("the row of the trees: %v", trees)
	}
	if len(out.Placements) != 8 {
		t.Errorf("placements: %v", out.Placements)
	}
}

func TestFrenchDate(t *testing.T) {
	for in, want := range map[time.Time]string{
		time.Date(2030, 2, 28, 23, 30, 0, 0, time.UTC): "1er mars 2030",
		time.Date(2030, 8, 15, 12, 0, 0, 0, time.UTC):  "15 août 2030",
	} {
		if got := frenchDate(in); got != want {
			t.Errorf("%v: %q, want %q", in, got, want)
		}
	}
}

func TestActorTexts(t *testing.T) {
	got := actorTexts(&actorRow{Name: "Exemple SA", Street: "Rue Inventée", HouseNumber: "3", PostalCode: "1000", Locality: "Goéland", CountryCode: "CH"})
	if got[partAddress] != "Rue Inventée 3\n1000 Goéland" || got[partComplement] != "" {
		t.Errorf("Swiss address: %q", got)
	}
	got = actorTexts(&actorRow{Name: "X", Street: "Rue", Complement: "p.a. Y", PostalCode: "74000", Locality: "Annecy", CountryCode: "FR"})
	if got[partAddress] != "p.a. Y\nRue\nFR-74000 Annecy" {
		t.Errorf("foreign address: %q", got)
	}
	if got := actorTexts(&actorRow{Name: "X"}); got[partAddress] != "" {
		t.Errorf("no address: %q", got)
	}
}

func TestForLibreOffice(t *testing.T) {
	out, err := forLibreOffice(ooxmltest.FellingNote())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(texts(t, out, ooxml.DocumentPart), texts(t, ooxmltest.FellingNote(), ooxml.DocumentPart)) {
		t.Error("the text of the copy changed")
	}
	if len(out) == len(ooxmltest.FellingNote()) {
		t.Error("the style named Heading is renamed")
	}
}
