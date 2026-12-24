package module

// Route registration for the letter template module.
//
// Transport: ConnectRPC handler wrapped by a Vanguard transcoder (Connect + gRPC
// + gRPC-Web on the standard path /goeland.v1.LetterTemplateService/...), plus the REST
// bindings declared via google.api.http.
//
// Standalone mode → RegisterRoutes(mux) builds a transcoder for this module only.
// Bundle mode     → VanguardServices() lets the caller build ONE shared transcoder.

import (
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect"
	connectvalidate "connectrpc.com/validate"
	"connectrpc.com/vanguard"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1/goelandv1connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
)

const maxRequestBodyBytes = 8 << 20 // 8 MiB

// connectOption builds the strict JSON codec (rpckit.StrictJSONOption) and the
// standard interceptor chain: timeout → auth → proto validation. A preview may
// convert its letter to PDF, so it has the time of a conversion.
func (m *Module) connectOption() connect.Option {
	return connect.WithOptions(rpckit.StrictJSONOption(), connect.WithInterceptors(
		rpckit.NewProcedureTimeoutInterceptor(m.cfg.requestTimeout(), map[string]time.Duration{
			goelandv1connect.LetterTemplateServicePreviewLetterProcedure: max(conversionTimeout, m.cfg.requestTimeout()),
		}),
		authadapter.NewInterceptor(m.deps.Verifier, m.deps.Logger),
		connectvalidate.NewInterceptor(),
	))
}

// VanguardServices returns the Vanguard services exposed by this module.
func (m *Module) VanguardServices() []*vanguard.Service {
	_, handler := goelandv1connect.NewLetterTemplateServiceHandler(m.connect, m.connectOption())
	return []*vanguard.Service{
		vanguard.NewService(goelandv1connect.LetterTemplateServiceName, m.withConversionDeadline(handler)),
	}
}

// ServiceNames returns the fully-qualified gRPC service names owned by this module.
func (m *Module) ServiceNames() []string {
	return []string{goelandv1connect.LetterTemplateServiceName}
}

// RegisterRoutes mounts this module's transcoder on mux for standalone mode.
// Bundle callers use VanguardServices() + one shared transcoder instead.
func (m *Module) RegisterRoutes(mux *http.ServeMux) error {
	transcoder, err := vanguard.NewTranscoder(m.VanguardServices(), vanguard.WithCodec(rpckit.NewStrictJSONCodec))
	if err != nil {
		return fmt.Errorf("letter template module: build transcoder: %w", err)
	}
	mux.Handle("/", http.MaxBytesHandler(transcoder, maxRequestBodyBytes))
	m.deps.Logger.Info("letter template module routes registered", "service", goelandv1connect.LetterTemplateServiceName)
	return nil
}
