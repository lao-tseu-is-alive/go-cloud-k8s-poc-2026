// Package apperr holds the sentinel errors shared by every layer (GLD-116):
// a domain wraps one (fmt.Errorf("%w: ...", apperr.ErrInvalidInput)) and the
// RPC adapters map it to its status code, so the meaning of a failure does not
// depend on the package that detected it.
package apperr
