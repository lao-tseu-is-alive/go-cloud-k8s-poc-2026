package httpserver

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/requestid"
)

// maxRequestIDLength bounds a client-supplied X-Request-ID (it is logged and
// stored on every audit_event).
const maxRequestIDLength = 128

// RequestID ensures every request has an X-Request-ID and stores it in
// the context (package requestid) so the value reaches the service layer and
// is stamped onto every audit_event. A client value is kept only when it is a
// short token of safe characters; otherwise a fresh id replaces it.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		id := request.Header.Get("X-Request-ID")
		if !validRequestID(id) {
			id = uuid.NewString()
		}
		writer.Header().Set("X-Request-ID", id)
		ctx := requestid.NewContext(request.Context(), id)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

// validRequestID reports whether a client request id is 1-128 characters of
// letters, digits and "-_.:" (UUIDs, trace ids, ...).
func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLength {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.:", r)) {
			return false
		}
	}
	return true
}

// statusRecorder captures the response status and byte count for access logging.
// It forwards Flush so Connect/gRPC-Web streaming still works.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

// WriteHeader records the status before writing it.
func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Write counts the bytes written.
func (r *statusRecorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Flush forwards to the underlying writer when it can flush.
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap gives http.ResponseController the writer below, whose deadlines a
// long answer extends (a PDF conversion, the download of an export).
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// RequestLog logs method, path, status, bytes and elapsed time per request.
// Note: the authenticated user is intentionally not logged here — it is established
// inside the Connect auth interceptor and is not visible to this outer middleware.
// The operator identity is captured on the audit_event instead.
func RequestLog(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		rec := &statusRecorder{ResponseWriter: writer, status: http.StatusOK}
		next.ServeHTTP(rec, request)
		log.InfoContext(request.Context(), "HTTP request",
			"method", request.Method,
			"path", request.URL.Path,
			"status", rec.status,
			"bytes", rec.bytes,
			"request_id", requestid.FromContext(request.Context()),
			"duration", time.Since(started),
		)
	})
}

// Recover catches panics, logs the stack, and returns a 500 JSON response.
// It is the outermost middleware, so the request id is not in its context:
// it reads the X-Request-ID that RequestID set on the response instead.
func Recover(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				id := writer.Header().Get("X-Request-ID")
				if id == "" {
					id = requestid.FromContext(request.Context())
				}
				log.Error("HTTP panic", "panic", recovered, "request_id", id, "stack", string(debug.Stack()))
				observability.WriteJSON(writer, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			}
		}()
		next.ServeHTTP(writer, request)
	})
}
