// Package module provides an importable, bundleable Module for the letter templates (GLD-119).
//
// The tables are bootstrapped by the core module migrations. Besides the RPCs,
// the module serves the letter of a template version and the PDF of a DOCX
// document, outside the transcoder (http.go).
package module

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/lettertemplate"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/gotenberg"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

const defaultRequestTimeout = 10 * time.Second

// Config holds the settings of the module.
type Config struct {
	// RequestTimeout is the per-RPC deadline enforced by the timeout interceptor. Defaults to 10s.
	RequestTimeout time.Duration
	// GotenbergURL is the PDF conversion server; empty offers no PDF.
	GotenbergURL string
}

func (c Config) requestTimeout() time.Duration {
	if c.RequestTimeout <= 0 {
		return defaultRequestTimeout
	}
	return c.RequestTimeout
}

// Deps holds cross-cutting dependencies.
type Deps struct {
	// Pool is the shared PostgreSQL pool; required.
	Pool *pgxpool.Pool
	// Verifier authenticates bearer tokens; required.
	Verifier authadapter.TokenVerifier
	// Documents stores and reads the letters; required.
	Documents *document.Service
	// BlobStore holds their bytes; required.
	BlobStore blobstore.Store
	// Logger receives module logs; nil falls back to slog.Default.
	Logger *slog.Logger
}

// Module encapsulates the letter templates: service, Connect handler and plain routes.
type Module struct {
	cfg     Config
	deps    Deps
	service *lettertemplate.Service
	connect *lettertemplate.ConnectServer
}

// New creates a fully wired letter template Module ready to register routes.
func New(_ context.Context, cfg Config, deps Deps) (*Module, error) {
	if deps.Pool == nil {
		return nil, fmt.Errorf("letter template module: database pool is required")
	}
	if deps.Verifier == nil {
		return nil, fmt.Errorf("letter template module: token verifier is required")
	}
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	var converter lettertemplate.PDFConverter // stays a nil interface without a URL
	if cfg.GotenbergURL != "" {
		converter = gotenberg.New(cfg.GotenbergURL)
	}
	svc, err := lettertemplate.NewService(deps.Pool, deps.Documents, deps.BlobStore, converter, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("letter template module: service init: %w", err)
	}
	auth, err := rights.NewAuthorizer(deps.Pool, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("letter template module: authorizer init: %w", err)
	}
	cs, err := lettertemplate.NewConnectServer(svc, auth, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("letter template module: connect server init: %w", err)
	}
	return &Module{cfg: cfg, deps: deps, service: svc, connect: cs}, nil
}

// Service exposes the letter template service (tests).
func (m *Module) Service() *lettertemplate.Service { return m.service }
