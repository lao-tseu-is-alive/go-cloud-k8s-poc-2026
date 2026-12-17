package casefile

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/retention"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// CaseTypeInput is a new case type (administrators only, GLD-040).
type CaseTypeInput struct {
	// Code is the immutable key (see core.ValidateReferenceCode).
	Code string
	// Label is the required human label.
	Label string
	// Description documents the business meaning.
	Description string
	// BusinessRefNamespace is where cases of this type get their reference; empty allocates none.
	BusinessRefNamespace string
	// DefaultConfidentialityLevel is the minimum confidentiality of its new cases (0-5).
	DefaultConfidentialityLevel int32
	// DefaultRetentionPolicyCode is an active retention policy given to its
	// cases when closed; empty for none (GLD-032).
	DefaultRetentionPolicyCode string
	// Portal holds the portal settings of the type (GLD-101).
	Portal PortalSettings
	// OperatorID is the administrator, set server-side.
	OperatorID string
	// Reason is the justification recorded in the reference change log.
	Reason string
}

// PortalSettings are the portal fields of a new case type (GLD-101).
type PortalSettings struct {
	// ResponsibleOrgUnitID is a live unit responsible for the type's portal requests; nil for none.
	ResponsibleOrgUnitID *uuid.UUID
	// Open offers the type on the portal; it needs ResponsibleOrgUnitID.
	Open bool
	// Label is the label citizens see; empty uses the type's label.
	Label string
	// Help is the help text citizens see.
	Help string
}

// PortalUpdate changes the portal fields of a case type; nil fields are kept.
type PortalUpdate struct {
	// ResponsibleOrgUnitID replaces the responsible unit when non-nil; uuid.Nil removes it.
	ResponsibleOrgUnitID *uuid.UUID
	// Open opens or closes the type on the portal when non-nil.
	Open *bool
	// Label replaces the label citizens see when non-nil.
	Label *string
	// Help replaces the help text citizens see when non-nil.
	Help *string
}

// CaseTypeUpdate changes a case type; nil fields are kept and the code is immutable.
type CaseTypeUpdate struct {
	// Label replaces the label when non-nil (not blank).
	Label *string
	// Description replaces the description when non-nil.
	Description *string
	// BusinessRefNamespace replaces the business ref namespace when non-nil.
	BusinessRefNamespace *string
	// IsActive activates or deactivates the entry when non-nil.
	IsActive *bool
	// DefaultConfidentialityLevel replaces the minimum confidentiality of future cases when non-nil.
	DefaultConfidentialityLevel *int32
	// DefaultRetentionPolicyCode replaces the retention policy of cases closed
	// afterwards when non-nil (empty removes it).
	DefaultRetentionPolicyCode *string
	// Portal changes the portal fields (GLD-101).
	Portal PortalUpdate
	// OperatorID is the administrator, set server-side.
	OperatorID string
	// Reason is the justification recorded in the reference change log.
	Reason string
}

// caseTypeState is the logged state of a case type.
// The default grants are logged when loaded (SetCaseTypeDefaultGrants).
func caseTypeState(e *CaseType) map[string]any {
	state := map[string]any{
		"label": e.Label, "description": e.Description, "business_ref_namespace": e.BusinessRefNamespace,
		"is_active": e.IsActive, "default_confidentiality_level": e.DefaultConfidentialityLevel,
		"default_retention_policy_code": e.DefaultRetentionPolicyCode,
		"responsible_org_unit_id":       rpckit.UUIDPtrString(e.ResponsibleOrgUnitID), "portal_open": e.PortalOpen,
		"portal_label": e.PortalLabel, "portal_help": e.PortalHelp,
	}
	if e.DefaultGrants != nil {
		grants := make([]map[string]any, len(e.DefaultGrants))
		for i, g := range e.DefaultGrants {
			grants[i] = g.State()
		}
		state["default_grants"] = grants
	}
	return state
}

// validConfidentiality checks a default confidentiality level (0-5).
func validConfidentiality(level int32) error {
	if level < 0 || level > 5 {
		return fmt.Errorf("%w: default_confidentiality_level must be between 0 and 5", apperr.ErrInvalidInput)
	}
	return nil
}

// CreateCaseType validates and adds a case type.
func (s *Service) CreateCaseType(ctx context.Context, in CaseTypeInput) (*CaseType, *core.ReferenceChange, error) {
	var err error
	in.Code = strings.TrimSpace(in.Code)
	if err = core.ValidateReferenceCode(in.Code); err != nil {
		return nil, nil, err
	}
	if in.Label, err = core.NormalizeReferenceText("label", in.Label, core.MaxReferenceLabelLength, true); err != nil {
		return nil, nil, err
	}
	if in.Description, err = core.NormalizeReferenceText("description", in.Description, core.MaxReferenceDescriptionLength, false); err != nil {
		return nil, nil, err
	}
	if in.BusinessRefNamespace, err = core.NormalizeReferenceText("business_ref_namespace", in.BusinessRefNamespace, 32, false); err != nil {
		return nil, nil, err
	}
	if !core.ValidBusinessRefNamespace(in.BusinessRefNamespace) {
		return nil, nil, fmt.Errorf("%w: business_ref_namespace must be upper-case letters, digits and underscores, starting with a letter", apperr.ErrInvalidInput)
	}
	if err = validConfidentiality(in.DefaultConfidentialityLevel); err != nil {
		return nil, nil, err
	}
	if in.Portal.Label, err = core.NormalizeReferenceText("portal_label", in.Portal.Label, core.MaxReferenceLabelLength, false); err != nil {
		return nil, nil, err
	}
	if in.Portal.Help, err = core.NormalizeReferenceText("portal_help", in.Portal.Help, core.MaxReferenceDescriptionLength, false); err != nil {
		return nil, nil, err
	}
	return s.repo.CreateCaseType(ctx, in)
}

// UpdateCaseType validates and applies a case type change.
func (s *Service) UpdateCaseType(ctx context.Context, code string, in CaseTypeUpdate) (*CaseType, *core.ReferenceChange, error) {
	if err := core.NormalizeOptionalReferenceText("label", &in.Label, core.MaxReferenceLabelLength, true); err != nil {
		return nil, nil, err
	}
	if err := core.NormalizeOptionalReferenceText("description", &in.Description, core.MaxReferenceDescriptionLength, false); err != nil {
		return nil, nil, err
	}
	if err := core.NormalizeOptionalReferenceText("business_ref_namespace", &in.BusinessRefNamespace, 32, false); err != nil {
		return nil, nil, err
	}
	if in.BusinessRefNamespace != nil && !core.ValidBusinessRefNamespace(*in.BusinessRefNamespace) {
		return nil, nil, fmt.Errorf("%w: business_ref_namespace must be upper-case letters, digits and underscores, starting with a letter", apperr.ErrInvalidInput)
	}
	if in.DefaultConfidentialityLevel != nil {
		if err := validConfidentiality(*in.DefaultConfidentialityLevel); err != nil {
			return nil, nil, err
		}
	}
	if err := core.NormalizeOptionalReferenceText("portal_label", &in.Portal.Label, core.MaxReferenceLabelLength, false); err != nil {
		return nil, nil, err
	}
	if err := core.NormalizeOptionalReferenceText("portal_help", &in.Portal.Help, core.MaxReferenceDescriptionLength, false); err != nil {
		return nil, nil, err
	}
	return s.repo.UpdateCaseType(ctx, strings.TrimSpace(code), in)
}

// CreateCaseType inserts the entry and its REFERENCE_CREATED log entry.
func (r *PostgresRepository) CreateCaseType(ctx context.Context, in CaseTypeInput) (*CaseType, *core.ReferenceChange, error) {
	entry, change, err := core.MutateReference(ctx, r.pool, core.ReferenceMutation[CaseType]{
		Catalogue: core.CatalogueCaseType, Code: in.Code, OperatorID: in.OperatorID, Reason: in.Reason,
		State: caseTypeState,
		Apply: func(ctx context.Context, tx pgx.Tx) (*CaseType, *CaseType, error) {
			in.DefaultRetentionPolicyCode = strings.TrimSpace(in.DefaultRetentionPolicyCode)
			if err := retention.EnsureActivePolicyTx(ctx, tx, in.DefaultRetentionPolicyCode); err != nil {
				return nil, nil, err
			}
			if in.Portal.ResponsibleOrgUnitID != nil {
				if err := core.EnsureLiveOrgUnitTx(ctx, tx, *in.Portal.ResponsibleOrgUnitID); err != nil {
					return nil, nil, err
				}
			}
			rows, err := tx.Query(ctx, insertCaseTypeSQL, pgx.NamedArgs{
				"code": in.Code, "label": in.Label, "description": in.Description, "business_ref_namespace": in.BusinessRefNamespace,
				"default_confidentiality_level": in.DefaultConfidentialityLevel, "default_retention_policy_code": in.DefaultRetentionPolicyCode,
				"responsible_org_unit_id": in.Portal.ResponsibleOrgUnitID, "portal_open": in.Portal.Open,
				"portal_label": in.Portal.Label, "portal_help": in.Portal.Help,
			})
			if err != nil {
				return nil, nil, core.MapReferenceConflict(mapPortalCheck(err), core.CatalogueCaseType, in.Code)
			}
			created, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[CaseType])
			if err != nil {
				return nil, nil, core.MapReferenceConflict(mapPortalCheck(err), core.CatalogueCaseType, in.Code)
			}
			return nil, created, ensurePortalReadyTx(ctx, tx, created)
		},
	})
	if err != nil {
		return nil, nil, err
	}
	return entry, change, hydrateDefaultGrantsTx(ctx, r.pool, []*CaseType{entry})
}

// UpdateCaseType locks the entry, applies the change and logs it.
func (r *PostgresRepository) UpdateCaseType(ctx context.Context, code string, in CaseTypeUpdate) (*CaseType, *core.ReferenceChange, error) {
	entry, change, err := core.MutateReference(ctx, r.pool, core.ReferenceMutation[CaseType]{
		Catalogue: core.CatalogueCaseType, Code: code, OperatorID: in.OperatorID, Reason: in.Reason,
		State: caseTypeState,
		Apply: func(ctx context.Context, tx pgx.Tx) (*CaseType, *CaseType, error) {
			before, err := core.CollectReferenceRow[CaseType](tx.Query(ctx, getCaseTypeForUpdateSQL, pgx.NamedArgs{"code": code}))
			if err != nil {
				return nil, nil, fmt.Errorf("case type %q: %w", code, err)
			}
			// A new policy must be active; keeping the current one is always allowed.
			if p := in.DefaultRetentionPolicyCode; p != nil && strings.TrimSpace(*p) != before.DefaultRetentionPolicyCode {
				*p = strings.TrimSpace(*p)
				if err := retention.EnsureActivePolicyTx(ctx, tx, *p); err != nil {
					return nil, nil, err
				}
			}
			unit, err := responsibleUnitArgTx(ctx, tx, before, in.Portal.ResponsibleOrgUnitID)
			if err != nil {
				return nil, nil, err
			}
			after, err := core.CollectReferenceRow[CaseType](tx.Query(ctx, updateCaseTypeSQL, pgx.NamedArgs{"code": code, "label": in.Label, "description": in.Description, "business_ref_namespace": in.BusinessRefNamespace, "is_active": in.IsActive,
				"default_confidentiality_level": in.DefaultConfidentialityLevel, "default_retention_policy_code": in.DefaultRetentionPolicyCode,
				"responsible_org_unit_id": unit, "portal_open": in.Portal.Open, "portal_label": in.Portal.Label, "portal_help": in.Portal.Help,
			}))
			if err != nil {
				return nil, nil, mapPortalCheck(err)
			}
			return before, after, ensurePortalReadyTx(ctx, tx, after)
		},
	})
	if err != nil {
		return nil, nil, err
	}
	return entry, change, hydrateDefaultGrantsTx(ctx, r.pool, []*CaseType{entry})
}

// responsibleUnitArgTx is the SQL argument of a responsible unit change: nil
// keeps it, "" removes it, an id must name a live unit (keeping the current
// one is always allowed).
func responsibleUnitArgTx(ctx context.Context, tx pgx.Tx, before *CaseType, change *uuid.UUID) (*string, error) {
	if change == nil {
		return nil, nil
	}
	arg := ""
	if *change != uuid.Nil {
		if before.ResponsibleOrgUnitID == nil || *before.ResponsibleOrgUnitID != *change {
			if err := core.EnsureLiveOrgUnitTx(ctx, tx, *change); err != nil {
				return nil, err
			}
		}
		arg = change.String()
	}
	return &arg, nil
}

// errPortalNeedsUnit explains the case_type_portal_needs_unit check.
var errPortalNeedsUnit = fmt.Errorf("%w: a case type open to the portal needs a responsible org unit", apperr.ErrInvalidInput)

// mapPortalCheck turns the violation of case_type_portal_needs_unit into errPortalNeedsUnit.
func mapPortalCheck(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "case_type_portal_needs_unit" {
		return errPortalNeedsUnit
	}
	return err
}

// ensurePortalReadyTx refuses a type open to the portal without a live
// responsible unit: the unit owns its requests and receives their triage task.
func ensurePortalReadyTx(ctx context.Context, tx pgx.Tx, t *CaseType) error {
	if !t.PortalOpen {
		return nil
	}
	if t.ResponsibleOrgUnitID == nil {
		return errPortalNeedsUnit
	}
	return core.EnsureLiveOrgUnitTx(ctx, tx, *t.ResponsibleOrgUnitID)
}

// DefaultGrantsInput replaces the default grants of a case type (GLD-050).
type DefaultGrantsInput struct {
	// Grants is the whole new template; empty clears it.
	Grants []rights.DefaultGrant
	// OperatorID is the administrator, set server-side.
	OperatorID string
	// Reason is the justification recorded in the reference change log.
	Reason string
}

// SetDefaultGrants replaces the default grants copied onto new cases of a
// type; existing cases keep theirs.
func (s *Service) SetDefaultGrants(ctx context.Context, code string, in DefaultGrantsInput) (*CaseType, *core.ReferenceChange, error) {
	if len(in.Grants) > rights.MaxDefaultGrants {
		return nil, nil, fmt.Errorf("%w: at most %d default grants", apperr.ErrInvalidInput, rights.MaxDefaultGrants)
	}
	return s.repo.SetDefaultGrants(ctx, strings.TrimSpace(code), in)
}

// SetDefaultGrants locks the case type, checks the grantees, replaces the
// template and logs the before and after templates.
func (r *PostgresRepository) SetDefaultGrants(ctx context.Context, code string, in DefaultGrantsInput) (*CaseType, *core.ReferenceChange, error) {
	return core.MutateReference(ctx, r.pool, core.ReferenceMutation[CaseType]{
		Catalogue: core.CatalogueCaseType, Code: code, OperatorID: in.OperatorID, Reason: in.Reason,
		State: caseTypeState,
		Apply: func(ctx context.Context, tx pgx.Tx) (*CaseType, *CaseType, error) {
			before, err := core.CollectReferenceRow[CaseType](tx.Query(ctx, getCaseTypeForUpdateSQL, pgx.NamedArgs{"code": code}))
			if err != nil {
				return nil, nil, fmt.Errorf("case type %q: %w", code, err)
			}
			if err := hydrateDefaultGrantsTx(ctx, tx, []*CaseType{before}); err != nil {
				return nil, nil, err
			}
			if err := rights.ValidateDefaultGrantsTx(ctx, tx, in.Grants); err != nil {
				return nil, nil, err
			}
			if err := replaceDefaultGrantsTx(ctx, tx, before.ID, in); err != nil {
				return nil, nil, err
			}
			after := *before
			after.DefaultGrants = nil
			return before, &after, hydrateDefaultGrantsTx(ctx, tx, []*CaseType{&after})
		},
	})
}

// replaceDefaultGrantsTx deletes the template lines of a case type and writes
// the new ones (the history is the reference change log).
func replaceDefaultGrantsTx(ctx context.Context, tx pgx.Tx, caseTypeID uuid.UUID, in DefaultGrantsInput) error {
	if _, err := tx.Exec(ctx, deleteDefaultGrantsSQL, pgx.NamedArgs{"case_type_id": caseTypeID}); err != nil {
		return fmt.Errorf("clear default grants: %w", err)
	}
	for _, g := range in.Grants {
		if _, err := tx.Exec(ctx, insertDefaultGrantSQL, pgx.NamedArgs{
			"case_type_id": caseTypeID, "grantee_kind": string(g.GranteeKind), "grantee_user_id": g.GranteeUserID,
			"grantee_subject_id": g.GranteeSubjectID, "level": int16(g.Level), "created_by": in.OperatorID,
		}); err != nil {
			return fmt.Errorf("insert default grant: %w", err)
		}
	}
	return nil
}

// defaultGrantRow is a template line with the case type it belongs to.
type defaultGrantRow struct {
	// CaseTypeID is the case type of the line.
	CaseTypeID uuid.UUID `db:"case_type_id"`
	rights.DefaultGrant
}

// hydrateDefaultGrantsTx loads the templates of types (an empty, non-nil slice without lines).
func hydrateDefaultGrantsTx(ctx context.Context, q sqlkit.Querier, types []*CaseType) error {
	if len(types) == 0 {
		return nil
	}
	grouped, err := sqlkit.CollectGroupedTx(ctx, q, listDefaultGrantsSQL,
		sqlkit.IDsOf(types, func(t *CaseType) uuid.UUID { return t.ID }), func(r *defaultGrantRow) uuid.UUID { return r.CaseTypeID })
	if err != nil {
		return fmt.Errorf("load default grants: %w", err)
	}
	for _, t := range types {
		t.DefaultGrants = make([]rights.DefaultGrant, 0, len(grouped[t.ID]))
		for _, row := range grouped[t.ID] {
			t.DefaultGrants = append(t.DefaultGrants, row.DefaultGrant)
		}
	}
	return nil
}
