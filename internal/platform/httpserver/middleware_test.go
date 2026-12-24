package httpserver

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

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

// TestWriteDeadlineThroughTheMiddlewares checks that a handler can outlast the
// write timeout of the server behind the recorders of the request log, the
// traces and the metrics.
func TestWriteDeadlineThroughTheMiddlewares(t *testing.T) {
	const writeTimeout = 100 * time.Millisecond
	metrics, err := NewHTTPMetrics(prometheus.NewRegistry(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	slow := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Minute)); err != nil {
			t.Errorf("extend the write deadline: %v", err)
		}
		time.Sleep(3 * writeTimeout)
		_, _ = io.WriteString(w, "done")
	})
	srv := httptest.NewUnstartedServer(Tracing(RequestLog(slog.New(slog.DiscardHandler), metrics.Middleware(slow))))
	srv.Config.WriteTimeout = writeTimeout
	srv.Start()
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if body, err := io.ReadAll(resp.Body); err != nil || string(body) != "done" {
		t.Errorf("the late answer arrives: %q (%v)", body, err)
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
