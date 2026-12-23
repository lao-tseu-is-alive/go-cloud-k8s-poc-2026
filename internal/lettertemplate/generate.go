package lettertemplate

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/casefile/guard"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// checkCase requires CONTRIBUTE on the case and an open, unlocked case.
func checkCase(ctx context.Context, tx pgx.Tx, in GenerateInput) error {
	if err := rights.EnsureAccessTx(ctx, tx, in.OperatorID, in.CaseID, rights.LevelContribute); err != nil {
		return err
	}
	return guard.EnsureOpenCaseTx(ctx, tx, in.CaseID)
}

// Generate produces a letter from the last version of a template and deposits
// it on the case as a draft document owned by the operator. Nothing is
// deposited when a required field has no value (apperr.ErrInvalidState, naming
// every such field).
func (s *Service) Generate(ctx context.Context, in GenerateInput) (*GenerateResult, error) {
	t, err := loadTemplate(ctx, s.pool, getTemplateSQL, in.TemplateID)
	if err != nil {
		return nil, err
	}
	if !t.IsActive {
		return nil, fmt.Errorf("%w: the template %q is no longer offered", apperr.ErrInvalidState, t.Name)
	}
	if in.Title = strings.TrimSpace(in.Title); in.Title == "" {
		in.Title = t.Name
	}
	if utf8.RuneCountInString(in.Title) > document.MaxTitleLength {
		return nil, fmt.Errorf("%w: the title holds at most %d characters", apperr.ErrInvalidInput, document.MaxTitleLength)
	}
	values, err := s.readValues(ctx, in, t)
	if err != nil {
		return nil, err
	}
	docx, err := s.readBytes(ctx, t.Current.DocumentRef)
	if err != nil {
		return nil, err
	}
	letter, notices, err := fill(docx, values)
	if err != nil {
		return nil, err
	}
	blob, err := s.ingest(ctx, letter, in.OperatorID)
	if err != nil {
		return nil, err
	}
	id, err := s.deposit(ctx, in, t, blob.ID)
	if err != nil {
		return nil, err
	}
	doc, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read the deposited letter: %w", err)
	}
	return &GenerateResult{Document: doc, Notices: notices}, nil
}

// deposit creates the draft document; the case is checked again, since it may
// have been closed while the letter was written.
func (s *Service) deposit(ctx context.Context, in GenerateInput, t *Template, blobID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := sqlkit.InTx(ctx, s.pool, "deposit letter", func(tx pgx.Tx) error {
		if err := checkCase(ctx, tx, in); err != nil {
			return err
		}
		doc, _, err := document.DepositTx(ctx, tx, document.DepositInput{
			CaseID: in.CaseID, DocumentTypeCode: t.DocumentTypeCode, Title: in.Title, ContentBlobID: blobID,
			OperatorID: in.OperatorID, EmployeeDraft: true,
			Origin: map[string]any{
				"letter_template_id": t.ID.String(), "letter_template_name": t.Name,
				"letter_template_version_id": t.Current.ID.String(), "letter_template_version_no": t.Current.VersionNo,
			},
		})
		if err != nil {
			return err
		}
		id = doc.ID
		return nil
	})
	return id, err
}
