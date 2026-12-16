package httpserver

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Request metrics (GLD-010): labels stay bounded, a request is named by its
// RPC or by the route pattern that served it, never by its URL.

const (
	// unmatchedHandler names the requests no route or RPC matched (404s, scans).
	unmatchedHandler = "unmatched"
)

// knownHTTPMethods are the methods kept as a label; any other is "OTHER".
var knownHTTPMethods = map[string]bool{
	http.MethodGet: true, http.MethodHead: true, http.MethodPost: true, http.MethodPut: true,
	http.MethodPatch: true, http.MethodDelete: true, http.MethodOptions: true,
}

// HTTPMetrics counts and times the requests per handler, method and status.
type HTTPMetrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	// routes resolves a REST path to its RPC.
	routes []Route
	// prefixes are the mux patterns of the transcoder ("/api/", "/goeland.v1.CaseService/").
	prefixes map[string]bool
	// procedures are the RPCs reachable on their Connect path ("/goeland.v1.CaseService/GetCase").
	procedures map[string]bool
}

// NewHTTPMetrics registers the request metrics of the services named.
func NewHTTPMetrics(registry prometheus.Registerer, routes []Route, serviceNames []string) (*HTTPMetrics, error) {
	m := &HTTPMetrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: observability.MetricsNamespace, Name: "http_requests_total",
			Help: "HTTP requests by handler (RPC or route pattern), method and status code.",
		}, []string{"handler", "method", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: observability.MetricsNamespace, Name: "http_request_duration_seconds",
			Help:    "HTTP request duration by handler (RPC or route pattern) and method.",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30},
		}, []string{"handler", "method"}),
		routes:     routes,
		prefixes:   map[string]bool{"/api/": true},
		procedures: map[string]bool{},
	}
	for _, name := range serviceNames {
		m.prefixes["/"+name+"/"] = true
	}
	if err := eachMethod(serviceNames, func(method protoreflect.MethodDescriptor) {
		m.procedures["/"+procedureName(method)] = true
	}); err != nil {
		return nil, err
	}
	if err := registry.Register(m.requests); err != nil {
		return nil, err
	}
	return m, registry.Register(m.duration)
}

// Middleware records every request. It must wrap the mux directly: the mux
// sets the matched pattern on the request it receives. The path is read
// before serving, since the transcoder rewrites it in place.
func (m *HTTPMetrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started, path := time.Now(), request.URL.Path
		rec := &statusRecorder{ResponseWriter: writer, status: http.StatusOK}
		next.ServeHTTP(rec, request)
		handler, method := m.handlerName(request.Pattern, request.Method, path), metricMethod(request.Method)
		observability.NameSpan(request.Context(), method, handler)
		m.requests.WithLabelValues(handler, method, strconv.Itoa(rec.status)).Inc()
		m.duration.WithLabelValues(handler, method).Observe(time.Since(started).Seconds())
	})
}

// handlerName names the handler of a served request: its RPC on the
// transcoder, otherwise the mux pattern that matched ("GET /health", "/" for
// the SPA).
func (m *HTTPMetrics) handlerName(pattern, method, path string) string {
	if !m.prefixes[pattern] {
		if pattern == "" {
			return unmatchedHandler
		}
		return pattern
	}
	if pattern == "/api/" {
		if route := routeFor(m.routes, method, splitPath(path)); route != nil {
			return route.procedure
		}
		return unmatchedHandler
	}
	if m.procedures[path] {
		return strings.TrimPrefix(path, "/")
	}
	return unmatchedHandler
}

// metricMethod bounds the method label.
func metricMethod(method string) string {
	if knownHTTPMethods[method] {
		return method
	}
	return "OTHER"
}
