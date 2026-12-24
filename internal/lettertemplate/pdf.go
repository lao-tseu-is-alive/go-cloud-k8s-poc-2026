package lettertemplate

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
)

// ErrNoConverter is returned when no conversion service is configured.
var ErrNoConverter = errors.New("no PDF conversion service is configured")

// PDFConverter converts a DOCX to PDF (internal/platform/gotenberg).
type PDFConverter interface {
	// ConvertDOCX returns the PDF of a DOCX.
	ConvertDOCX(ctx context.Context, docx []byte) ([]byte, error)
}

const stylesPart = "word/styles.xml"

// ConvertsPDF reports whether a conversion service is configured.
func (s *Service) ConvertsPDF() bool { return s.pdf != nil }

// PDF converts a DOCX document, its current version or versionID, for an
// operator who may read it (recorded as a download). The PDF is not stored.
func (s *Service) PDF(ctx context.Context, operatorID string, documentID uuid.UUID, versionID *uuid.UUID) ([]byte, error) {
	if s.pdf == nil {
		return nil, ErrNoConverter
	}
	blob, err := s.documents.Content(ctx, operatorID, documentID, versionID)
	if err != nil {
		return nil, err
	}
	if blob.MimeType != MimeDOCX {
		return nil, fmt.Errorf("%w: only a Word document (DOCX) is converted", apperr.ErrInvalidInput)
	}
	docx, err := s.readBytes(ctx, blob.StorageRef)
	if err != nil {
		return nil, err
	}
	return s.convert(ctx, docx)
}

// convert returns the PDF of a DOCX; a converter is configured.
func (s *Service) convert(ctx context.Context, docx []byte) ([]byte, error) {
	docx, err := forLibreOffice(docx)
	if err != nil {
		return nil, err
	}
	return s.pdf.ConvertDOCX(ctx, docx)
}

// forLibreOffice prepares the copy sent to the converter; the document itself
// is unchanged. A document linking to outside content is refused (openLetter).
// LibreOffice confuses a style named exactly "Heading" with its own and loses
// its bold: the copy gives it another name (styles refer to each other by id).
func forLibreOffice(docx []byte) ([]byte, error) {
	pkg, _, err := openLetter(docx)
	if err != nil {
		return nil, err
	}
	pkg.Replace(stylesPart, `<w:name w:val="Heading"/>`, `<w:name w:val="Heading (Goéland)"/>`)
	return pkg.Bytes()
}
