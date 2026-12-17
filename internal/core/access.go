package core

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
)

// Authorization primitives (GLD-048, model GLD-017). An RPC that addresses a
// subject is checked in its Connect adapter (Authorizer); the entities a case
// owns, links and relationship changes check the caller's level inside their
// transaction (EnsureAccessTx), like the lifecycle guards.

// Level is an access level on a subject; levels are ordered.
type Level int16

// Access levels, ordered: each includes the ones below it.
const (
	// LevelNone gives no access.
	LevelNone Level = 0
	// LevelRead reads the subject.
	LevelRead Level = 1
	// LevelContribute adds timeline entries and attaches documents.
	LevelContribute Level = 2
	// LevelManage edits the subject, its lifecycle, relations, tasks and circulations.
	LevelManage Level = 3
	// LevelFullControl also manages grants and deletes the subject.
	LevelFullControl Level = 4
)

// ConfidentialLevel is the confidentiality level from which a subject needs an
// explicit grant: no baseline and no application role reaches it.
const ConfidentialLevel = 2

// Valid reports whether l is a grantable level (READ to FULL_CONTROL).
func (l Level) Valid() bool { return l >= LevelRead && l <= LevelFullControl }

// String names the level as the API does.
func (l Level) String() string {
	switch l {
	case LevelRead:
		return "READ"
	case LevelContribute:
		return "CONTRIBUTE"
	case LevelManage:
		return "MANAGE"
	case LevelFullControl:
		return "FULL_CONTROL"
	default:
		return "NONE"
	}
}

// AccessSource tells which rule produced an effective level.
type AccessSource string

// Sources of an effective level, from the most specific.
const (
	// SourcePersonal is a grant to the user.
	SourcePersonal AccessSource = "PERSONAL"
	// SourceGroup is the highest grant to one of the user's groups.
	SourceGroup AccessSource = "GROUP"
	// SourceOrgUnit is the grant to the nearest of the user's units or their ancestors.
	SourceOrgUnit AccessSource = "ORG_UNIT"
	// SourceRole is an application role (ADMIN, or a role covering the kind).
	SourceRole AccessSource = "ROLE"
	// SourceBaseline is the default: READ unless the subject is confidential.
	SourceBaseline AccessSource = "BASELINE"
	// SourceRequester is a citizen reading its own request on the portal
	// (GLD-086): allowed by its being the requester, never by a grant.
	SourceRequester AccessSource = "REQUESTER"
)

// Access is a user's effective level on a subject and where it comes from.
type Access struct {
	// SubjectID is the subject.
	SubjectID uuid.UUID
	// Kind is the subject's kind.
	Kind SubjectKind
	// Confidential reports confidentiality_level >= ConfidentialLevel.
	Confidential bool
	// Confidentiality is the subject's confidentiality_level.
	Confidentiality int32
	// Level is the effective level.
	Level Level
	// Source is the rule that produced Level.
	Source AccessSource
}

// accessRow is what effectiveAccessSQL computes: each layer's level (nil when
// the layer gives nothing) and the subject's kind and confidentiality.
type accessRow struct {
	// Kind is the subject's kind.
	Kind SubjectKind `db:"kind"`
	// Confidentiality is the subject's confidentiality_level.
	Confidentiality int32 `db:"confidentiality"`
	// Personal is the user's own grant.
	Personal *int16 `db:"personal"`
	// GroupLevel is the highest grant of the user's live groups.
	GroupLevel *int16 `db:"group_level"`
	// UnitLevel is the grant of the nearest of the user's units or their ancestors.
	UnitLevel *int16 `db:"unit_level"`
	// RoleLevel is the level of the user's application roles on the kind.
	RoleLevel *int16 `db:"role_level"`
}

// resolve applies the precedence: personal, groups, nearest unit, then (not on
// a confidential subject) role and baseline READ.
func (r accessRow) resolve(subjectID uuid.UUID) Access {
	a := Access{SubjectID: subjectID, Kind: r.Kind, Confidential: r.Confidentiality >= ConfidentialLevel, Confidentiality: r.Confidentiality}
	switch {
	case r.Personal != nil:
		a.Level, a.Source = Level(*r.Personal), SourcePersonal
	case r.GroupLevel != nil:
		a.Level, a.Source = Level(*r.GroupLevel), SourceGroup
	case r.UnitLevel != nil:
		a.Level, a.Source = Level(*r.UnitLevel), SourceOrgUnit
	case a.Confidential:
		a.Level, a.Source = LevelNone, SourceBaseline
	case r.RoleLevel != nil:
		a.Level, a.Source = Level(*r.RoleLevel), SourceRole
	default:
		a.Level, a.Source = LevelRead, SourceBaseline
	}
	return a
}

// EffectiveAccessTx computes userID's effective level on subjectID using q;
// an unknown subject is apperr.ErrNotFound.
func EffectiveAccessTx(ctx context.Context, q sqlkit.Querier, userID string, subjectID uuid.UUID) (Access, error) {
	rows, err := q.Query(ctx, effectiveAccessSQL, pgx.NamedArgs{"user_id": userID, "subject_id": subjectID})
	if err != nil {
		return Access{}, fmt.Errorf("effective access: %w", err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[accessRow])
	if errors.Is(err, pgx.ErrNoRows) {
		return Access{}, fmt.Errorf("%w: subject %s", apperr.ErrNotFound, subjectID)
	}
	if err != nil {
		return Access{}, fmt.Errorf("effective access: %w", err)
	}
	return row.resolve(subjectID), nil
}

// EnsureAccessTx requires userID to hold at least need on subjectID; a lower
// level is apperr.ErrPermissionDenied.
func EnsureAccessTx(ctx context.Context, q sqlkit.Querier, userID string, subjectID uuid.UUID, need Level) error {
	access, err := EffectiveAccessTx(ctx, q, userID, subjectID)
	if err != nil {
		return err
	}
	return access.Require(need)
}

// Require reports apperr.ErrPermissionDenied when the access is below need.
func (a Access) Require(need Level) error {
	if a.Level < need {
		return fmt.Errorf("%w: this operation needs %s on the %s, the caller has %s", apperr.ErrPermissionDenied,
			need, a.Kind, a.Level)
	}
	return nil
}

// insertCreatorGrantsTx gives a new subject's creator FULL_CONTROL, unless
// in.NoCreatorGrant (a citizen's deposit or filing), and its owning unit MANAGE
// (called with the subject's governance).
func insertCreatorGrantsTx(ctx context.Context, q sqlkit.Querier, in CreateSubjectInput, subjectID uuid.UUID) error {
	if in.OperatorID != "" && !in.NoCreatorGrant {
		if _, err := q.Exec(ctx, insertUserGrantSQL, pgx.NamedArgs{
			"subject_id": subjectID, "user_id": in.OperatorID, "level": int16(LevelFullControl),
			"granted_by": in.OperatorID, "reason": "creator of the subject",
		}); err != nil {
			return fmt.Errorf("insert creator grant: %w", err)
		}
	}
	if in.OwnerOrgID != nil {
		if _, err := q.Exec(ctx, insertSubjectGrantSQL, pgx.NamedArgs{
			"subject_id": subjectID, "grantee_kind": string(SubjectKindOrgUnit), "grantee_subject_id": *in.OwnerOrgID,
			"level": int16(LevelManage), "granted_by": in.OperatorID, "reason": "owning unit of the subject",
		}); err != nil {
			return fmt.Errorf("insert owning unit grant: %w", err)
		}
	}
	return nil
}

// Relationship types whose grant rules differ from the default.
const (
	// relCaseHasDocument attaches a document to a case: CONTRIBUTE on the case suffices.
	relCaseHasDocument = "CASE_HAS_DOCUMENT"
)

// membershipTypes are the relationships attaching a user to a group or a unit:
// its memberships, which make it part of a grantee, and its role of dispatcher
// of a unit (GLD-102, no access of its own); they are managed from the group
// or unit (MANAGE on the target), never from the user's own subject.
var membershipTypes = map[string]bool{"USER_MEMBER_OF_ORG_UNIT": true, "USER_MEMBER_OF_GROUP": true, "USER_DISPATCHES_ORG_UNIT": true}

// ensureLinkAccessTx requires the levels a new relationship needs: MANAGE on the
// source (CONTRIBUTE to attach a document to a case) and READ on the target,
// or MANAGE on the group or unit for a membership.
func ensureLinkAccessTx(ctx context.Context, q sqlkit.Querier, operatorID string, source, target uuid.UUID, typeCode string) error {
	if membershipTypes[typeCode] {
		return EnsureAccessTx(ctx, q, operatorID, target, LevelManage)
	}
	need := LevelManage
	if typeCode == relCaseHasDocument {
		need = LevelContribute
	}
	if err := EnsureAccessTx(ctx, q, operatorID, source, need); err != nil {
		return err
	}
	return EnsureAccessTx(ctx, q, operatorID, target, LevelRead)
}

// ensureRelationshipChangeAccessTx requires the level to end or unlink an
// existing relationship: MANAGE on its source, or on its group or unit for a
// membership.
func ensureRelationshipChangeAccessTx(ctx context.Context, q sqlkit.Querier, operatorID string, rel *SubjectRelationship) error {
	var code string
	if err := q.QueryRow(ctx, relationshipTypeCodeSQL, pgx.NamedArgs{"id": rel.RelationshipTypeID}).Scan(&code); err != nil {
		return fmt.Errorf("relationship type: %w", err)
	}
	if membershipTypes[code] {
		return EnsureAccessTx(ctx, q, operatorID, rel.TargetSubjectID, LevelManage)
	}
	return EnsureAccessTx(ctx, q, operatorID, rel.SourceSubjectID, LevelManage)
}

// CopyGrantsTx gives to the current grants of from to subject to, for the
// grantees that have none there yet (a document deposited from a case).
func CopyGrantsTx(ctx context.Context, q sqlkit.Querier, from, to uuid.UUID, operatorID string) error {
	if _, err := q.Exec(ctx, copyGrantsSQL, pgx.NamedArgs{"from": from, "to": to, "operator_id": operatorID}); err != nil {
		return fmt.Errorf("copy grants: %w", err)
	}
	return nil
}

// IsAssigneeTx reports whether userID is the assigned user, or a direct member
// of the assigned org unit (a task or a circulation recipient): the assignee
// may act on its own work without a level on the case.
func IsAssigneeTx(ctx context.Context, q sqlkit.Querier, userID string, assigneeUserID *string, assigneeOrgUnitID *uuid.UUID) (bool, error) {
	if assigneeUserID != nil {
		return *assigneeUserID == userID, nil
	}
	if assigneeOrgUnitID == nil {
		return false, nil
	}
	var member bool
	if err := q.QueryRow(ctx, isUnitMemberSQL, pgx.NamedArgs{"user_id": userID, "unit_id": *assigneeOrgUnitID}).Scan(&member); err != nil {
		return false, fmt.Errorf("unit membership: %w", err)
	}
	return member, nil
}

// EnsureAssigneeOrAccessTx lets the assignee through, and otherwise requires
// need on the case.
func EnsureAssigneeOrAccessTx(ctx context.Context, q sqlkit.Querier, userID string, caseID uuid.UUID, assigneeUserID *string, assigneeOrgUnitID *uuid.UUID, need Level) error {
	assignee, err := IsAssigneeTx(ctx, q, userID, assigneeUserID, assigneeOrgUnitID)
	if err != nil || assignee {
		return err
	}
	return EnsureAccessTx(ctx, q, userID, caseID, need)
}

// GranteeKind is who a grant is given to; it mirrors access_grant.grantee_kind.
type GranteeKind string

// Grantee kinds.
const (
	// GranteeUser is an internal user (operator id).
	GranteeUser GranteeKind = "USER"
	// GranteeGroup is a security group (its subject id).
	GranteeGroup GranteeKind = "GROUP"
	// GranteeOrgUnit is an org unit and its sub-units (its subject id).
	GranteeOrgUnit GranteeKind = "ORG_UNIT"
	// GranteeCreatorUnits stands, in a default grant template, for the units
	// the creator is a direct member of; it is resolved at creation and never
	// stored on a subject (GLD-050).
	GranteeCreatorUnits GranteeKind = "CREATOR_UNITS"
)

// Viewer is who reads a search or a list (GLD-049): the user and its
// principals — its live groups, its units and their ancestors — resolved once
// per request, so ReadableSQL filters inside the query and pagination stays exact.
type Viewer struct {
	// UserID is the operator id.
	UserID string
	// Principals are the group and unit subject ids the user's grants may come through.
	Principals []uuid.UUID
	// All reads every subject, confidential ones included: the system building a
	// transfer package for the archives (GLD-032), never a person.
	All bool
}

// SystemViewer reads everything; only the transfer to the archives uses it.
func SystemViewer(operatorID string) Viewer {
	return Viewer{UserID: operatorID, All: true}
}

// ViewerTx resolves the principals of userID.
func ViewerTx(ctx context.Context, q sqlkit.Querier, userID string) (Viewer, error) {
	rows, err := q.Query(ctx, viewerPrincipalsSQL, pgx.NamedArgs{"user_id": userID})
	if err != nil {
		return Viewer{}, fmt.Errorf("viewer principals: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return Viewer{}, fmt.Errorf("viewer principals: %w", err)
	}
	return Viewer{UserID: userID, Principals: ids}, nil
}

// AddTo sets the viewer's query arguments (@viewer_id, @viewer_principals, @viewer_all) on args.
func (v Viewer) AddTo(args pgx.NamedArgs) pgx.NamedArgs {
	principals := v.Principals
	if principals == nil {
		principals = []uuid.UUID{}
	}
	args["viewer_id"], args["viewer_principals"], args["viewer_all"] = v.UserID, principals, v.All
	return args
}

// ReadableSQL is the SQL predicate "the viewer may read subject idExpr": every
// grant gives at least READ, so a subject is readable when it is not
// confidential or when the viewer, one of its groups or one of its units (or
// an ancestor) holds a current grant on it; the system viewer reads everything. rmAlias is the subject's
// record_metadata alias in the query, or "" to look it up.
func ReadableSQL(idExpr, rmAlias string) string {
	confidentiality := "COALESCE(" + rmAlias + ".confidentiality_level, 0)"
	if rmAlias == "" {
		confidentiality = "COALESCE((SELECT rmx.confidentiality_level FROM record_metadata rmx WHERE rmx.subject_id = " + idExpr + "), 0)"
	}
	return "(@viewer_all::boolean OR " + confidentiality + " < " + fmt.Sprint(ConfidentialLevel) + `
       OR EXISTS (SELECT 1 FROM access_grant ag
                  WHERE ag.subject_id = ` + idExpr + ` AND ag.revoked_at IS NULL
                    AND (ag.grantee_user_id = @viewer_id OR ag.grantee_subject_id = ANY(@viewer_principals::uuid[]))))`
}

// UnreadableTx returns, among ids, the subjects viewer may not read, so an
// answer that mentions them can leave their labels out (GLD-070).
func UnreadableTx(ctx context.Context, q sqlkit.Querier, viewer Viewer, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, unreadableSQL, viewer.AddTo(pgx.NamedArgs{"ids": ids}))
	if err != nil {
		return nil, fmt.Errorf("unreadable subjects: %w", err)
	}
	hidden, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("read unreadable subjects: %w", err)
	}
	set := make(map[uuid.UUID]bool, len(hidden))
	for _, id := range hidden {
		set[id] = true
	}
	return set, nil
}
