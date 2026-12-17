package actor

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

const (
	// MaxDisplayNameLength is the maximum number of code points in an actor display name.
	MaxDisplayNameLength = 200
	// MaxContactValueLength is the maximum number of code points in a contact value.
	MaxContactValueLength = 400
)

// Service contains the transport-independent actor business logic.
type Service struct {
	repo    Repository
	coreSvc *core.Service
	log     *slog.Logger
}

// NewService constructs a Service backed by the actor repository and the core
// service (used to read relationships and audit). A nil logger falls back to slog.Default.
func NewService(repo Repository, coreSvc *core.Service, log *slog.Logger) (*Service, error) {
	if repo == nil {
		return nil, fmt.Errorf("%w: repository is required", apperr.ErrInvalidInput)
	}
	if coreSvc == nil {
		return nil, fmt.Errorf("%w: core service is required", apperr.ErrInvalidInput)
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, coreSvc: coreSvc, log: log}, nil
}

// Create validates and persists a new actor.
func (s *Service) Create(ctx context.Context, in CreateInput) (*Actor, *core.AuditEvent, error) {
	if !in.ActorKind.Valid() {
		return nil, nil, fmt.Errorf("%w: actor_kind must be PERSON or ORGANIZATION", apperr.ErrInvalidInput)
	}
	if err := normalizeSpecialization(&in); err != nil {
		return nil, nil, err
	}
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.DisplayName == "" && in.ActorKind == KindPerson {
		in.DisplayName = personDisplayName(in.FirstName, in.LastName)
	}
	if err := validateDisplayName(in.DisplayName); err != nil {
		return nil, nil, err
	}
	contacts, err := normalizeContacts(in.Contacts)
	if err != nil {
		return nil, nil, err
	}
	in.Contacts = contacts
	if in.Addresses, err = normalizeAddresses(in.Addresses); err != nil {
		return nil, nil, err
	}

	// Complete the governance/identity input consistently with the actor.
	in.Governance.Kind = core.SubjectKindActor
	in.Governance.DisplayLabel = in.DisplayName
	in.Governance.OperatorID = in.OperatorID
	if in.Governance.OwnerUserID == "" {
		in.Governance.OwnerUserID = in.OperatorID
	}

	act, ev, err := s.repo.Create(ctx, in)
	if err != nil {
		return nil, nil, fmt.Errorf("create actor: %w", err)
	}
	s.log.Info("created actor", "actor_id", act.ID, "kind", int16(in.ActorKind))
	return act, ev, nil
}

// Get loads an actor by id.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Actor, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("%w: actor id is required", apperr.ErrInvalidInput)
	}
	return s.repo.Get(ctx, id)
}

// Relationships returns the relationships of an actor in both directions:
// incoming roles (CASE_HAS_ACTOR_*, DOCUMENT_*_ACTOR) and actor-to-actor links
// such as ACTOR_BRANCH_OF_ACTOR or ACTOR_CONTACT_PERSON_OF_ACTOR.
func (s *Service) Relationships(ctx context.Context, id uuid.UUID, viewer rights.Viewer) ([]*core.SubjectRelationship, error) {
	return s.coreSvc.SubjectRelationships(ctx, id, viewer)
}

// RecentAudit returns the most recent audit events for an actor subject.
func (s *Service) RecentAudit(ctx context.Context, id uuid.UUID) ([]*core.AuditEvent, error) {
	res, err := s.coreSvc.ListAuditEvents(ctx, core.AuditFilter{SubjectID: id, Limit: 20})
	if err != nil {
		return nil, err
	}
	return res.Events, nil
}

// Update applies a partial update (rejected when the record is locked).
func (s *Service) Update(ctx context.Context, id uuid.UUID, in UpdateInput) (*Actor, *core.AuditEvent, error) {
	if id == uuid.Nil {
		return nil, nil, fmt.Errorf("%w: actor id is required", apperr.ErrInvalidInput)
	}
	if in.DisplayName != nil {
		name := strings.TrimSpace(*in.DisplayName)
		if err := validateDisplayName(name); err != nil {
			return nil, nil, err
		}
		in.DisplayName = &name
	}
	if err := normalizePersonUpdate(&in); err != nil {
		return nil, nil, err
	}
	if in.ReplaceAddresses {
		addresses, err := normalizeAddresses(in.Addresses)
		if err != nil {
			return nil, nil, err
		}
		in.Addresses = addresses
	}
	if in.ReplaceContacts {
		contacts, err := normalizeContacts(in.Contacts)
		if err != nil {
			return nil, nil, err
		}
		in.Contacts = contacts
	}
	act, ev, err := s.repo.Update(ctx, id, in)
	if err != nil {
		return nil, nil, fmt.Errorf("update actor: %w", err)
	}
	s.log.Info("updated actor", "actor_id", id)
	return act, ev, nil
}

// Search runs an accent-insensitive + filtered actor search.
func (s *Service) Search(ctx context.Context, filter SearchFilter) (SearchResult, error) {
	limit, err := sqlkit.NormalizePageSize(filter.Limit)
	if err != nil {
		return SearchResult{}, err
	}
	filter.Limit = limit
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	filter.Query = strings.TrimSpace(filter.Query)
	filter.OrganizationCatCode = strings.TrimSpace(filter.OrganizationCatCode)
	if filter.Sort, err = sqlkit.ParseOrderBy(filter.OrderBy, sqlkit.SortNames(actorSortFields), defaultActorSort); err != nil {
		return SearchResult{}, err
	}
	return s.repo.Search(ctx, filter)
}

// SoftDelete logically deletes an actor.
func (s *Service) SoftDelete(ctx context.Context, id uuid.UUID, operatorID, reason string) (*core.AuditEvent, error) {
	if id == uuid.Nil {
		return nil, fmt.Errorf("%w: actor id is required", apperr.ErrInvalidInput)
	}
	ev, err := s.repo.SoftDelete(ctx, id, operatorID, reason)
	if err != nil {
		return nil, fmt.Errorf("delete actor: %w", err)
	}
	s.log.Info("deleted actor", "actor_id", id)
	return ev, nil
}

// ListCategories returns the organization category catalogue.
func (s *Service) ListCategories(ctx context.Context, onlyActive bool) ([]*OrganizationCategory, error) {
	return s.repo.ListCategories(ctx, onlyActive)
}

// normalizeSpecialization trims the kind-specific fields, validates those of
// in.ActorKind and clears those of the other kind (defence in depth on top of the
// DB CHECK constraints, so person/organization columns never cross over).
func normalizeSpecialization(in *CreateInput) error {
	in.LegalName = strings.TrimSpace(in.LegalName)
	in.OrgComplement = strings.TrimSpace(in.OrgComplement)
	in.CategoryCode = strings.TrimSpace(in.CategoryCode)
	in.CHRegisterRef = strings.TrimSpace(in.CHRegisterRef)
	in.LastName = strings.TrimSpace(in.LastName)
	in.FirstName = strings.TrimSpace(in.FirstName)
	if in.ActorKind == KindPerson {
		in.LegalName, in.OrgComplement, in.CategoryCode = "", "", ""
		return validatePersonIdentity(in.Salutation, in.LastName, in.FirstName)
	}
	in.IsCHRegister, in.CHRegisterRef = false, ""
	in.Salutation, in.LastName, in.FirstName = SalutationUnspecified, "", ""
	if in.LegalName == "" {
		return fmt.Errorf("%w: legal_name is required for an organization", apperr.ErrInvalidInput)
	}
	if utf8.RuneCountInString(in.LegalName) > MaxDisplayNameLength {
		return fmt.Errorf("%w: legal_name exceeds %d characters", apperr.ErrInvalidInput, MaxDisplayNameLength)
	}
	return nil
}

// normalizePersonUpdate trims and validates the person identity fields of an
// update; a person block always carries the last name (the whole block is replaced).
func normalizePersonUpdate(in *UpdateInput) error {
	if in.LastName == nil {
		return nil
	}
	last := strings.TrimSpace(*in.LastName)
	first := ""
	if in.FirstName != nil {
		first = strings.TrimSpace(*in.FirstName)
	}
	salutation := SalutationUnspecified
	if in.Salutation != nil {
		salutation = *in.Salutation
	}
	if err := validatePersonIdentity(salutation, last, first); err != nil {
		return err
	}
	in.LastName, in.FirstName, in.Salutation = &last, &first, &salutation
	return nil
}

// checkUpdateKind rejects details of the other kind (GLD-004): organization
// details on a person, person details on an organization. Empty values are
// accepted, since they leave the other kind's columns empty as they must be.
func checkUpdateKind(kind Kind, in UpdateInput) error {
	switch {
	case kind == KindPerson && (deref(in.LegalName) != "" || deref(in.CategoryCode) != "" || deref(in.OrgComplement) != ""):
		return fmt.Errorf("%w: organization details cannot be set on a person", apperr.ErrInvalidInput)
	case kind == KindOrganization && (derefBool(in.IsCHRegister) || deref(in.CHRegisterRef) != "" ||
		derefSalutation(in.Salutation) != 0 || deref(in.LastName) != "" || deref(in.FirstName) != ""):
		return fmt.Errorf("%w: person details cannot be set on an organization", apperr.ErrInvalidInput)
	}
	return nil
}

// validatePersonIdentity checks a person's minimal identity: a known
// salutation, a required last name and bounded names.
func validatePersonIdentity(salutation Salutation, last, first string) error {
	switch {
	case !salutation.Valid():
		return fmt.Errorf("%w: invalid salutation", apperr.ErrInvalidInput)
	case last == "":
		return fmt.Errorf("%w: last_name is required for a person", apperr.ErrInvalidInput)
	case utf8.RuneCountInString(last) > MaxPersonNameLength || utf8.RuneCountInString(first) > MaxPersonNameLength:
		return fmt.Errorf("%w: first and last names are limited to %d characters", apperr.ErrInvalidInput, MaxPersonNameLength)
	}
	return nil
}

// personDisplayName derives a person's usual name as "<first> <last>".
func personDisplayName(first, last string) string {
	return strings.TrimSpace(first + " " + last)
}

// validateDisplayName enforces the non-empty + max-length rule on a display name.
func validateDisplayName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: display_name is required", apperr.ErrInvalidInput)
	}
	if utf8.RuneCountInString(name) > MaxDisplayNameLength {
		return fmt.Errorf("%w: display_name exceeds %d characters", apperr.ErrInvalidInput, MaxDisplayNameLength)
	}
	return nil
}

// normalizeContacts trims and validates each contact, rejecting unknown types,
// blank, over-long or malformed values (per type, see NormalizeContactValue)
// and an OTHER contact without a label.
func normalizeContacts(in []ContactInput) ([]ContactInput, error) {
	out := make([]ContactInput, 0, len(in))
	for _, c := range in {
		if !c.ContactType.Valid() {
			return nil, fmt.Errorf("%w: invalid contact_type", apperr.ErrInvalidInput)
		}
		c.Value = strings.TrimSpace(c.Value)
		if c.Value == "" {
			return nil, fmt.Errorf("%w: contact value is required", apperr.ErrInvalidInput)
		}
		if utf8.RuneCountInString(c.Value) > MaxContactValueLength {
			return nil, fmt.Errorf("%w: contact value exceeds %d characters", apperr.ErrInvalidInput, MaxContactValueLength)
		}
		value, err := NormalizeContactValue(c.ContactType, c.Value)
		if err != nil {
			return nil, err
		}
		c.Value = value
		c.Label = strings.TrimSpace(c.Label)
		if c.ContactType == ContactTypeOther && c.Label == "" {
			return nil, fmt.Errorf("%w: a contact of type OTHER needs a label describing it", apperr.ErrInvalidInput)
		}
		out = append(out, c)
	}
	return out, nil
}
