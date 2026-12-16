package httpserver

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/requestid"
)

func TestRequestIDMiddlewareKeepsOnlySafeClientIDs(t *testing.T) {
	var seen string
	handler := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = requestid.FromContext(r.Context())
	}))
	for _, c := range []struct {
		header string
		kept   bool
	}{
		{"3f2a9c1e-5b7d-4e8a-9c21-7d4e5f6a8b90", true},
		{"trace:abc.def_1", true},
		{"", false},
		{strings.Repeat("a", maxRequestIDLength+1), false},
		{"bad id\nX-Injected: 1", false},
		{"<script>", false},
	} {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set("X-Request-ID", c.header)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if (seen == c.header) != c.kept || seen == "" || rec.Header().Get("X-Request-ID") != seen {
			t.Fatalf("X-Request-ID %q: context %q, response %q, want kept=%v", c.header, seen, rec.Header().Get("X-Request-ID"), c.kept)
		}
	}
}

// TestRecoverLogsTheRequestID checks that a panic below RequestID is logged
// with the request id, although Recover sits outside it (as the server
// chains them), and answered 500.
func TestRecoverLogsTheRequestID(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := Recover(log, RequestID(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-Request-ID", "req-42")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || !strings.Contains(logs.String(), `"request_id":"req-42"`) {
		t.Fatalf("status %d, log %s", rec.Code, logs.String())
	}
}
