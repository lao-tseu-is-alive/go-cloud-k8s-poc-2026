// Package rpckit is the toolkit of the ConnectRPC adapters (GLD-116): the
// strict JSON codecs, the mapping of the sentinel errors (internal/platform/apperr)
// to Connect codes, the per-RPC timeout interceptor and the request field
// helpers. It knows no service of the domain, so every module and the
// application share it without importing core.
package rpckit
