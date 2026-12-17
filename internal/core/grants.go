package core

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// The rights core applies itself (GLD-117): the grants of a new subject's
// creator and owning unit, and the levels a relationship change needs. The
// evaluation of rights is internal/rights.

// insertCreatorGrantsTx gives a new subject's creator FULL_CONTROL, unless
// in.NoCreatorGrant (a citizen's deposit or filing), and its owning unit MANAGE
// (called with the subject's governance).
func insertCreatorGrantsTx(ctx context.Context, q sqlkit.Querier, in CreateSubjectInput, subjectID uuid.UUID) error {
	if in.OperatorID != "" && !in.NoCreatorGrant {
		if _, err := q.Exec(ctx, insertUserGrantSQL, pgx.NamedArgs{
			"subject_id": subjectID, "user_id": in.OperatorID, "level": int16(rights.LevelFullControl),
			"granted_by": in.OperatorID, "reason": "creator of the subject",
		}); err != nil {
			return fmt.Errorf("insert creator grant: %w", err)
		}
	}
	if in.OwnerOrgID != nil {
		if _, err := q.Exec(ctx, insertSubjectGrantSQL, pgx.NamedArgs{
			"subject_id": subjectID, "grantee_kind": string(SubjectKindOrgUnit), "grantee_subject_id": *in.OwnerOrgID,
			"level": int16(rights.LevelManage), "granted_by": in.OperatorID, "reason": "owning unit of the subject",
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
		return rights.EnsureAccessTx(ctx, q, operatorID, target, rights.LevelManage)
	}
	need := rights.LevelManage
	if typeCode == relCaseHasDocument {
		need = rights.LevelContribute
	}
	if err := rights.EnsureAccessTx(ctx, q, operatorID, source, need); err != nil {
		return err
	}
	return rights.EnsureAccessTx(ctx, q, operatorID, target, rights.LevelRead)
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
		return rights.EnsureAccessTx(ctx, q, operatorID, rel.TargetSubjectID, rights.LevelManage)
	}
	return rights.EnsureAccessTx(ctx, q, operatorID, rel.SourceSubjectID, rights.LevelManage)
}

// insertUserGrantSQL grants a user a level on a subject.
const insertUserGrantSQL = `
INSERT INTO access_grant (subject_id, grantee_kind, grantee_user_id, level, granted_by, grant_reason)
VALUES (@subject_id, 'USER', @user_id, @level, @granted_by, @reason);`

// insertSubjectGrantSQL grants a unit or a group a level on a subject.
const insertSubjectGrantSQL = `
INSERT INTO access_grant (subject_id, grantee_kind, grantee_subject_id, level, granted_by, grant_reason)
VALUES (@subject_id, @grantee_kind, @grantee_subject_id, @level, @granted_by, @reason);`

// relationshipTypeCodeSQL reads the code of a relationship type.
const relationshipTypeCodeSQL = `SELECT code FROM relationship_type WHERE id = @id;`
