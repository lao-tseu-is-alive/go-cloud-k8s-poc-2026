package lettertemplate

import (
	"time"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
)

const (
	// MimeDOCX is the media type of a Word document.
	MimeDOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	// MaxLetterBytes bounds an uploaded letter, compressed (ooxml bounds it
	// once decompressed).
	MaxLetterBytes = 20 << 20

	defaultDocumentType  = "OUTGOING_LETTER"
	maxNameLength        = 200
	maxDescriptionLength = 2000
)

// Template is a Word letter with fields, for the cases of one type.
type Template struct {
	// ID is the template identity, also its code in the reference log.
	ID uuid.UUID `db:"id"`
	// CaseTypeID is the type of the cases it serves; fixed at creation.
	CaseTypeID uuid.UUID `db:"case_type_id"`
	// CaseTypeCode is the code of that type.
	CaseTypeCode string `db:"case_type_code"`
	// CaseTypeLabel is the label of that type.
	CaseTypeLabel string `db:"case_type_label"`
	// DocumentTypeCode is the type given to the documents it produces.
	DocumentTypeCode string `db:"document_type_code"`
	// Name is unique among the templates of the case type.
	Name string `db:"name"`
	// Description helps employees choose.
	Description string `db:"description"`
	// IsActive offers the template on the cases.
	IsActive bool `db:"is_active"`
	// CreatedAt is the database insertion time.
	CreatedAt time.Time `db:"created_at"`
	// CreatedBy is the operator who created it.
	CreatedBy string `db:"created_by"`

	// Current is the last version, hydrated on every path.
	Current *Version `db:"-"`
}

// Version is an immutable state of a template.
type Version struct {
	// ID is the version identity, recorded with each letter it produces.
	ID uuid.UUID `db:"id"`
	// TemplateID is the template.
	TemplateID uuid.UUID `db:"template_id"`
	// VersionNo numbers the versions of a template from 1.
	VersionNo int32 `db:"version_no"`
	// SourceBlobID is the letter as it was uploaded.
	SourceBlobID uuid.UUID `db:"source_blob_id"`
	// SourceRef is where the bytes of the uploaded letter are.
	SourceRef string `db:"source_ref"`
	// DocumentBlobID is the working copy: the letter with its fields.
	DocumentBlobID uuid.UUID `db:"document_blob_id"`
	// DocumentRef is where the bytes of the working copy are.
	DocumentRef string `db:"document_ref"`
	// FieldCodes are the fields the letter uses.
	FieldCodes []string `db:"field_codes"`
	// Comment says what changed.
	Comment string `db:"comment"`
	// CreatedAt is the database insertion time.
	CreatedAt time.Time `db:"created_at"`
	// CreatedBy is the operator who saved it.
	CreatedBy string `db:"created_by"`
}

// CreateInput holds a new template.
type CreateInput struct {
	// Name is required and unique among the templates of the case type.
	Name string
	// Description is optional.
	Description string
	// CaseTypeCode is the type of the cases it serves.
	CaseTypeCode string
	// DocumentTypeCode is an active document type; empty means OUTGOING_LETTER.
	DocumentTypeCode string
	// ContentBlobID is the uploaded letter.
	ContentBlobID uuid.UUID
	// Placements are its fields.
	Placements []Placement
	// OperatorID is the authenticated caller, set server-side.
	OperatorID string
	// Reason is the justification recorded in the reference log.
	Reason string
}

// VersionInput holds a new version of a template.
type VersionInput struct {
	// TemplateID is the template.
	TemplateID uuid.UUID
	// ExpectedVersionNo is the last version the caller read; another one saved
	// meanwhile is apperr.ErrStaleVersion.
	ExpectedVersionNo int32
	// ContentBlobID is a newly uploaded letter; nil keeps the letter of the last version.
	ContentBlobID *uuid.UUID
	// Placements are all the fields of the version.
	Placements []Placement
	// OperatorID is the authenticated caller, set server-side.
	OperatorID string
	// Comment says what changed; also the reason in the reference log.
	Comment string
}

// UpdateInput changes how a template is offered; nil fields are unchanged.
type UpdateInput struct {
	// ID is the template.
	ID uuid.UUID
	// Name replaces the name.
	Name *string
	// Description replaces the description.
	Description *string
	// IsActive offers or withdraws the template.
	IsActive *bool
	// OperatorID is the authenticated caller, set server-side.
	OperatorID string
	// Reason is the justification recorded in the reference log.
	Reason string
}

// GenerateInput asks for a letter on a case.
type GenerateInput struct {
	// CaseID is an open case of the template's type.
	CaseID uuid.UUID
	// TemplateID is an active template.
	TemplateID uuid.UUID
	// Title is the title of the document; empty means the template's name.
	Title string
	// OperatorID is the authenticated caller, set server-side.
	OperatorID string
}

// GenerateResult is a produced letter.
type GenerateResult struct {
	// Document is the new draft document of the case.
	Document *document.Document
	// Notices are the points to check before sending the letter.
	Notices []Notice
}
