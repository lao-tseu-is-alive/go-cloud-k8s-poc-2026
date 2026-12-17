// Package coretest provides test doubles for the core domain, shared by the
// unit tests of the domains built on top of it (document, case, ...).
package coretest

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/outbox"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// StubRepository is a no-op core.Repository: every method succeeds with zero
// values, except RelationshipTypeCode, which reports every relationship as
// unknown (apperr.ErrNotFound). It lets a core.Service be constructed in tests that never exercise
// the core persistence paths.
type StubRepository struct{}

// StubRepository implements the core repository contract.
var _ core.Repository = StubRepository{}

// NewService returns a core.Service backed by StubRepository.
func NewService(t *testing.T) *core.Service {
	t.Helper()
	svc, err := core.NewService(StubRepository{}, nil)
	if err != nil {
		t.Fatalf("core service: %v", err)
	}
	return svc
}

// CreateSubject returns zero values.
func (StubRepository) CreateSubject(context.Context, core.CreateSubjectInput) (*core.SubjectRef, *core.RecordMetadata, *core.AuditEvent, error) {
	return nil, nil, nil, nil
}

// GetSubject returns zero values.
func (StubRepository) GetSubject(context.Context, uuid.UUID) (*core.SubjectRef, error) {
	return nil, nil
}

// AssignBusinessRef returns zero values.
func (StubRepository) AssignBusinessRef(context.Context, uuid.UUID, core.BusinessRefRequest, string, string) (*core.SubjectRef, *core.AuditEvent, error) {
	return nil, nil, nil
}

// LookupSubjects returns zero values.
func (StubRepository) LookupSubjects(context.Context, core.LookupFilter, int) ([]*core.SubjectRef, error) {
	return nil, nil
}

// SearchSubjects returns zero values.
func (StubRepository) SearchSubjects(context.Context, core.SubjectSearchFilter) ([]core.SubjectSearchHit, error) {
	return nil, nil
}

// GetRecordMetadata returns zero values.
func (StubRepository) GetRecordMetadata(context.Context, uuid.UUID) (*core.RecordMetadata, error) {
	return nil, nil
}

// LinkSubjects returns zero values.
func (StubRepository) LinkSubjects(context.Context, core.LinkInput) (*core.SubjectRelationship, *core.AuditEvent, error) {
	return nil, nil, nil
}

// UnlinkSubjects returns zero values.
func (StubRepository) UnlinkSubjects(context.Context, uuid.UUID, string, string) (*core.SubjectRelationship, *core.AuditEvent, error) {
	return nil, nil, nil
}

// CreateRelationshipType returns zero values.
func (StubRepository) CreateRelationshipType(context.Context, core.RelationshipTypeInput) (*core.RelationshipType, *core.ReferenceChange, error) {
	return nil, nil, nil
}

// UpdateRelationshipType returns zero values.
func (StubRepository) UpdateRelationshipType(context.Context, string, core.RelationshipTypeUpdate) (*core.RelationshipType, *core.ReferenceChange, error) {
	return nil, nil, nil
}

// OutboxStatus returns an empty outbox.
func (StubRepository) OutboxStatus(context.Context, []string) (outbox.Status, error) {
	return outbox.Status{}, nil
}

// ReplayOutbox replays nothing.
func (StubRepository) ReplayOutbox(context.Context, []uuid.UUID, bool) (int32, error) {
	return 0, nil
}

// ListReferenceChanges returns an empty page.
func (StubRepository) ListReferenceChanges(context.Context, core.ReferenceFilter) (core.ReferenceResult, error) {
	return core.ReferenceResult{}, nil
}

// ListAccessAudit returns an empty page.
func (StubRepository) ListAccessAudit(context.Context, rights.AccessAuditFilter) (rights.AccessAuditResult, error) {
	return rights.AccessAuditResult{}, nil
}

// RecordUser returns zero values.
func (StubRepository) RecordUser(context.Context, core.UserProfile) (*core.AppUser, error) {
	return nil, nil
}

// GetUsers returns no users.
func (StubRepository) GetUsers(context.Context, []string) ([]*core.AppUser, error) {
	return nil, nil
}

// SearchUsers returns no users.
func (StubRepository) SearchUsers(context.Context, string, int) ([]*core.AppUser, error) {
	return nil, nil
}

// ListAppRoles returns no roles.
func (StubRepository) ListAppRoles(context.Context) ([]*core.AppRole, error) {
	return nil, nil
}

// ListRoleHolders returns no users.
func (StubRepository) ListRoleHolders(context.Context, string) ([]*core.AppUser, error) {
	return nil, nil
}

// ListUserRoles returns no assignments.
func (StubRepository) ListUserRoles(context.Context, string, bool) ([]*core.UserRole, error) {
	return nil, nil
}

// ActiveRoles returns no roles.
func (StubRepository) ActiveRoles(context.Context, string) ([]string, error) {
	return nil, nil
}

// RegisterUser returns zero values.
func (StubRepository) RegisterUser(context.Context, core.RegisterUserInput) (*core.AppUser, *core.AuditEvent, error) {
	return nil, nil, nil
}

// GrantUserRole returns zero values.
func (StubRepository) GrantUserRole(context.Context, core.RoleChangeInput) (*core.UserRole, *core.AuditEvent, error) {
	return nil, nil, nil
}

// RevokeUserRole returns zero values.
func (StubRepository) RevokeUserRole(context.Context, core.RoleChangeInput) (*core.UserRole, *core.AuditEvent, error) {
	return nil, nil, nil
}

// EndRelationship returns zero values.
func (StubRepository) EndRelationship(context.Context, core.EndInput) (*core.SubjectRelationship, *core.AuditEvent, error) {
	return nil, nil, nil
}

// SummarizeRelationships returns no group.
func (StubRepository) SummarizeRelationships(context.Context, uuid.UUID, rights.Viewer) ([]*core.RelationshipGroup, error) {
	return nil, nil
}

// ListRelationships returns an empty result.
func (StubRepository) ListRelationships(context.Context, core.RelationshipFilter) (core.RelationshipResult, error) {
	return core.RelationshipResult{}, nil
}

// RelationshipTypeCode reports every relationship as unknown.
func (StubRepository) RelationshipTypeCode(context.Context, uuid.UUID) (string, error) {
	return "", apperr.ErrNotFound
}

// ListRelationshipTypes returns zero values.
func (StubRepository) ListRelationshipTypes(context.Context, bool, core.SubjectKind, core.SubjectKind) ([]*core.RelationshipType, error) {
	return nil, nil
}

// AppendAuditEvent returns zero values.
func (StubRepository) AppendAuditEvent(context.Context, core.AuditEvent) (*core.AuditEvent, error) {
	return nil, nil
}

// ListAuditEvents returns an empty result.
func (StubRepository) ListAuditEvents(context.Context, core.AuditFilter) (core.AuditResult, error) {
	return core.AuditResult{}, nil
}

// errNoDatabase is returned by NoDatabase for every call.
var errNoDatabase = errors.New("coretest: no database in a unit test")

// NoDatabase is a sqlkit.Querier that fails every call: it lets a rights.Authorizer be
// built for adapter unit tests that never reach an access check.
type NoDatabase struct{}

// Exec fails.
func (NoDatabase) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errNoDatabase
}

// Query fails.
func (NoDatabase) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errNoDatabase
}

// QueryRow returns a row whose Scan fails.
func (NoDatabase) QueryRow(context.Context, string, ...any) pgx.Row {
	return failingRow{}
}

// failingRow is a pgx.Row whose Scan fails.
type failingRow struct{}

// Scan fails.
func (failingRow) Scan(...any) error { return errNoDatabase }

// NewAuthorizer returns a rights.Authorizer on NoDatabase.
func NewAuthorizer(t *testing.T) *rights.Authorizer {
	t.Helper()
	a, err := rights.NewAuthorizer(NoDatabase{}, nil)
	if err != nil {
		t.Fatalf("authorizer: %v", err)
	}
	return a
}
