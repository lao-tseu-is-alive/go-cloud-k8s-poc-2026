package lettertemplate

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

// PreviewInput is a letter to preview: an uploaded one or the last version of
// a template, exactly one of them, with the fields to fill.
type PreviewInput struct {
	// ContentBlobID is an uploaded letter.
	ContentBlobID *uuid.UUID
	// TemplateID is a template.
	TemplateID *uuid.UUID
	// Placements are the fields.
	Placements []Placement
	// OperatorID is the authenticated caller.
	OperatorID string
	// Long fills long texts and many rows.
	Long bool
	// PDF converts the letter.
	PDF bool
}

const (
	standardRows = 3
	longRows     = 25
	// longText ends the free texts of the long sample.
	longText = ", avec un texte volontairement long pour vérifier que la place prévue dans la lettre suffit"
)

// longParts are the ends of the codes whose values have no natural limit.
var longParts = []string{".title", ".thing_names", columnName, columnDescription, "." + partComplement}

// Preview fills a letter being prepared with the invented values of the
// catalogue. Nothing is stored.
func (s *Service) Preview(ctx context.Context, in PreviewInput) ([]byte, error) {
	if in.PDF && s.pdf == nil {
		return nil, fmt.Errorf("%w: %w", apperr.ErrInvalidState, ErrNoConverter)
	}
	docx, err := s.readSource(ctx, in.ContentBlobID, in.TemplateID, in.OperatorID)
	if err != nil {
		return nil, err
	}
	pkg, letter, err := readLetter(docx)
	if err != nil {
		return nil, err
	}
	template, err := prepare(pkg, letter, in.Placements)
	if err != nil {
		return nil, err
	}
	filled, _, err := fill(template, sampleValues(in.Long))
	if err != nil || !in.PDF {
		return filled, err
	}
	return s.convert(ctx, filled)
}

// sampleValues are the invented values of every field.
func sampleValues(long bool) Values {
	rows := standardRows
	if long {
		rows = longRows
	}
	values := Values{Texts: map[string]string{}, Lists: map[string][]map[string]string{}}
	for _, f := range catalogue {
		list := f.ListCode()
		switch {
		case f.List:
			for range rows {
				values.Lists[f.Code] = append(values.Lists[f.Code], map[string]string{})
			}
		case list == "":
			values.Texts[f.Code] = sampleOf(f, long)
		default:
			for i, row := range values.Lists[list] {
				row[f.Code] = sampleOf(f, long)
				if f.Code == list+columnNumber {
					row[f.Code] = strconv.Itoa(i + 1)
				}
			}
		}
	}
	return values
}

// sampleOf is the example of a field, made longer when its values can be.
func sampleOf(f Field, long bool) string {
	if long && slices.ContainsFunc(longParts, func(end string) bool { return strings.HasSuffix(f.Code, end) }) {
		return f.Sample + longText
	}
	return f.Sample
}
