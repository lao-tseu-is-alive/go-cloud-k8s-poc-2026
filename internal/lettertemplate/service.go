package lettertemplate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
)

// Service prepares the templates and produces the letters.
type Service struct {
	pool      *pgxpool.Pool
	documents *document.Service
	store     blobstore.Store
	pdf       PDFConverter
	log       *slog.Logger
}

// NewService builds a Service; the pool, the document service and the blob
// store are required. A nil converter offers no PDF; a nil logger falls back to
// slog.Default.
func NewService(pool *pgxpool.Pool, documents *document.Service, store blobstore.Store, pdf PDFConverter, log *slog.Logger) (*Service, error) {
	if pool == nil || documents == nil || store == nil {
		return nil, errors.New("letter templates: a pool, a document service and a blob store are required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{pool: pool, documents: documents, store: store, pdf: pdf, log: log}, nil
}

// List returns the templates, by case type and name.
func (s *Service) List(ctx context.Context, caseTypeCode string, includeInactive bool) ([]*Template, error) {
	rows, err := s.pool.Query(ctx, listTemplatesSQL, pgx.NamedArgs{"case_type_code": caseTypeCode, "include_inactive": includeInactive})
	if err != nil {
		return nil, fmt.Errorf("list letter templates: %w", err)
	}
	templates, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[Template])
	if err != nil {
		return nil, fmt.Errorf("list letter templates: %w", err)
	}
	return templates, hydrate(ctx, s.pool, templates)
}

// Get returns a template and its versions, newest first.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Template, []*Version, error) {
	t, err := loadTemplate(ctx, s.pool, getTemplateSQL, id)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.pool.Query(ctx, listVersionsSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, nil, fmt.Errorf("list letter template versions: %w", err)
	}
	versions, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[Version])
	if err != nil {
		return nil, nil, fmt.Errorf("list letter template versions: %w", err)
	}
	return t, versions, nil
}

// loadTemplate reads a template with its last version; query is getTemplateSQL
// or lockTemplateSQL.
func loadTemplate(ctx context.Context, q sqlkit.Querier, query string, id uuid.UUID) (*Template, error) {
	t, err := core.CollectReferenceRow[Template](q.Query(ctx, query, pgx.NamedArgs{"id": id}))
	if err != nil {
		return nil, fmt.Errorf("letter template %s: %w", id, err)
	}
	return t, hydrate(ctx, q, []*Template{t})
}

// hydrate sets the last version of each template.
func hydrate(ctx context.Context, q sqlkit.Querier, templates []*Template) error {
	ids := sqlkit.IDsOf(templates, func(t *Template) uuid.UUID { return t.ID })
	current, err := sqlkit.CollectIndexedTx(ctx, q, currentVersionsSQL, ids, func(v *Version) uuid.UUID { return v.TemplateID })
	if err != nil {
		return fmt.Errorf("letter template versions: %w", err)
	}
	for _, t := range templates {
		t.Current = current[t.ID]
	}
	return nil
}

// Outline reads an uploaded letter (blobID) or the last version of a template
// (templateID); exactly one is set.
func (s *Service) Outline(ctx context.Context, blobID, templateID *uuid.UUID, operatorID string) (*Letter, error) {
	docx, err := s.readSource(ctx, blobID, templateID, operatorID)
	if err != nil {
		return nil, err
	}
	_, letter, err := readLetter(docx)
	return letter, err
}

// readSource reads an uploaded letter (blobID) or the last version of a
// template (templateID); exactly one is set.
func (s *Service) readSource(ctx context.Context, blobID, templateID *uuid.UUID, operatorID string) ([]byte, error) {
	if (blobID == nil) == (templateID == nil) {
		return nil, fmt.Errorf("%w: name either an uploaded letter or a template", apperr.ErrInvalidInput)
	}
	if blobID != nil {
		return s.readUpload(ctx, *blobID, operatorID)
	}
	return s.readCurrent(ctx, *templateID)
}

// readUpload reads an uploaded letter the operator may use.
func (s *Service) readUpload(ctx context.Context, blobID uuid.UUID, operatorID string) ([]byte, error) {
	var blob *document.ContentBlob
	err := sqlkit.InTx(ctx, s.pool, "read uploaded letter", func(tx pgx.Tx) error {
		var err error
		blob, err = document.LockUploadTx(ctx, tx, blobID, operatorID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("uploaded letter: %w", err)
	}
	if blob.FileSizeBytes > MaxLetterBytes {
		return nil, fmt.Errorf("%w: a letter is at most %d MiB", apperr.ErrInvalidInput, MaxLetterBytes>>20)
	}
	return s.readBytes(ctx, blob.StorageRef)
}

// readCurrent reads the working copy of the last version of a template.
func (s *Service) readCurrent(ctx context.Context, templateID uuid.UUID) ([]byte, error) {
	t, err := loadTemplate(ctx, s.pool, getTemplateSQL, templateID)
	if err != nil {
		return nil, err
	}
	return s.readBytes(ctx, t.Current.DocumentRef)
}

// readBytes reads stored bytes. The bound leaves room for the controls added
// to a letter of the largest size.
func (s *Service) readBytes(ctx context.Context, ref string) ([]byte, error) {
	if ref == "" {
		return nil, fmt.Errorf("%w: the bytes of the letter are not stored here", apperr.ErrInvalidState)
	}
	obj, err := s.store.Get(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("open stored letter: %w", err)
	}
	defer func() { _ = obj.Close() }()
	docx, err := io.ReadAll(io.LimitReader(obj, 2*MaxLetterBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read stored letter: %w", err)
	}
	if len(docx) > 2*MaxLetterBytes {
		return nil, fmt.Errorf("%w: the letter is too large", apperr.ErrInvalidInput)
	}
	return docx, nil
}

// prepared is a letter ready to become a version.
type prepared struct {
	document uuid.UUID // the stored working copy
	codes    []string
}

// prepareVersion places the fields in a letter and stores the working copy.
func (s *Service) prepareVersion(ctx context.Context, docx []byte, placements []Placement, operatorID string) (prepared, error) {
	pkg, letter, err := readLetter(docx)
	if err != nil {
		return prepared{}, err
	}
	copied, err := prepare(pkg, letter, placements)
	if err != nil {
		return prepared{}, err
	}
	blob, err := s.ingest(ctx, copied, operatorID)
	if err != nil {
		return prepared{}, err
	}
	return prepared{document: blob.ID, codes: placedCodes(placements)}, nil
}

// ingest stores a DOCX made by the server for operatorID.
func (s *Service) ingest(ctx context.Context, docx []byte, operatorID string) (*document.ContentBlob, error) {
	res, err := s.documents.IngestContent(ctx, bytes.NewReader(docx), "document.docx", MimeDOCX, operatorID)
	if err != nil {
		return nil, fmt.Errorf("store the letter: %w", err)
	}
	return res.Blob, nil
}

// Create saves an uploaded letter as a template, version 1.
func (s *Service) Create(ctx context.Context, in CreateInput) (*Template, *core.ReferenceChange, error) {
	if in.DocumentTypeCode == "" {
		in.DocumentTypeCode = defaultDocumentType
	}
	if err := errors.Join(cleanName(&in.Name), cleanDescription(&in.Description)); err != nil {
		return nil, nil, err
	}
	docx, err := s.readUpload(ctx, in.ContentBlobID, in.OperatorID)
	if err != nil {
		return nil, nil, err
	}
	version, err := s.prepareVersion(ctx, docx, in.Placements, in.OperatorID)
	if err != nil {
		return nil, nil, err
	}
	id := uuid.New()
	return s.mutate(ctx, id, in.OperatorID, in.Reason, func(ctx context.Context, tx pgx.Tx) (*Template, error) {
		tag, err := tx.Exec(ctx, insertTemplateSQL, pgx.NamedArgs{
			"id": id, "name": in.Name, "description": in.Description, "operator_id": in.OperatorID,
			"case_type_code": in.CaseTypeCode, "document_type_code": in.DocumentTypeCode,
		})
		if err != nil {
			return nil, core.MapReferenceConflict(err, "letter template", in.Name)
		}
		if tag.RowsAffected() == 0 {
			return nil, fmt.Errorf("%w: unknown case type %q, or unknown or inactive document type %q", apperr.ErrInvalidInput, in.CaseTypeCode, in.DocumentTypeCode)
		}
		return nil, s.insertVersion(ctx, tx, newVersion{
			templateID: id, no: 1, upload: &in.ContentBlobID, prepared: version, comment: in.Reason, operatorID: in.OperatorID,
		})
	})
}

// AddVersion saves a new version of a template, from a new letter or from the
// letter of its last version. A version saved meanwhile is told before the
// letter is prepared, since the positions sent may not exist in the new one, and
// checked again under the lock.
func (s *Service) AddVersion(ctx context.Context, in VersionInput) (*Template, *core.ReferenceChange, error) {
	current, err := loadTemplate(ctx, s.pool, getTemplateSQL, in.TemplateID)
	if err != nil {
		return nil, nil, err
	}
	if err := ensureLastVersion(current, in.ExpectedVersionNo); err != nil {
		return nil, nil, err
	}
	var docx []byte
	if in.ContentBlobID != nil {
		docx, err = s.readUpload(ctx, *in.ContentBlobID, in.OperatorID)
	} else {
		docx, err = s.readBytes(ctx, current.Current.DocumentRef)
	}
	if err != nil {
		return nil, nil, err
	}
	version, err := s.prepareVersion(ctx, docx, in.Placements, in.OperatorID)
	if err != nil {
		return nil, nil, err
	}
	return s.mutate(ctx, in.TemplateID, in.OperatorID, in.Comment, func(ctx context.Context, tx pgx.Tx) (*Template, error) {
		before, err := loadTemplate(ctx, tx, lockTemplateSQL, in.TemplateID)
		if err != nil {
			return nil, err
		}
		if err := ensureLastVersion(before, in.ExpectedVersionNo); err != nil {
			return nil, err
		}
		return before, s.insertVersion(ctx, tx, newVersion{
			templateID: in.TemplateID, no: before.Current.VersionNo + 1, upload: in.ContentBlobID, source: before.Current.SourceBlobID,
			prepared: version, comment: in.Comment, operatorID: in.OperatorID,
		})
	})
}

// ensureLastVersion refuses a change prepared on another version than the last.
func ensureLastVersion(t *Template, expected int32) error {
	if t.Current.VersionNo != expected {
		return fmt.Errorf("%w: the template is at version %d", apperr.ErrStaleVersion, t.Current.VersionNo)
	}
	return nil
}

// newVersion is a version to insert. upload is a newly uploaded letter;
// without it, source is the letter of the version before.
type newVersion struct {
	templateID uuid.UUID
	no         int32
	upload     *uuid.UUID
	source     uuid.UUID
	prepared   prepared
	comment    string
	operatorID string
}

// insertVersion locks the blobs stored for this version, so they are not
// collected meanwhile, and inserts it. The letter kept from the version before
// needs no lock: that version holds it.
func (s *Service) insertVersion(ctx context.Context, tx pgx.Tx, v newVersion) error {
	if v.upload != nil {
		if _, err := document.LockUploadTx(ctx, tx, *v.upload, v.operatorID); err != nil {
			return fmt.Errorf("uploaded letter: %w", err)
		}
		v.source = *v.upload
	}
	if _, err := document.LockUploadTx(ctx, tx, v.prepared.document, v.operatorID); err != nil {
		return fmt.Errorf("prepared letter: %w", err)
	}
	if _, err := tx.Exec(ctx, insertVersionSQL, pgx.NamedArgs{
		"template_id": v.templateID, "version_no": v.no, "source_blob_id": v.source, "document_blob_id": v.prepared.document,
		"field_codes": v.prepared.codes, "comment": strings.TrimSpace(v.comment), "operator_id": v.operatorID,
	}); err != nil {
		return fmt.Errorf("insert letter template version: %w", err)
	}
	return nil
}

// Update changes the name, the description or the availability of a template.
func (s *Service) Update(ctx context.Context, in UpdateInput) (*Template, *core.ReferenceChange, error) {
	if in.Name == nil && in.Description == nil && in.IsActive == nil {
		return nil, nil, fmt.Errorf("%w: nothing to change", apperr.ErrInvalidInput)
	}
	return s.mutate(ctx, in.ID, in.OperatorID, in.Reason, func(ctx context.Context, tx pgx.Tx) (*Template, error) {
		before, err := loadTemplate(ctx, tx, lockTemplateSQL, in.ID)
		if err != nil {
			return nil, err
		}
		after := *before
		if in.Name != nil {
			after.Name = *in.Name
		}
		if in.Description != nil {
			after.Description = *in.Description
		}
		if in.IsActive != nil {
			after.IsActive = *in.IsActive
		}
		if err := errors.Join(cleanName(&after.Name), cleanDescription(&after.Description)); err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, updateTemplateSQL, pgx.NamedArgs{
			"id": in.ID, "name": after.Name, "description": after.Description, "is_active": after.IsActive,
		})
		return before, core.MapReferenceConflict(err, "letter template", after.Name)
	})
}

// mutate runs change in one transaction with its entry in the reference log;
// change returns the template before it (nil for a creation).
func (s *Service) mutate(ctx context.Context, id uuid.UUID, operatorID, reason string, change func(context.Context, pgx.Tx) (*Template, error)) (*Template, *core.ReferenceChange, error) {
	return core.MutateReference(ctx, s.pool, core.ReferenceMutation[Template]{
		Catalogue: core.CatalogueLetterTemplate, Code: id.String(), OperatorID: operatorID, Reason: reason, State: templateState,
		Apply: func(ctx context.Context, tx pgx.Tx) (*Template, *Template, error) {
			before, err := change(ctx, tx)
			if err != nil {
				return nil, nil, err
			}
			after, err := loadTemplate(ctx, tx, getTemplateSQL, id)
			return before, after, err
		},
	})
}

// templateState is the logged state of a template.
func templateState(t *Template) map[string]any {
	return map[string]any{
		"name": t.Name, "description": t.Description, "case_type_code": t.CaseTypeCode, "document_type_code": t.DocumentTypeCode,
		"is_active": t.IsActive, "version_no": t.Current.VersionNo, "field_codes": t.Current.FieldCodes,
		"source_blob_id": t.Current.SourceBlobID.String(), "document_blob_id": t.Current.DocumentBlobID.String(),
	}
}

// cleanName trims and checks a template name.
func cleanName(name *string) error {
	*name = strings.TrimSpace(*name)
	if n := utf8.RuneCountInString(*name); n == 0 || n > maxNameLength {
		return fmt.Errorf("%w: the name of a template holds 1 to %d characters", apperr.ErrInvalidInput, maxNameLength)
	}
	return nil
}

// cleanDescription trims and checks a template description.
func cleanDescription(text *string) error {
	*text = strings.TrimSpace(*text)
	if utf8.RuneCountInString(*text) > maxDescriptionLength {
		return fmt.Errorf("%w: the description of a template holds at most %d characters", apperr.ErrInvalidInput, maxDescriptionLength)
	}
	return nil
}

// VersionContent returns where the bytes of a version are and the name to save
// them under: the working copy, or the letter as it was uploaded (source).
func (s *Service) VersionContent(ctx context.Context, id uuid.UUID, versionNo int32, source bool) (blobID uuid.UUID, ref, filename string, err error) {
	t, versions, err := s.Get(ctx, id)
	if err != nil {
		return uuid.Nil, "", "", err
	}
	for _, v := range versions {
		if v.VersionNo != versionNo {
			continue
		}
		if source {
			return v.SourceBlobID, v.SourceRef, fmt.Sprintf("%s - original.docx", t.Name), nil
		}
		return v.DocumentBlobID, v.DocumentRef, fmt.Sprintf("%s - v%d.docx", t.Name, v.VersionNo), nil
	}
	return uuid.Nil, "", "", fmt.Errorf("%w: version %d of letter template %s", apperr.ErrNotFound, versionNo, id)
}
