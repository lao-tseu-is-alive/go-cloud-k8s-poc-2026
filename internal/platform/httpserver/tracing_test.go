package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// recordSpans installs a tracer provider recording in memory for the test.
func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	return recorder
}

func TestRequestSpanIsNamedAfterItsRPC(t *testing.T) {
	recorder := recordSpans(t)
	_, handler := newTestHTTPMetrics(t)
	traced := Tracing(handler)
	for _, path := range []string{"/api/cases/search", "/health"} {
		traced.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	spans := recorder.Ended()
	if len(spans) != 2 {
		t.Fatalf("want 2 spans, got %d", len(spans))
	}
	for i, want := range []string{"GET goeland.v1.CaseService/SearchCases", "GET /health"} {
		if got := spans[i].Name(); got != want {
			t.Errorf("span %d: want %q, got %q", i, want, got)
		}
	}
}
