// Package ooxmltest gives the tests of other packages an invented Word letter.
package ooxmltest

import (
	_ "embed"
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml"
)

//go:embed felling-note.docx
var fellingNote []byte

// FellingNote returns an invented tree-felling letter saved by Word.
func FellingNote() []byte { return append([]byte(nil), fellingNote...) }

// FellingNoteWith returns the letter with word in place of its parcel number
// (paragraph 13): a content blob is unique by its bytes, so a test that stores
// the letter needs one of its own.
func FellingNoteWith(t testing.TB, word string) []byte {
	t.Helper()
	pkg, err := ooxml.Open(FellingNote())
	if err != nil {
		t.Fatal(err)
	}
	outline, err := pkg.Outline(ooxml.DocumentPart)
	if err != nil {
		t.Fatal(err)
	}
	splices, err := outline.ReplaceText(ooxml.Range{Paragraph: 13, From: 0, To: 4}, word)
	if err != nil {
		t.Fatal(err)
	}
	if err := pkg.Edit(ooxml.DocumentPart, outline, splices); err != nil {
		t.Fatal(err)
	}
	letter, err := pkg.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return letter
}
