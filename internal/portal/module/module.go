// Package module provides an importable, bundleable Module for the Goéland
// citizen view (portal, GLD-086).
//
// The portal tables are bootstrapped by the core module migrations, like
// every table; this module has no migrations of its own. It wires the portal
// repository, service and both Connect handlers (citizens and staff) on top of
// a shared pool.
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
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/portal"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

const defaultRequestTimeout = 10 * time.Second

// Config holds portal-module-specific configuration.
type Config struct {
	// RequestTimeout is the per-RPC deadline enforced by the timeout interceptor. Defaults to 10s.
	RequestTimeout time.Duration
	// FilingsPerDay is how many requests a citizen may file per day; zero uses
	// portal.DefaultFilingsPerDay.
	FilingsPerDay int
	// MaxUploadBytes caps the body of a citizen's upload (MountHTTP); required
	// to mount it.
	MaxUploadBytes int64
}

func (c Config) requestTimeout() time.Duration {
	if c.RequestTimeout <= 0 {
		return defaultRequestTimeout
	}
	return c.RequestTimeout
}

// Deps holds cross-cutting dependencies. The portal domain reuses the core,
// document and timeline primitives through their exported transaction helpers.
type Deps struct {
	// Pool is the shared PostgreSQL pool; required.
	Pool *pgxpool.Pool
	// Verifier authenticates bearer tokens for the auth interceptor; required.
	Verifier authadapter.TokenVerifier
	// Documents ingests the files a citizen uploads; required by MountHTTP only.
	Documents *document.Service
	// BlobStore holds the bytes a citizen downloads; required by MountHTTP only.
	BlobStore blobstore.Store
	// Logger receives module logs; nil falls back to slog.Default.
	Logger *slog.Logger
}

// Module encapsulates the portal domain: repository, service and Connect handlers.
type Module struct {
	cfg     Config
	deps    Deps
	service *portal.Service
	connect *portal.ConnectServer
	staff   *portal.StaffConnectServer
}

// New creates a fully wired portal Module ready to register routes.
func New(_ context.Context, cfg Config, deps Deps) (*Module, error) {
	if deps.Pool == nil {
		return nil, fmt.Errorf("portal module: database pool is required")
	}
	if deps.Verifier == nil {
		return nil, fmt.Errorf("portal module: token verifier is required")
	}
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}

	repo, err := portal.NewPostgresRepository(deps.Pool, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("portal module: storage init: %w", err)
	}
	svc, err := portal.NewService(repo, deps.Logger, portal.Options{FilingsPerDay: cfg.FilingsPerDay})
	if err != nil {
		return nil, fmt.Errorf("portal module: service init: %w", err)
	}
	authz, err := rights.NewAuthorizer(deps.Pool, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("portal module: authorizer init: %w", err)
	}
	notes, err := notification.NewService(deps.Pool, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("portal module: notification service init: %w", err)
	}
	cs, err := portal.NewConnectServer(svc, notes, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("portal module: connect server init: %w", err)
	}
	staff, err := portal.NewStaffConnectServer(svc, authz, deps.Logger)
	if err != nil {
		return nil, fmt.Errorf("portal module: staff connect server init: %w", err)
	}

	return &Module{cfg: cfg, deps: deps, service: svc, connect: cs, staff: staff}, nil
}

// Service exposes the portal service (used by tests and cross-module composition).
func (m *Module) Service() *portal.Service { return m.service }

// Citizen resolves the caller of ctx as a citizen, for the portal's plain HTTP
// endpoints (uploads, downloads); failures are Connect errors.
func (m *Module) Citizen(ctx context.Context) (*portal.Citizen, error) { return m.connect.Citizen(ctx) }

// Start is a placeholder for future background workers.
func (m *Module) Start(_ context.Context) error { return nil }

// Stop is a placeholder for graceful shutdown of future background workers.
func (m *Module) Stop(_ context.Context) error { return nil }
