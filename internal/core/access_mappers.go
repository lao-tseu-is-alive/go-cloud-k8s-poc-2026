package core

import (
	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var granteeKindToProto = map[rights.GranteeKind]goelandv1.GranteeKind{
	rights.GranteeUser:         goelandv1.GranteeKind_GRANTEE_KIND_USER,
	rights.GranteeGroup:        goelandv1.GranteeKind_GRANTEE_KIND_GROUP,
	rights.GranteeOrgUnit:      goelandv1.GranteeKind_GRANTEE_KIND_ORG_UNIT,
	rights.GranteeCreatorUnits: goelandv1.GranteeKind_GRANTEE_KIND_CREATOR_UNITS,
}

// GranteeKindToProto converts a grantee kind (UNSPECIFIED when unknown).
func GranteeKindToProto(k rights.GranteeKind) goelandv1.GranteeKind {
	return granteeKindToProto[k]
}

// GranteeKindFromProto converts a proto grantee kind ("" when unspecified).
func GranteeKindFromProto(k goelandv1.GranteeKind) rights.GranteeKind {
	for domain, proto := range granteeKindToProto {
		if proto == k {
			return domain
		}
	}
	return ""
}

var accessSourceToProto = map[rights.AccessSource]goelandv1.AccessSource{
	rights.SourcePersonal:  goelandv1.AccessSource_ACCESS_SOURCE_PERSONAL,
	rights.SourceGroup:     goelandv1.AccessSource_ACCESS_SOURCE_GROUP,
	rights.SourceOrgUnit:   goelandv1.AccessSource_ACCESS_SOURCE_ORG_UNIT,
	rights.SourceRole:      goelandv1.AccessSource_ACCESS_SOURCE_ROLE,
	rights.SourceBaseline:  goelandv1.AccessSource_ACCESS_SOURCE_BASELINE,
	rights.SourceRequester: goelandv1.AccessSource_ACCESS_SOURCE_REQUESTER,
}

// AccessSourceToProto converts the rule behind an effective level (UNSPECIFIED when unknown).
func AccessSourceToProto(s rights.AccessSource) goelandv1.AccessSource {
	return accessSourceToProto[s]
}

// LevelToProto converts an access level to the Permission enum (NONE for 0).
func LevelToProto(l rights.Level) goelandv1.Permission {
	return goelandv1.Permission(int32(l) + 1)
}

// LevelFromProto converts a Permission (READ to FULL_CONTROL) to a level; other values give rights.LevelNone.
func LevelFromProto(p goelandv1.Permission) rights.Level {
	if p < goelandv1.Permission_PERMISSION_READ || p > goelandv1.Permission_PERMISSION_FULL_CONTROL {
		return rights.LevelNone
	}
	return rights.Level(int32(p) - 1)
}

// AccessAuditEventToProto converts a row of the access log (GLD-033, GLD-089).
func AccessAuditEventToProto(e *rights.AccessAuditEvent) *goelandv1.AccessAuditEvent {
	return &goelandv1.AccessAuditEvent{
		Id:                   e.ID.String(),
		OccurredAt:           timestamppb.New(e.OccurredAt),
		UserId:               e.UserID,
		SubjectId:            e.SubjectID.String(),
		SubjectKind:          SubjectKindToProto(SubjectKind(e.SubjectKind)),
		Action:               string(e.Action),
		Outcome:              string(e.Outcome),
		AccessLevel:          LevelToProto(e.AccessLevel),
		AccessSource:         AccessSourceToProto(e.AccessSource),
		ConfidentialityLevel: e.ConfidentialityLevel,
		DocumentVersionId:    rpckit.UUIDPtrString(e.DocumentVersionID),
		RequestId:            e.RequestID,
		BusinessRef:          e.BusinessRef,
		SubjectLabel:         e.SubjectLabel,
	}
}
