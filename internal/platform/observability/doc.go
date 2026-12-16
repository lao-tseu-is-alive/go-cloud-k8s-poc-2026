// Package observability holds what every goeland process serves to its
// operators (GLD-114): JSON answers, the /health and /readiness probes, and
// the Prometheus metrics of the Go runtime, the process, the build and the
// database pool, with a registry builder and the /metrics handler; and the
// OpenTelemetry traces (GLD-010): the tracer provider, the naming of request
// spans, a span per SQL query and the trace ids on the log records.
package observability
