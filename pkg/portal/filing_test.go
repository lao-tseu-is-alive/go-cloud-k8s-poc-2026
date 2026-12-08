package portal

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestExcerpt checks that a long filing text is cut for the case description.
func TestExcerpt(t *testing.T) {
	if got := excerpt("court"); got != "court" {
		t.Errorf("a short text is kept: %q", got)
	}
	long := strings.Repeat("é", descriptionCut+10)
	got := excerpt(long)
	if utf8.RuneCountInString(got) != descriptionCut || !strings.HasSuffix(got, "…") {
		t.Errorf("a long text is cut at %d runes with an ellipsis: %d", descriptionCut, utf8.RuneCountInString(got))
	}
}

// TestNormalizeAttachments checks the attachment rules shared by answers and filings.
func TestNormalizeAttachments(t *testing.T) {
	list := []Attachment{{ContentBlobID: [16]byte{1}, Title: "  Photo  "}}
	if err := normalizeAttachments(list); err != nil || list[0].Title != "Photo" {
		t.Fatalf("a valid attachment is trimmed: %+v (%v)", list, err)
	}
	if err := normalizeAttachments(append(list, list[0])); err == nil {
		t.Error("the same file twice is refused")
	}
	if err := normalizeAttachments([]Attachment{{Title: "x"}}); err == nil {
		t.Error("an attachment without its upload is refused")
	}
}
