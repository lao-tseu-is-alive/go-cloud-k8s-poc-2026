package access

import (
	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// AccessToProto converts an effective access.
func AccessToProto(a rights.Access) *goelandv1.Access {
	return &goelandv1.Access{
		SubjectId: a.SubjectID.String(), Kind: core.SubjectKindToProto(core.SubjectKind(a.Kind)), Confidential: a.Confidential,
		Level: core.LevelToProto(a.Level), Source: core.AccessSourceToProto(a.Source),
	}
}

// GrantToProto converts a grant.
func GrantToProto(g *Grant) *goelandv1.AccessGrant {
	if g == nil {
		return nil
	}
	out := &goelandv1.AccessGrant{
		Id: g.ID.String(), SubjectId: g.SubjectID.String(), GranteeKind: core.GranteeKindToProto(g.GranteeKind),
		GranteeId: g.GranteeID(), GranteeLabel: g.GranteeLabel, Level: core.LevelToProto(g.Level),
		GrantedAt: rpckit.TimestampOrNil(g.GrantedAt), GrantedBy: g.GrantedBy, GrantReason: g.GrantReason,
		RevokedAt: rpckit.TimestampPtrOrNil(g.RevokedAt), RevokeReason: g.RevokeReason,
	}
	if g.RevokedBy != nil {
		out.RevokedBy = *g.RevokedBy
	}
	return out
}

// GroupToProto converts a group.
func GroupToProto(g *Group) *goelandv1.SecurityGroup {
	if g == nil {
		return nil
	}
	return &goelandv1.SecurityGroup{
		SubjectRef: core.DomainSubjectRefToProto(g.Subject), Name: g.Name, Description: g.Description,
		ArchivedAt: rpckit.TimestampPtrOrNil(g.ArchivedAt), MemberCount: g.MemberCount,
		Version: g.Version,
	}
}

// MemberToProto converts a membership.
func MemberToProto(m *Member) *goelandv1.GroupMember {
	if m == nil {
		return nil
	}
	return &goelandv1.GroupMember{
		User:           &goelandv1.User{Id: m.UserID, SubjectId: m.UserSubjectID.String(), DisplayName: m.DisplayName, Email: m.Email},
		RelationshipId: m.RelationshipID.String(), Since: rpckit.TimestampOrNil(m.Since), AddedBy: m.AddedBy,
	}
}
