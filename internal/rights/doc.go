// Package rights evaluates who may do what on a subject (GLD-048, GLD-117): the
// levels, the effective access of a user (personal, group, unit and role grants
// over the confidentiality baseline), the read filter of the lists (Viewer,
// ReadableSQL), the Authorizer of the Connect adapters, the scopes and the
// operator identity of a caller, the access log and the default grants of a
// case type. It has its own rank of the layer test, just below core: core
// imports it (the grants of a new subject's creator, the levels a relationship
// change needs) and it cannot import core, a subject kind being carried as its string. The
// administration of grants and groups is the access domain (internal/access).
package rights
