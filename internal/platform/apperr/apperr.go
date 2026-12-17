package apperr

import "errors"

var (
	// ErrInvalidInput is returned when caller-supplied data fails validation.
	ErrInvalidInput = errors.New("invalid input")
	// ErrNotFound is returned when a subject, relationship or reference row does not exist.
	ErrNotFound = errors.New("not found")
	// ErrUnauthenticated is returned when a request carries no recognised identity.
	ErrUnauthenticated = errors.New("authenticated user is required")
	// ErrConflict is returned when the change collides with existing state: a
	// uniqueness violation (an open relationship, a business reference, a code, a
	// grant...) or a concurrent change.
	ErrConflict = errors.New("conflict")
	// ErrKindMismatch is returned when the source/target subject kinds do not match the relationship type.
	ErrKindMismatch = errors.New("subject kind does not match relationship type")
	// ErrLocked is returned when a mutation targets a locked (immutable) record.
	ErrLocked = errors.New("record is locked")
	// ErrDeleted is returned when a mutation targets a soft-deleted record.
	ErrDeleted = errors.New("record is deleted")
	// ErrInvalidState is returned when an operation is not allowed in the
	// subject's current business state (e.g. editing a closed case or an
	// invalid lifecycle transition).
	ErrInvalidState = errors.New("operation not allowed in the current state")
	// ErrPermissionDenied is returned when the caller's effective access level on
	// a subject is below what the operation needs (GLD-048).
	ErrPermissionDenied = errors.New("permission denied")
	// ErrResourceExhausted is returned when the caller exceeded a quota (e.g.
	// the requests a citizen may file per day, GLD-101).
	ErrResourceExhausted = errors.New("quota exceeded")
	// ErrStaleVersion is returned when an edit is based on a version of the
	// record that another change replaced meanwhile (GLD-106): the client
	// reloads, merges and saves again.
	ErrStaleVersion = errors.New("the record was changed meanwhile")
)
