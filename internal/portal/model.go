package portal

import (
	"time"

	"github.com/google/uuid"
)

// OperatorPrefix starts the operator id of a citizen ("portal:<actor id>").
const OperatorPrefix = "portal:"

// Citizen is the caller of the portal, resolved from its active account.
type Citizen struct {
	// AccountID is the portal account.
	AccountID uuid.UUID `db:"account_id"`
	// ActorID is the citizen's ACTOR subject.
	ActorID uuid.UUID `db:"actor_id"`
	// DisplayName is the actor's display label.
	DisplayName string `db:"display_name"`
}

// OperatorID is the citizen's operator id in the audit and the access log.
func (c Citizen) OperatorID() string { return OperatorPrefix + c.ActorID.String() }

// Account links a login of the portal to a citizen's ACTOR.
type Account struct {
	// ID is the account id.
	ID uuid.UUID `db:"id"`
	// ActorID is the citizen's ACTOR subject.
	ActorID uuid.UUID `db:"actor_id"`
	// ExternalID is the citizen's id at the identity provider.
	ExternalID string `db:"external_id"`
	// CreatedAt is when the account was created.
	CreatedAt time.Time `db:"created_at"`
	// CreatedBy is the administrator who created it.
	CreatedBy string `db:"created_by"`
	// DisabledAt is when it was disabled; nil while active.
	DisabledAt *time.Time `db:"disabled_at"`
	// DisabledBy is who disabled it; nil while active.
	DisabledBy *string `db:"disabled_by"`
	// DisabledReason says why it was disabled.
	DisabledReason string `db:"disabled_reason"`
}

// Request is one of the citizen's requests, as the citizen sees it.
type Request struct {
	// CaseID is the case.
	CaseID uuid.UUID `db:"case_id"`
	// Namespace is the namespace of the case reference.
	Namespace string `db:"business_ref_namespace"`
	// BusinessRef is the case reference.
	BusinessRef string `db:"business_ref"`
	// Title is the case title.
	Title string `db:"title"`
	// CaseTypeLabel is the label of the case type.
	CaseTypeLabel string `db:"case_type_label"`
	// Status is the case status (casefile.Status values).
	Status int16 `db:"status"`
	// OpenedAt is when the case was opened.
	OpenedAt time.Time `db:"opened_at"`
	// ClosedAt is when it was closed; nil while it is not.
	ClosedAt *time.Time `db:"closed_at"`
	// ServiceLabel is the label of the unit handling the case.
	ServiceLabel string `db:"service_label"`
	// Confidentiality is the case's confidentiality level, for the access log.
	Confidentiality int32 `db:"confidentiality_level"`
	// LastSharedAt is when something was last shared; nil when nothing was.
	LastSharedAt *time.Time `db:"last_shared_at"`
	// AwaitingAnswer counts the shared requests for more information not answered yet.
	AwaitingAnswer int32 `db:"awaiting_answer"`
	// Withdrawable tells a request the citizen filed whose triage task is still open (GLD-101).
	Withdrawable bool `db:"withdrawable"`
}

// CaseType is a kind of request a citizen may file on the portal (GLD-101).
type CaseType struct {
	// Code is the case type code.
	Code string `db:"code"`
	// Label is the label citizens see.
	Label string `db:"label"`
	// Help is the help text citizens see.
	Help string `db:"help"`
}

// FilingInput is a new request filed by a citizen (GLD-101).
type FilingInput struct {
	// CaseTypeCode is a type open to the portal.
	CaseTypeCode string
	// Title is the subject of the request, the case title.
	Title string
	// Text is the request itself.
	Text string
	// Attachments are the files sent with it.
	Attachments []Attachment
}

// WithdrawInput withdraws a request no employee has taken in charge (GLD-101).
type WithdrawInput struct {
	// CaseID is the request.
	CaseID uuid.UUID
	// Reason says why, shown to the employees.
	Reason string
}

// Step is a change of status of a request.
type Step struct {
	// Status is the status the case moved to.
	Status int16 `db:"status"`
	// At is when it moved.
	At time.Time `db:"at"`
}

// SharedEntry is a timeline entry shared with the citizen.
type SharedEntry struct {
	// ID is the entry.
	ID uuid.UUID `db:"id"`
	// Type is the entry type (timeline.EntryType values).
	Type int16 `db:"entry_type"`
	// Title is the entry title.
	Title string `db:"title"`
	// Body is the entry text.
	Body string `db:"body"`
	// OccurredAt is the business time of the entry.
	OccurredAt time.Time `db:"occurred_at"`
	// SharedAt is when it was shared.
	SharedAt time.Time `db:"shared_at"`
	// FromRequester tells an answer the citizen wrote.
	FromRequester bool `db:"from_requester"`
	// AnswersEntryID is the request an answer replies to; "" otherwise.
	AnswersEntryID string `db:"answers_entry_id"`
	// Answered tells a request the citizen has answered.
	Answered bool `db:"answered"`
	// VersionIDs are the shared versions the entry cites.
	VersionIDs []uuid.UUID `db:"version_ids"`
	// Filing tells the citizen's filing text (GLD-101).
	Filing bool `db:"filing"`
	// Acknowledgement tells the acknowledgement of a filing.
	Acknowledgement bool `db:"acknowledgement"`
}

// SharedDocument is a document version shared with the citizen.
type SharedDocument struct {
	// DocumentID is the document.
	DocumentID uuid.UUID `db:"document_id"`
	// VersionID is the shared version.
	VersionID uuid.UUID `db:"version_id"`
	// VersionNo is the shared version number.
	VersionNo int32 `db:"version_no"`
	// Title is the document title.
	Title string `db:"title"`
	// MimeType is the content type; "" without content.
	MimeType string `db:"mime_type"`
	// SizeBytes is the content size.
	SizeBytes int64 `db:"size_bytes"`
	// SharedAt is when it was shared.
	SharedAt time.Time `db:"shared_at"`
	// FromRequester tells a document the citizen sent.
	FromRequester bool `db:"from_requester"`
}

// RequestDetail is a request with its steps and what was shared.
type RequestDetail struct {
	// Request is the summary.
	Request *Request
	// Steps are the status changes, oldest first, starting with the opening.
	Steps []Step
	// Entries are the shared entries, oldest first.
	Entries []*SharedEntry
	// Documents are the shared document versions, oldest first.
	Documents []*SharedDocument
}

// Attachment is a file the citizen uploaded for an answer.
type Attachment struct {
	// ContentBlobID is the uploaded content.
	ContentBlobID uuid.UUID
	// Title is the document title.
	Title string
}

// AnswerInput is a citizen's answer to a request for more information.
type AnswerInput struct {
	// CaseID is the case.
	CaseID uuid.UUID
	// RequestEntryID is the shared REQUEST entry it answers.
	RequestEntryID uuid.UUID
	// Text is the answer.
	Text string
	// Attachments are the files sent with it.
	Attachments []Attachment
}

// SharedContent is the content of a version shared with the citizen, to download.
type SharedContent struct {
	// DocumentID is the document.
	DocumentID uuid.UUID `db:"document_id"`
	// VersionID is the version.
	VersionID uuid.UUID `db:"version_id"`
	// Title is the document title, for the download name.
	Title string `db:"title"`
	// StorageRef is where the bytes are.
	StorageRef string `db:"storage_ref"`
	// MimeType is the content type.
	MimeType string `db:"mime_type"`
	// Confidentiality is the document's confidentiality level, for the access log.
	Confidentiality int32 `db:"confidentiality_level"`
}

// Share is something shared with the requester of a case.
type Share struct {
	// ID is the share.
	ID uuid.UUID `db:"id"`
	// CaseID is the case.
	CaseID uuid.UUID `db:"case_id"`
	// EntryID is the shared entry; nil for a document.
	EntryID *uuid.UUID `db:"entry_id"`
	// DocumentID is the shared document; nil for an entry.
	DocumentID *uuid.UUID `db:"document_id"`
	// DocumentVersionID is the shared version; nil for an entry.
	DocumentVersionID *uuid.UUID `db:"document_version_id"`
	// SharedBy is who shared it.
	SharedBy string `db:"shared_by"`
	// SharedAt is when.
	SharedAt time.Time `db:"shared_at"`
	// Label is the entry's title or the document's title (listed shares only).
	Label string `db:"label"`
	// VersionNo is the shared version's number; nil for an entry.
	VersionNo *int32 `db:"version_no"`
}

// ShareInput shares an entry or a document version with the requester of a case.
type ShareInput struct {
	// CaseID is the case.
	CaseID uuid.UUID
	// EntryID is the entry to share; nil for a document version.
	EntryID *uuid.UUID
	// DocumentVersionID is the version to share; nil for an entry.
	DocumentVersionID *uuid.UUID
	// OperatorID is the employee sharing it.
	OperatorID string
}
