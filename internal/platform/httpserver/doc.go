// Package httpserver holds the HTTP plumbing of the server, without any
// domain and without its configuration (GLD-115): the middlewares (request
// id, request log, panic recovery, tracing, request metrics, security headers
// and the content security policy builder), the bearer check of the routes
// served outside the transcoder, the REST routes read from the google.api.http
// bindings with the unknown query parameter guard and the transcoder mount,
// the single-page application handler, and HandlerTransport, which serves a
// request in-process without the network (demo-seed, MCP tools).
package httpserver
