package rights

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"connectrpc.com/connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
)

const (
	// ScopeRead is the OAuth scope required for read-only Goéland operations.
	ScopeRead = "goeland:read"
	// ScopeWrite is the OAuth scope required for mutating Goéland operations.
	ScopeWrite = "goeland:write"
)

// RequireCaller extracts the authenticated user from context and verifies the required scope.
func RequireCaller(ctx context.Context, scope string) (*authadapter.AuthenticatedUser, error) {
	user, err := authadapter.RequireUser(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, err)
	}
	if !user.HasScope(scope) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("required scope is missing"))
	}
	return user, nil
}

// OperatorID returns the identity of the *operator* — the authenticated system
// user (employee) performing the mutation — to record for audit and ownership.
//
// It is ALWAYS derived from the authenticated principal and is never taken from
// the request, so a caller cannot forge who performed an operation. This is a
// distinct concept from a domain ACTOR (an external person/organization, e.g. a
// document's author): domain actors are never authenticated and are recorded as
// ACTOR subjects linked by typed relationships (DOCUMENT_AUTHORED_BY_ACTOR, ...),
// not through this operator identity.
func OperatorID(user *authadapter.AuthenticatedUser) string {
	if user != nil {
		return strconv.FormatInt(user.AppUserID, 10)
	}
	return ""
}

// ScopeAdmin is the administrator scope; authadapter treats it as a wildcard
// satisfying every other scope check.
const ScopeAdmin = "goeland:admin"

// ScopeRecords is the records manager scope (retention, GLD-032).
const ScopeRecords = "goeland:records"

// ScopeTemplates is the template manager scope (letter templates, GLD-119).
const ScopeTemplates = "goeland:templates"

// ScopePortal is the scope of a citizen on the portal (GLD-086). A token
// carrying it is a citizen's, whatever else it claims: core.RecordingVerifier keeps
// that scope alone, so no employee RPC (all need goeland:read or
// goeland:write) answers it, and never records it as an application user.
const ScopePortal = "goeland:portal"

// IsPortalUser reports a citizen's token (one carrying ScopePortal itself; the
// administrator wildcard does not count).
func IsPortalUser(user *authadapter.AuthenticatedUser) bool {
	return user != nil && slices.Contains(user.Scopes, ScopePortal)
}
